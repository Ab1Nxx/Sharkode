//go:build (!darwin && !windows) || ios

package peer

import "net/netip"

func defaultRouter(netip.Addr) netip.Addr { return netip.Addr{} }
