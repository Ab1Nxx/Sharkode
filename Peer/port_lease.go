package peer

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"
)

// Only the desktop settings surface grants permission. Never read a router,
// external port, or consent bit from a signalling message.
var mapping struct {
	sync.Mutex
	allowed bool
	grant   uint64
	current *portSession
}

type portSession struct {
	grant uint64

	ctx    context.Context
	cancel context.CancelFunc
}

func SetMappingAllowed(on bool) {
	mapping.Lock()
	defer mapping.Unlock()
	if !on {
		mapping.grant++
	}
	mapping.allowed = on
	if !on && mapping.current != nil {
		mapping.current.cancel()
	}
}
func newPortSession() *portSession {
	mapping.Lock()
	defer mapping.Unlock()
	if !mapping.allowed {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &portSession{grant: mapping.grant, ctx: ctx, cancel: cancel}
}
func (s *portSession) reserve() bool {
	mapping.Lock()
	defer mapping.Unlock()
	if !mapping.allowed || s.grant != mapping.grant || mapping.current != nil || s.ctx.Err() != nil {
		return false
	}
	mapping.current = s
	return true
}
func (s *portSession) release() {
	mapping.Lock()
	if mapping.current == s {
		mapping.current = nil
	}
	mapping.Unlock()
}

const leaseSeconds = 90

type mappingRequest struct {
	local   netip.AddrPort
	remote  netip.AddrPort
	nonce   [12]byte
	checked time.Time
	epoch   uint32
}

func (m mappingRequest) packet(seconds uint32) []byte {
	b := make([]byte, 60)
	b[0], b[1], b[36] = 2, 1, 17
	binary.BigEndian.PutUint32(b[4:], seconds)
	ip := m.local.Addr().As16()
	copy(b[8:], ip[:])
	copy(b[24:], m.nonce[:])
	binary.BigEndian.PutUint16(b[40:], m.local.Port())
	if m.remote.IsValid() {
		binary.BigEndian.PutUint16(b[42:], m.remote.Port())
		external := m.remote.Addr().As16()
		copy(b[44:], external[:])
	}
	return b
}
func (m mappingRequest) parse(b []byte) (netip.AddrPort, uint32, error) {
	bad := errors.New("no verified PCP mapping")
	if len(b) < 60 || b[0] != 2 || b[1] != 129 || b[3] != 0 || b[36] != 17 || !bytes.Equal(b[24:36], m.nonce[:]) || binary.BigEndian.Uint16(b[40:]) != m.local.Port() {
		return netip.AddrPort{}, 0, bad
	}
	addr := netip.AddrFrom16([16]byte(b[44:60])).Unmap()
	port := binary.BigEndian.Uint16(b[42:])
	if !addr.Is4() || !addr.IsGlobalUnicast() || addr.IsPrivate() || shared4.Contains(addr) || port == 0 {
		return netip.AddrPort{}, 0, bad
	}
	return netip.AddrPortFrom(addr, port), binary.BigEndian.Uint32(b[4:]), nil
}
func routerLocal(ip, router netip.Addr) bool {
	if !ip.Is4() || !ip.IsPrivate() || !router.Is4() || !router.IsPrivate() || ip == router {
		return false
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		subnet, ok := a.(*net.IPNet)
		if ok && interfaceIP(a) == ip && subnet.Contains(net.IP(router.AsSlice())) {
			return true
		}
	}
	return false
}
func (m *mappingRequest) request(c net.Conn) (netip.AddrPort, uint32, error) {
	c.SetDeadline(time.Now().Add(230 * time.Millisecond))
	if _, err := c.Write(m.packet(leaseSeconds)); err != nil {
		return netip.AddrPort{}, 0, err
	}
	var buf [1100]byte
	n, err := c.Read(buf[:])
	if err != nil {
		return netip.AddrPort{}, 0, err
	}
	address, ttl, err := m.parse(buf[:n])
	if err != nil {
		return address, ttl, err
	}
	// Keep the returned endpoint for targeted deletion even if renewal
	// replaces the port or the router lost state. Never silently migrate.
	m.remote = address
	epoch, now := binary.BigEndian.Uint32(buf[8:]), time.Now()
	if !m.checked.IsZero() {
		// RFC 6887 §8.5. We relinquish a suspect lease and require a new
		// STUN check on the next session rather than reopening it blindly.
		client := int64(now.Sub(m.checked) / time.Second)
		server := int64(epoch) - int64(m.epoch)
		if server < -2 || client+2 < server-server/16 || server+2 < client-client/16 {
			return address, 0, errors.New("PCP gateway epoch changed")
		}
	}
	m.epoch, m.checked = epoch, now
	return address, ttl, nil
}
func (m mappingRequest) remove(c net.Conn) {
	c.SetWriteDeadline(time.Now().Add(120 * time.Millisecond))
	_, _ = c.Write(m.packet(0))
	_ = c.Close()
}

// The candidate socket remains owned by ICE. Use a separate PCP control
// socket, and verify the lease against STUN on the actual candidate port.
func (r *routeNet) BeginMapping(local, server *net.UDPAddr) func(*net.UDPAddr, <-chan struct{}) {
	s := r.lease
	if s == nil || server == nil || local == nil || server.Port != 443 || server.IP.String() != "192.0.2.45" {
		return nil
	}
	ip := local.AddrPort().Addr().Unmap()
	if local.Port < 1024 || !ip.IsPrivate() || !ip.Is4() {
		return nil
	}
	router := defaultRouter(ip)
	if !routerLocal(ip, router) {
		return nil
	}
	// reserve serializes setup and the entire lease. Every failed setup
	// releases the slot so a later candidate can retry on this same session.
	return s.startMapping(netip.AddrPortFrom(ip, uint16(local.Port)), router, net.DialUDP)
}
func (s *portSession) startMapping(local netip.AddrPort, router netip.Addr, dial func(string, *net.UDPAddr, *net.UDPAddr) (*net.UDPConn, error)) func(*net.UDPAddr, <-chan struct{}) {
	ip := local.Addr()
	if !s.reserve() {
		return nil
	}
	m := mappingRequest{local: local}
	if _, e := rand.Read(m.nonce[:]); e != nil {
		s.release()
		return nil
	}
	c, e := dial("udp4", &net.UDPAddr{IP: ip.AsSlice()}, &net.UDPAddr{IP: router.AsSlice(), Port: 5351})
	if e != nil {
		s.release()
		return nil
	}
	return s.begin(m, c)
}
func (s *portSession) begin(m mappingRequest, c net.Conn) func(*net.UDPAddr, <-chan struct{}) {
	mapped, ttl, e := m.request(c)
	if e != nil || ttl < 30 || ttl > 120 || s.ctx.Err() != nil {
		m.remove(c)
		s.release()
		return nil
	}
	type verification struct {
		ok     bool
		closed <-chan struct{}
	}
	result := make(chan verification, 1)
	go func() {
		defer s.release()
		defer func() { m.remove(c) }()
		var closed <-chan struct{}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(2 * time.Second):
			return
		case v := <-result:
			closed = v.closed
			if !v.ok {
				return
			}
		}
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-closed:
				return
			case <-time.After(time.Duration(ttl) * time.Second / 2):
				if s.ctx.Err() != nil || time.Since(m.checked) >= time.Duration(ttl)*time.Second {
					return
				}
				select {
				case <-closed:
					return
				default:
				}
				next, life, err := m.request(c)
				if err != nil || next != mapped || life < 30 || life > 120 {
					return
				}
				ttl = life
			}
		}
	}()
	return func(observed *net.UDPAddr, closed <-chan struct{}) {
		ok := observed != nil && observed.AddrPort().Addr().Unmap() == mapped.Addr() && observed.Port == int(mapped.Port())
		select {
		case result <- verification{ok, closed}:
		default:
		}
	}
}
