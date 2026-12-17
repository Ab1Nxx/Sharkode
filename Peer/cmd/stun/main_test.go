package main

import (
	"github.com/pion/stun/v4"
	"net"
	"net/netip"
	"testing"
)

func TestDualStackBinding(t *testing.T) {
	for _, host := range []string{"192.0.2.5", "2001:db8:11:22:3344:5566:7788:99aa"} {
		req := stun.MustBuild(stun.TransactionID, stun.BindingRequest)
		src := &net.UDPAddr{IP: net.ParseIP(host), Port: 53129}
		m := new(stun.Message)
		if err := stun.Decode(response(req.Raw, src), m); err != nil {
			t.Fatal(err)
		}
		var address stun.XORMappedAddress
		if err := address.GetFrom(m); err != nil || !address.IP.Equal(src.IP) || address.Port != src.Port || m.TransactionID != req.TransactionID || m.Type != stun.BindingSuccess {
			t.Fatalf("invalid response for %s: %v %v", host, address, err)
		}
		if response(req.Raw[:19], src) != nil || response(m.Raw, src) != nil {
			t.Fatal("accepted invalid request")
		}
	}
}
func TestQuota(t *testing.T) {
	key := func(s string) netip.Addr { return quotaKey(netip.MustParseAddr(s)) }
	if key("2001:db8::1") != key("2001:db8::2") || key("2001:db8::1") == key("2001:db8:0:1::1") || key("192.0.2.1") == key("192.0.2.2") {
		t.Fatal("incorrect limits")
	}
}
