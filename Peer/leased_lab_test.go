//go:build natlab

package peer

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/stun/v4"
	"github.com/pion/transport/v5"
)

// A virtual gateway, not a real router. Only the first socket that contacts
// the lab's STUN responder can get this mapping. All other sockets still
// run through endpoint-dependent mapping and filtering in vnet.
type labGateway struct {
	transport.Net
	external          transport.Net
	claimed, verified atomic.Bool
	removed           chan uint16
	lease             portSession
}

func virtualGateway(private, public transport.Net) *labGateway {
	ctx, cancel := context.WithCancel(context.Background())
	return &labGateway{Net: private, external: public, removed: make(chan uint16, 1), lease: portSession{ctx: ctx, cancel: cancel}}
}
func (g *labGateway) ListenUDP(network string, local *net.UDPAddr) (transport.UDPConn, error) {
	c, err := g.Net.ListenUDP(network, local)
	if err != nil {
		return nil, err
	}
	return &gatewaySocket{UDPConn: c, g: g, closed: make(chan struct{})}, nil
}

type gatewaySocket struct {
	transport.UDPConn
	g          *labGateway
	once, stop sync.Once
	public     atomic.Pointer[publishedPort]
	closed     chan struct{}
}
type publishedPort struct {
	transport.UDPConn
	verify func(*net.UDPAddr, <-chan struct{})
}

func (s *gatewaySocket) claim() {
	alias, err := s.g.external.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(192, 0, 2, 27), Port: 41855})
	if err != nil {
		return
	}
	c, r := net.Pipe()
	go func() {
		defer r.Close()
		r.SetDeadline(time.Now().Add(10 * time.Second))
		b := make([]byte, 60)
		if _, e := io.ReadFull(r, b); e != nil || b[1] != 1 || b[36] != 17 {
			return
		}
		b[1] = 129
		binary.BigEndian.PutUint32(b[8:], 1000)
		addr := netip.MustParseAddr("192.0.2.27").As16()
		copy(b[44:], addr[:])
		binary.BigEndian.PutUint16(b[42:], 41855)
		if _, e := r.Write(b); e != nil {
			return
		}
		if _, e := io.ReadFull(r, b); e != nil || binary.BigEndian.Uint32(b[4:]) != 0 {
			return
		}
		_ = alias.Close()
		s.g.removed <- binary.BigEndian.Uint16(b[42:])
	}()
	local := s.LocalAddr().(*net.UDPAddr).AddrPort()
	m := mappingRequest{local: netip.AddrPortFrom(local.Addr().Unmap(), local.Port()), nonce: [12]byte{3, 8, 7}}
	verify := s.g.lease.begin(m, c)
	if verify == nil {
		_ = alias.Close()
		return
	}
	s.public.Store(&publishedPort{alias, verify})
	select {
	case <-s.closed:
		_ = alias.Close()
	default:
	}
}
func (s *gatewaySocket) WriteTo(b []byte, addr net.Addr) (int, error) {
	if addr.String() == "192.0.2.53:3478" {
		s.once.Do(func() {
			if s.g.claimed.CompareAndSwap(false, true) {
				s.claim()
			}
		})
	}
	if p := s.public.Load(); p != nil {
		return p.WriteTo(b, addr)
	}
	return s.UDPConn.WriteTo(b, addr)
}
func (s *gatewaySocket) ReadFrom(b []byte) (int, net.Addr, error) {
	p := s.public.Load()
	if p == nil {
		return s.UDPConn.ReadFrom(b)
	}
	n, addr, err := p.ReadFrom(b)
	if err == nil && addr.String() == "192.0.2.53:3478" {
		msg := stun.Message{Raw: b[:n]}
		var mapped stun.XORMappedAddress
		if msg.Decode() == nil && mapped.GetFrom(&msg) == nil && mapped.IP.Equal(net.IPv4(192, 0, 2, 27)) && mapped.Port == 41855 {
			p.verify(&net.UDPAddr{IP: mapped.IP, Port: mapped.Port}, s.closed)
			s.g.verified.Store(true)
		}
	}
	return n, addr, err
}
func (s *gatewaySocket) Close() error {
	s.stop.Do(func() {
		close(s.closed)
		if p := s.public.Load(); p != nil {
			_ = p.Close()
		}
	})
	return s.UDPConn.Close()
}
