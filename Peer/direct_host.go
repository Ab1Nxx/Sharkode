package peer

import (
	"net"
	"net/netip"
	"sync"

	"github.com/pion/ice/v4"
)

const (
	directPortAttribute = "a=x-sharkode-direct-port:1\r\n"
	directHostPort      = 52918
)

type directHostSocket struct {
	mux   *ice.UDPMuxDefault
	users int
}

// The current and incoming sessions may overlap during a handover. Share the
// listening socket, and give each ICE generation its own Pion mux connection.
type directHostLease struct {
	sockets map[netip.Addr]*directHostSocket
}

var directHostPorts = struct {
	sync.Mutex
	sockets map[netip.Addr]*directHostSocket
}{sockets: make(map[netip.Addr]*directHostSocket)}

func (r *routeNet) AdditionalHostUDP(ufrag string, ip netip.Addr) net.PacketConn {
	if r.directHost == nil || !usableDirectIP(ip) || r.overlay[ip] || overlayAddress(ip) {
		return nil
	}
	directHostPorts.Lock()
	defer directHostPorts.Unlock()
	if r.directHost.sockets == nil {
		return nil
	}
	bound := r.directHost.sockets[ip]
	if bound == nil {
		bound = directHostPorts.sockets[ip]
		if bound == nil || bound.mux.IsClosed() {
			family := "udp4"
			if ip.Is6() {
				family = "udp6"
			}
			addr := net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip, directHostPort))
			conn, err := r.Net.ListenUDP(family, addr)
			if err != nil {
				return nil // Keep the usual ephemeral candidates if the port is occupied.
			}
			bound = &directHostSocket{mux: ice.NewUDPMuxDefault(ice.UDPMuxParams{UDPConn: conn})}
			directHostPorts.sockets[ip] = bound
		}
		r.directHost.sockets[ip] = bound
		bound.users++
	}
	conn, _ := bound.mux.GetConn(ufrag, bound.mux.LocalAddr())
	return conn
}

func (r *routeNet) releaseDirectHost() {
	if r.directHost == nil {
		return
	}
	directHostPorts.Lock()
	defer directHostPorts.Unlock()
	for ip, bound := range r.directHost.sockets {
		bound.users--
		if bound.users == 0 {
			if directHostPorts.sockets[ip] == bound {
				delete(directHostPorts.sockets, ip)
			}
			_ = bound.mux.Close()
		}
	}
	r.directHost.sockets = nil
}
