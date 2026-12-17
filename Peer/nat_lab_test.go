//go:build natlab

package peer

import (
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/logging"
	"github.com/pion/stun/v4"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/vnet"
)

// Resolve only the built-in primary to the lab responder. Never fall through
// to system DNS or let a secondary server hide a lost binding response.
type labPrimary struct{ transport.Net }

func (n labPrimary) ResolveUDPAddr(network, address string) (*net.UDPAddr, error) {
	if network == "udp4" && address == "gateway.example.invalid:443" {
		return n.Net.ResolveUDPAddr(network, "192.0.2.53:3478")
	}
	return nil, &net.DNSError{Name: address, IsNotFound: true}
}

// No traffic leaves vnet. Use an isolated binding responder and the same
// Pion gatherer, transport and data channel as a real preview, without TURN.
func TestNATLab(t *testing.T) {
	if testing.Short() {
		t.Skip("uses full mobile ICE budget")
	}
	stable := vnet.NATType{MappingBehavior: vnet.EndpointIndependent, FilteringBehavior: vnet.EndpointAddrPortDependent}
	openFilter := vnet.NATType{MappingBehavior: vnet.EndpointIndependent, FilteringBehavior: vnet.EndpointIndependent}
	hard := vnet.NATType{MappingBehavior: vnet.EndpointAddrPortDependent, FilteringBehavior: vnet.EndpointAddrPortDependent}
	for _, tc := range []struct {
		name                                    string
		viewer, host                            vnet.NATType
		blockPeer, dropFirst, expected, trickle bool
	}{
		{"stable-stable", stable, stable, false, false, true, false},
		{"stable-lost-first-stun", stable, stable, false, true, true, false},
		{"hard-openfilter", hard, openFilter, false, false, true, false},
		{"hard-host-static", hard, vnet.NATType{Mode: vnet.NATModeNAT1To1}, false, false, true, false},
		{"hard-stable-strictfilter", hard, stable, false, false, false, false},
		{"hard-hard", hard, hard, false, false, false, false},
		{"stun-only", stable, stable, true, false, false, false},
		{"stable-trickle", stable, stable, false, false, true, true},
		{"primary-clean", stable, stable, false, false, true, true},
		{"primary-loss-one", stable, stable, false, true, true, true},
		{"primary-loss-two", stable, stable, false, true, true, true},
		{"primary-blackout", stable, stable, false, true, false, true},
		{"warm-frozen", stable, stable, false, true, true, true},
		{"warm-latest", stable, stable, false, true, true, true},
		{"warm-legacy", stable, stable, false, true, true, false},
		{"stable-lost-first-stun-trickle", stable, stable, false, true, true, true},
		{"hard-hard-trickle", hard, hard, false, false, false, true},
		{"first-check-lost", stable, stable, false, false, true, true},
		{"hard-hard-leased", hard, hard, false, false, true, true},
		{"hard-hard-lease-opening-loss", hard, hard, false, false, true, true},
		{"hard-hard-lease-filtered", hard, hard, true, false, false, true},
		{"dual-v6-to-lease", hard, hard, false, false, true, true},
		{"dual-v6-open", hard, hard, false, false, true, true},
		{"dual-v6-opening-loss", hard, hard, false, false, true, true},
		{"dual-v6-closed", hard, hard, false, false, false, true},
		{"dual-v4-fallback", stable, stable, false, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			factory := logging.NewDefaultLoggerFactory()
			wan, e := vnet.NewRouter(&vnet.RouterConfig{CIDR: "0.0.0.0/0", LoggerFactory: factory})
			check(e)
			const srv = "192.0.2.53"
			var lostCheck atomic.Bool
			if tc.name == "first-check-lost" {
				wan.AddChunkFilter(func(c vnet.Chunk) bool {
					return !(c.SourceAddr().(*net.UDPAddr).IP.String() == "198.51.100.2" && c.DestinationAddr().(*net.UDPAddr).IP.String() == "203.0.113.2" && lostCheck.CompareAndSwap(false, true))
				})
			}
			if tc.blockPeer {
				wan.AddChunkFilter(func(c vnet.Chunk) bool {
					return c.SourceAddr().(*net.UDPAddr).IP.String() == srv || c.DestinationAddr().(*net.UDPAddr).IP.String() == srv
				})
			}
			node := func(router *vnet.Router, ip string) *vnet.Net {
				n, e := vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{ip}})
				check(e)
				check(router.AddNet(n))
				return n
			}
			endpoint := func(cidr, public, private string, typ vnet.NATType) *vnet.Net {
				if typ.Mode == vnet.NATModeNAT1To1 {
					public += "/" + private
				}
				lan, e := vnet.NewRouter(&vnet.RouterConfig{CIDR: cidr, StaticIPs: []string{public}, NATType: &typ, LoggerFactory: factory})
				check(e)
				check(wan.AddRouter(lan))
				return node(lan, private)
			}
			var a, b transport.Net
			a = endpoint("10.31.0.0/24", "198.51.100.2", "10.31.0.8", tc.viewer)
			b = endpoint("10.32.0.0/24", "203.0.113.2", "10.32.0.9", tc.host)
			var gateway *labGateway
			handover := tc.name == "dual-v6-to-lease"
			var lostIPv6 atomic.Bool
			if handover {
				// The simulated IPv6 carrier has a separate endpoint. Keep
				// the IPv4 STUN and PCP sockets live across this outage.
				wan.AddChunkFilter(func(c vnet.Chunk) bool {
					return !lostIPv6.Load() || (!c.SourceAddr().(*net.UDPAddr).IP.Equal(net.IPv4(192, 0, 2, 11)) &&
						!c.DestinationAddr().(*net.UDPAddr).IP.Equal(net.IPv4(192, 0, 2, 11)))
				})
			}
			if strings.HasPrefix(tc.name, "hard-hard-lease") || handover {
				gateway = virtualGateway(b, node(wan, "192.0.2.27"))
				defer gateway.lease.cancel()
				b = gateway
			}
			if strings.HasPrefix(tc.name, "dual-") {
				drop := !strings.HasPrefix(tc.name, "dual-v6-open") && !handover
				a = dualLab{a, node(wan, "192.0.2.11"), 11, drop}
				b = dualLab{b, node(wan, "192.0.2.12"), 12, drop}
			}
			svc := node(wan, srv)
			// vnet generates MACs with a global counter. Build the topology
			// serially and only then exercise independent networks in parallel.
			t.Parallel()
			check(wan.Start())
			defer wan.Stop()
			socket, e := svc.ListenPacket("udp4", srv+":3478")
			check(e)
			primary := strings.HasPrefix(tc.name, "primary-")
			drops := 0
			if tc.dropFirst {
				drops = 1
			}
			if tc.name == "primary-loss-two" {
				drops = 2
			} else if tc.name == "primary-blackout" {
				drops = 3
			}
			var requests atomic.Int32
			done := make(chan struct{})
			go func() {
				defer close(done)
				seen := map[string]int{}
				buf := make([]byte, 1500)
				for {
					n, addr, e := socket.ReadFrom(buf)
					if e != nil {
						return
					}
					m := stun.Message{Raw: buf[:n]}
					if m.Decode() != nil || m.Type != stun.BindingRequest {
						continue
					}
					requests.Add(1)
					seen[addr.String()]++
					if seen[addr.String()] <= drops && (!strings.HasPrefix(tc.name, "warm-") || addr.(*net.UDPAddr).IP.String() == "198.51.100.2") {
						continue
					}
					udp := addr.(*net.UDPAddr)
					msg, e := stun.Build(stun.NewTransactionIDSetter(m.TransactionID), stun.BindingSuccess, &stun.XORMappedAddress{IP: udp.IP, Port: udp.Port})
					if e != nil {
						return
					}
					if _, e = socket.WriteTo(msg.Raw, addr); e != nil {
						return
					}
				}
			}()
			defer func() { socket.Close(); <-done }()
			link := func(n transport.Net) *Link {
				endpoint := "stun:" + srv + ":3478"
				if primary {
					endpoint, n = "stun:gateway.example.invalid:443", labPrimary{n}
				}
				l, e := linkOnNetwork(endpoint, "", "auto", false, n)
				check(e)
				return l
			}
			caller := link(a)
			defer caller.Close()
			var openingLoss *lossNet
			if strings.HasSuffix(tc.name, "-opening-loss") {
				openingLoss = &lossNet{Net: b}
				b = openingLoss
			}
			callee := link(b)
			defer callee.Close()
			check(caller.EnableVideoReceiver())
			start := time.Now()
			if strings.HasPrefix(tc.name, "warm-") {
				start = labWarm(t, tc.name, caller, callee)
			} else if tc.trickle {
				if !labTrickle(t, caller, callee) && !primary {
					t.Fatal("missing STUN candidate")
				}
			} else {
				offer, e := caller.Offer()
				check(e)
				answer, e := callee.Answer(offer)
				check(e)
				if !strings.Contains(offer, " typ srflx") || !strings.Contains(answer, " typ srflx") {
					t.Fatal("missing STUN candidate")
				}

				check(caller.Accept(answer))
			}
			gathered := time.Since(start)
			waitReady := caller.Ready
			if primary {
				waitReady = caller.ViewerReady
			}
			ready := waitReady(7000)
			t.Logf("scenario=%s requests=%d gather=%s ready=%t after %s", tc.name, requests.Load(), gathered.Round(time.Millisecond), ready, time.Since(start).Round(time.Millisecond))
			if tc.name == "first-check-lost" && !lostCheck.Load() {
				t.Fatal("first outbound packet not dropped")
			}
			if ready != tc.expected {
				t.Fatalf("want ready=%t", tc.expected)
			}
			if primary && int(requests.Load()) != 2*min(3, drops+1) {
				t.Fatalf("unexpected binding count %d", requests.Load())
			}
			if ready {
				if openingLoss != nil {
					verifyOpeningLoss(t, caller, callee, openingLoss)
				}
				if strings.HasPrefix(tc.name, "dual-") {
					via6 := strings.HasPrefix(tc.name, "dual-v6-open") || handover
					if !strings.Contains(caller.pc.LocalDescription().SDP, "2001:db8:1::") || via6 != strings.Contains(selected(caller), ":") || via6 != strings.Contains(selected(callee), ":") {
						t.Fatalf("wrong family %s, %s", selected(caller), selected(callee))
					}
					check(callee.WriteVideo([]byte{1}, []byte{0, 0, 0, 3, 0x65, 1, 0x80}, 3000))
					data, err := caller.ReadVideo(1500)
					check(err)
					if len(data) != 12 || data[4] != 1 {
						t.Fatalf("SRTP payload: %x", data)
					}
				}
				check(caller.Send([]byte("probe")))
				msg, e := callee.Read(1500)
				check(e)
				if string(msg) != "probe" {
					t.Fatal("missing payload")
				}
				if primary {
					check(callee.WriteVideo([]byte{7}, []byte{0, 0, 0, 3, 0x65, 1, 0x80}, 3000))
					frame, err := caller.ReadVideo(1500)
					check(err)
					if len(frame) != 12 || frame[4] != 7 {
						t.Fatal("missing first video payload")
					}
				}
				if gateway != nil {
					if handover {
						checkDualHandoff(t, caller, callee, gateway, &lostIPv6)
					}
					if !gateway.verified.Load() || selected(callee) != "192.0.2.27" {
						t.Fatalf("unproven lease %v %s", gateway.verified.Load(), selected(callee))
					}
					check(callee.WriteVideo([]byte{2}, []byte{0, 0, 0, 3, 0x65, 2, 0x80}, 3000))
					frame, err := caller.ReadVideo(1000)
					check(err)
					if len(frame) != 12 || frame[4] != 2 {
						t.Fatal("no leased video")
					}

				}
			}
			if gateway != nil {
				if !ready && (!gateway.verified.Load() || selected(caller) != "" || selected(callee) != "") {
					t.Fatal("mapping alone must not prove connectivity")
				}
				gateway.lease.cancel()
				select {
				case port := <-gateway.removed:
					if port != 41855 {
						t.Fatal("wrong delete")
					}
				case <-time.After(time.Second):
					t.Fatal("did not relinquish lease")
				}
			}
		})
	}
}

