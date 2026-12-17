// One-shot, operator-owned probes only. Both addresses must be built into
// this diagnostic by the deployer. No runtime target flags or remote input.
package main

import (
	"fmt"
	"log"
	"net"
	"net/netip"
	"sharkode/peer/internal/natbehavior"
)

var primary, alternate string

func main() {
	a, _ := netip.ParseAddrPort(primary)
	b, _ := netip.ParseAddrPort(alternate)
	grid, ok := natbehavior.Grid(a, b)
	if !ok {
		log.Fatal("two approved diagnostic endpoints required")
	}
	c, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		log.Fatal("socket unavailable")
	}
	defer c.Close()
	r := grid.Probe(c)
	fmt.Printf("mapping=%s filtering=%s\n", r.Mapping, r.Filtering)
}
