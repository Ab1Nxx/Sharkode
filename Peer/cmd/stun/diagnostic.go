package main

import (
	"fmt"
	"net"
	"net/netip"
	"time"

	"sharkode/peer/internal/natbehavior"
)

// A separate, opt-in diagnostic deployment, never a change to normal UDP 443.
// All four advertised endpoints must be assigned locally before serving.
func diagnostic(primary, other string) error {
	a, _ := netip.ParseAddrPort(primary)
	b, _ := netip.ParseAddrPort(other)
	grid, ok := natbehavior.Grid(a, b)
	if !ok {
		return fmt.Errorf("two independent diagnostic addresses and ports are required")
	}
	var sockets [4]*net.UDPConn
	for i, v := range grid {
		c, e := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(v))
		if e != nil {
			return e
		}
		sockets[i] = c
		defer c.Close()
	}
	done := make(chan error, 4)
	for index, c := range sockets {
		go func() {
			var buf [512]byte
			perIP := map[netip.Addr]int{}
			total := 0
			started := time.Now()
			for {
				n, src, e := c.ReadFromUDPAddrPort(buf[:])
				if e != nil {
					done <- e
					return
				}
				if time.Since(started) >= time.Second {
					clear(perIP)
					total = 0
					started = time.Now()
				}
				if total >= 256 || perIP[src.Addr()] >= 12 {
					continue
				}
				data, out := grid.Reply(buf[:n], index, src)
				if len(data) == 0 {
					continue
				}
				total++
				perIP[src.Addr()]++
				_, _ = sockets[out].WriteToUDPAddrPort(data, src)
			}
		}()
	}
	return <-done
}