// Production batch protocol, in-memory signalling only. Initial descriptions
// overlap discovery. The phone polls the host over the paired RPC in the app.
func labTrickle(t *testing.T, a, b *Link) bool {
	t.Helper()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a.EnableTrickle()
	offer, e := a.Offer()
	check(e)
	answer, e := b.Answer(offer)
	check(e)
	check(a.Accept(answer))
	for _, delay := range []int{0, 80, 150, 250, 400, 650, 900} {
		time.Sleep(time.Duration(delay) * time.Millisecond)
		out := a.CandidateBatch()
		check(b.ApplyBatch(out))
		in := b.CandidateBatch()
		check(a.ApplyBatch(in))
		if a.ExchangeDone(out) {
			return strings.Contains(out, " typ srflx") && strings.Contains(in, " typ srflx")
		}

	}
	t.Fatal("candidate exchange did not finish")
	return false
}

// Reproduce the frozen phone offer with exactly the same network and ICE
// implementation as the deferred snapshot. Withhold both candidate batches
// for 400 ms, then require both trials to deliver video and control.
func labWarm(t *testing.T, name string, a, b *Link) time.Time {
	t.Helper()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	frozen, legacy := name == "warm-frozen", name == "warm-legacy"
	begun := time.Now()
	check(a.PrepareOffer())
	var offer string
	var err error
	if frozen {
		a.EnableTrickle()
		offer, err = a.Offer()
		check(err)
	}
	time.Sleep(time.Until(begun.Add(700 * time.Millisecond)))
	if !strings.Contains(a.pc.LocalDescription().SDP, " typ srflx") {
		t.Fatal("fixture did not collect late mapping")
	}
	click := time.Now()
	if !frozen {
		if a.CandidateBatch() != "" {
			t.Fatal("exchange started during warmup")
		}
		if !legacy {
			a.EnableTrickle()
		}
		offer, err = a.Offer()
		check(err)
	}
	if strings.Contains(offer, " typ srflx") == frozen || strings.Contains(offer, trickleAttribute) == legacy {
		t.Fatal("wrong warm snapshot or capability")
	}
	answer, err := b.Answer(offer)
	check(err)
	check(a.Accept(answer))
	early := a.Ready(400)
	if early == frozen {
		t.Fatalf("early connect=%t", early)
	}
	if !early {
		check(b.ApplyBatch(a.CandidateBatch()))
		check(a.ApplyBatch(b.CandidateBatch()))
	}
	if !a.Ready(3000) || !b.Ready(3000) {
		t.Fatal("warm control unavailable")
	}
	if legacy && (a.CandidateBatch() != "" || b.CandidateBatch() != "") {
		t.Fatal("legacy upgrade")
	}
	check(b.WriteVideo([]byte{7}, []byte{0, 0, 0, 3, 0x65, 1, 0x80}, 3000))
	data, err := a.ReadVideo(1500)
	check(err)
	if len(data) != 12 || data[4] != 7 {
		t.Fatal("warm video")
	}
	t.Logf("warm case=%s early=%t frameUs=%d", name, early, time.Since(click).Microseconds())
	return click
}

