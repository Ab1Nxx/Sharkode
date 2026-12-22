package peer

import (
	"net"
	"net/netip"
	"testing"

	"github.com/pion/logging"
	"github.com/pion/transport/v5/vnet"
)

func TestDirectHostPortLease(t *testing.T) {
	ip := netip.MustParseAddr("192.0.2.8")
	router, err := vnet.NewRouter(&vnet.RouterConfig{
		CIDR: "192.0.2.0/24", LoggerFactory: logging.NewDefaultLoggerFactory(),
	})
	if err != nil {
		t.Fatal(err)
	}
	base, err := vnet.NewNet(&vnet.NetConfig{StaticIPs: []string{ip.String()}})
	if err != nil {
		t.Fatal(err)
	}
	if err = router.AddNet(base); err != nil {
		t.Fatal(err)
	}
	if err = router.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = router.Stop() })

	addr := net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, directHostPort))
	listener, err := base.ListenUDP("udp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	newLease := func() *routeNet {
		r := &routeNet{Net: base, directHost: &directHostLease{sockets: make(map[netip.Addr]*directHostSocket)}}
		t.Cleanup(r.releaseDirectHost)
		return r
	}
	first, second := newLease(), newLease()
	if c := first.AdditionalHostUDP("occupied", ip); c != nil {
		_ = c.Close()
		t.Fatal("occupied port should leave the ordinary ICE candidates available")
	}
	_ = listener.Close()

	oldConn := first.AdditionalHostUDP("previous", ip)
	if oldConn == nil {
		t.Fatal("fixed port unavailable after it was released")
	}
	newConn := second.AdditionalHostUDP("incoming", ip)
	if newConn == nil {
		_ = oldConn.Close()
		t.Fatal("incoming offer could not reuse the existing socket")
	}
	_ = oldConn.Close()
	first.releaseDirectHost()
	later := newLease()
	laterConn := later.AdditionalHostUDP("next", ip)
	if laterConn == nil || laterConn.LocalAddr().String() != addr.String() {
		_ = newConn.Close()
		t.Fatal("closing the previous offer released the shared listener too early")
	}
	_ = laterConn.Close()
	_ = newConn.Close()
	second.releaseDirectHost()
	later.releaseDirectHost()
	listener, err = base.ListenUDP("udp4", addr)
	if err != nil {
		t.Fatal("listener survived the last offer:", err)
	}
	_ = listener.Close()
}
