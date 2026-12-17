//go:build darwin && !ios

package peer

import (
	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
	"net/netip"
)

func defaultRouter(ip netip.Addr) netip.Addr {
	raw, err := route.FetchRIB(unix.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return netip.Addr{}
	}
	messages, err := route.ParseRIB(route.RIBTypeRoute, raw)
	if err != nil {
		return netip.Addr{}
	}
	for _, msg := range messages {
		r, ok := msg.(*route.RouteMessage)
		if !ok || len(r.Addrs) <= unix.RTAX_GATEWAY || r.Flags&unix.RTF_GATEWAY == 0 || r.Flags&unix.RTF_UP == 0 {
			continue
		}
		dst, dOK := r.Addrs[unix.RTAX_DST].(*route.Inet4Addr)
		gw, gOK := r.Addrs[unix.RTAX_GATEWAY].(*route.Inet4Addr)
		if dOK && gOK && dst.IP == [4]byte{} {
			candidate := netip.AddrFrom4(gw.IP)
			if routerLocal(ip, candidate) {
				return candidate
			}
		}
	}
	return netip.Addr{}
}