// Break IPv6 only once the desktop's secondary mapping has been verified.
// After the migration the caller checks a second SRTP frame and deletion.
func checkDualHandoff(t *testing.T, caller, callee *Link, gateway *labGateway, lostIPv6 *atomic.Bool) {
	t.Helper()
	deadline := time.Now().Add(4500 * time.Millisecond)
	for !caller.planner.backup.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !caller.planner.backup.Load() || !gateway.verified.Load() || !strings.Contains(selected(caller), ":") || !strings.Contains(selected(callee), ":") {
		t.Fatal("missing verified backup for IPv6")
	}
	switched := time.Now()
	lostIPv6.Store(true)
	caller.NetworkChanged()
	for time.Since(switched) < 3*time.Second && (strings.Contains(selected(caller), ":") || selected(callee) != "192.0.2.27") {
		time.Sleep(5 * time.Millisecond)
	}
	if net.ParseIP(selected(caller)).To4() == nil || selected(callee) != "192.0.2.27" {
		t.Fatalf("failed to switch on the existing connection: %s %s", selected(caller), selected(callee))
	}
	if err := caller.Send([]byte("after-v6")); err != nil {
		t.Fatal(err)
	}
	next, err := callee.Read(1200)
	if err != nil {
		t.Fatal(err)
	}
	if string(next) != "after-v6" {
		t.Fatal("missing or replayed command")
	}
	t.Logf("verified dual-stack handover and control in %s", time.Since(switched))
}
