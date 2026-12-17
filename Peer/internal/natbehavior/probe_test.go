package natbehavior

import (
	"io"
	"net"
	"net/netip"
	"testing"
	"time"
)

type lab struct {
	net.PacketConn
	grid            Endpoints
	mapping, filter int
	packet          []byte
	from            net.Addr
	destinations    []int
}

func (c *lab) SetDeadline(_ time.Time) error { return nil }
func (c *lab) WriteTo(b []byte, to net.Addr) (int, error) {
	for i, target := range c.grid {
		if to.String() != target.String() {
			continue
		}
		c.destinations = append(c.destinations, i)
		client := netip.AddrPortFrom(netip.MustParseAddr("198.51.100.41"), uint16(41321+(i&c.mapping)))
		reply, out := c.grid.Reply(b, i, client)
		if out&c.filter == i&c.filter {
			c.packet, c.from = reply, net.UDPAddrFromAddrPort(c.grid[out])
		}
		return len(b), nil
	}
	return 0, io.EOF
}
func (c *lab) ReadFrom(b []byte) (int, net.Addr, error) {
	if len(c.packet) == 0 {
		return 0, nil, io.EOF
	}
	n := copy(b, c.packet)
	c.packet = nil
	return n, c.from, nil
}
func TestProbe(t *testing.T) {
	g, ok := Grid(netip.MustParseAddrPort("192.0.2.10:3478"), netip.MustParseAddrPort("192.0.2.11:3479"))
	if !ok {
		t.Fatal("grid")
	}
	for m, expected := range map[int]string{0: "independent", 2: "address", 3: "address-port"} {
		for f, filter := range map[int]string{0: "independent", 2: "address-likely", 3: "port-or-loss"} {
			c := &lab{grid: g, mapping: m, filter: f}
			r := g.Probe(c)
			if r.Mapping != expected || r.Filtering != filter || c.destinations[1] != 0 {
				t.Fatal(m, f, r)
			}
		}
	}
	if _, ok := Grid(g[0], g[1]); ok {
		t.Fatal("single-address false positive")
	}
	if reply, _ := g.Reply(make([]byte, 20), 0, g[1]); reply != nil {
		t.Fatal("amplification")
	}
}
