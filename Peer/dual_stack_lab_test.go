//go:build natlab

package peer

import (
	"net"
	"syscall"

	"github.com/pion/transport/v5"
)

// Pion vnet carries IPv4. These two private virtual carrier addresses
// provide a second, family-isolated link. ICE, SDP, STUN checks, DTLS and
// media see documentation-prefix IPv6 addresses. No host network is used.
type dualLab struct {
	transport.Net
	carrier transport.Net
	id      byte
	drop    bool
}

func (n dualLab) Interfaces() ([]*transport.Interface, error) {
	list, e := n.Net.Interfaces()
	iface := transport.NewInterface(net.Interface{Name: "v6", Flags: net.FlagUp, MTU: 1500})
	iface.AddAddress(&net.IPNet{IP: labV6(n.id), Mask: net.CIDRMask(64, 128)})
	return append(list, iface), e
}
func labV6(id byte) net.IP { ip := net.ParseIP("2001:db8:1::"); ip[15] = id; return ip }
func (n dualLab) ListenUDP(network string, addr *net.UDPAddr) (transport.UDPConn, error) {
	if addr == nil || addr.IP.To4() != nil {
		return n.Net.ListenUDP(network, addr)
	}
	if addr == nil || !addr.IP.Equal(labV6(n.id)) {
		return nil, syscall.EADDRNOTAVAIL
	}
	c, e := n.carrier.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(192, 0, 2, n.id), Port: addr.Port})
	if e != nil {
		return nil, e
	}
	return v6Socket{c, n.id, n.drop}, nil
}

type v6Socket struct {
	transport.UDPConn
	id   byte
	drop bool
}

func (c v6Socket) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: labV6(c.id), Port: c.UDPConn.LocalAddr().(*net.UDPAddr).Port}
}
func (c v6Socket) WriteTo(b []byte, dst net.Addr) (int, error) {
	dest := dst.(*net.UDPAddr)
	other := byte(23) - c.id
	if c.drop || !dest.IP.Equal(labV6(other)) {
		return len(b), nil
	}
	return c.UDPConn.WriteTo(b, &net.UDPAddr{IP: net.IPv4(192, 0, 2, other), Port: dest.Port})
}
func (c v6Socket) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		n, src, e := c.UDPConn.ReadFrom(b)
		if e != nil {
			return n, src, e
		}
		from := src.(*net.UDPAddr)
		other := byte(23) - c.id
		if from.IP.Equal(net.IPv4(192, 0, 2, other)) {
			return n, &net.UDPAddr{IP: labV6(other), Port: from.Port}, nil
		}
	}
}
