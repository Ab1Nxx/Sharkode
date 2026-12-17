// Package natbehavior is an operator-only diagnostic. It is not run by
// signing in or starting a preview. Never accept a server supplied by a peer.
package natbehavior

import (
	"github.com/pion/stun/v4"
	"net"
	"net/netip"
	"time"
)

type Result struct{ Mapping, Filtering string }
type Endpoints [4]netip.AddrPort

func Grid(a, b netip.AddrPort) (Endpoints, bool) {
	if !a.Addr().Is4() || !b.Addr().Is4() || !a.Addr().IsGlobalUnicast() || !b.Addr().IsGlobalUnicast() ||
		a.Addr() == b.Addr() || a.Port() == b.Port() || a.Port() == 0 || b.Port() == 0 {
		return Endpoints{}, false
	}
	return Endpoints{a, netip.AddrPortFrom(a.Addr(), b.Port()), netip.AddrPortFrom(b.Addr(), a.Port()), b}, true
}
func addr(a netip.AddrPort) (net.IP, int) { return a.Addr().AsSlice(), int(a.Port()) }
func matches(a netip.AddrPort, ip net.IP, port int) bool {
	return int(a.Port()) == port && ip.Equal(a.Addr().AsSlice())
}

// Answer only on the preconfigured grid. CHANGE-REQUEST can select one
// of its four sockets, never an arbitrary response destination or port.
// Padding prevents reflection amplification.
func (grid Endpoints) Reply(raw []byte, index int, client netip.AddrPort) ([]byte, int) {
	if len(raw) < 64 || len(raw) > 256 || index < 0 || index > 3 || client.Port() < 1024 || !client.Addr().Is4() {
		return nil, 0
	}
	var req stun.Message
	if stun.Decode(raw, &req) != nil || req.Type != stun.BindingRequest {
		return nil, 0
	}
	change, e := req.Get(stun.AttrChangeRequest)
	if e != nil || len(change) != 4 || change[0]|change[1]|change[2] != 0 || change[3]&^6 != 0 {
		return nil, 0
	}
	out := index ^ int(change[3]>>1)
	ip, port := addr(client)
	src, p := addr(grid[out])
	other, q := addr(grid[index^3])
	reply, e := stun.Build(stun.NewTransactionIDSetter(req.TransactionID), stun.BindingSuccess,
		&stun.XORMappedAddress{IP: ip, Port: port}, &stun.ResponseOrigin{IP: src, Port: p}, &stun.OtherAddress{IP: other, Port: q})
	if e != nil || len(reply.Raw) > len(raw) {
		return nil, 0
	}
	return reply.Raw, out
}

func (grid Endpoints) Probe(c net.PacketConn) Result {
	defer c.SetDeadline(time.Time{})
	query := func(index, change int) netip.AddrPort {
		var buf [512]byte
		dst := net.UDPAddrFromAddrPort(grid[index])
		expected := grid[index^(change>>1)]
		for i := 0; i < 2; i++ {
			req, err := stun.Build(stun.TransactionID, stun.BindingRequest, stun.RawAttribute{Type: stun.AttrChangeRequest, Value: []byte{0, 0, 0, byte(change)}}, stun.RawAttribute{Type: stun.AttrPadding, Value: make([]byte, 40)})
			if err != nil {
				return netip.AddrPort{}
			}
			c.SetDeadline(time.Now().Add(450 * time.Millisecond))
			if _, err = c.WriteTo(req.Raw, dst); err != nil {
				return netip.AddrPort{}
			}
			for reads := 0; reads < 8; reads++ {
				n, remote, e := c.ReadFrom(buf[:])
				if e != nil {
					break
				}
				source, ok := remote.(*net.UDPAddr)
				if !ok || !matches(expected, source.IP, source.Port) {
					continue
				}
				var msg stun.Message
				var origin stun.ResponseOrigin
				var other stun.OtherAddress
				var xor stun.XORMappedAddress
				if stun.Decode(buf[:n], &msg) != nil || msg.Type != stun.BindingSuccess || msg.TransactionID != req.TransactionID ||
					origin.GetFrom(&msg) != nil || !matches(expected, origin.IP, origin.Port) ||
					other.GetFrom(&msg) != nil || !matches(grid[index^3], other.IP, other.Port) || xor.GetFrom(&msg) != nil {
					continue
				}
				ip, ok := netip.AddrFromSlice(xor.IP)
				if ok && ip.Unmap().Is4() && xor.Port > 0 {
					return netip.AddrPortFrom(ip.Unmap(), uint16(xor.Port))
				}
			}
		}
		return netip.AddrPort{}
	}
	r := Result{"unknown", "unknown"}
	a := query(0, 0)
	if !a.IsValid() {
		return r
	}
	// Filter tests MUST precede opening outbound state for the other address.
	if v := query(0, 6); v == a {
		r.Filtering = "independent"
	} else if v = query(0, 2); v == a {
		r.Filtering = "address-likely"
	} else if query(0, 0) == a {
		r.Filtering = "port-or-loss"
	}
	b := query(2, 0)
	if !b.IsValid() {
		return r
	}
	if b == a {
		r.Mapping = "independent"
	} else if d := query(3, 0); d.IsValid() {
		if d == b {
			r.Mapping = "address"
		} else {
			r.Mapping = "address-port"
		}
	}
	if query(0, 0) != a {
		return Result{"unstable", "unknown"}
	}
	return r
}
