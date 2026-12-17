package peer

import (
	w "github.com/pion/webrtc/v4"
	"strings"
	"testing"
)

func TestInitialSTUNPolicy(t *testing.T) {
	for _, endpoint := range []string{"stun:gateway.example.invalid:443", "stun:192.0.2.45:443", "stun:custom.example:443", ""} {
		for _, full := range []bool{false, true} {
			link, err := NewViewerLink(endpoint, "", "auto", full)
			if err != nil {
				t.Fatal(err)
			}
			want := !full && (endpoint == "stun:gateway.example.invalid:443" || endpoint == "stun:192.0.2.45:443")
			for _, server := range discoveryServers("stun:gateway.example.invalid:443", true) {
				uri := server.URLs[0]
				if link.network.ShortSTUNRetry(uri) != (want && uri == endpoint) {
					t.Errorf("endpoint=%s full=%t unexpected policy for %s", endpoint, full, uri)
				}
			}
			if link.network.ShortSTUNRetry(endpoint) != want {
				t.Errorf("endpoint=%s full=%t unexpected primary policy", endpoint, full)
			}
			link.Close()
		}
	}
}

func TestRetryDiscovery(t *testing.T) {
	for _, endpoint := range []string{"stun:gateway.example.invalid:443", "stun:192.0.2.45:443"} {
		normal, full := discoveryServers(endpoint, false), discoveryServers(endpoint, true)
		if len(normal) != 3 || normal[2].URLs[0] != full[2].URLs[0] || len(full) != 4 || full[2].URLs[0] != "stun:[2408:4005:310:e400:79c8:f852:4988:f9c5]:443" || full[3].URLs[0] != "stun:stun.cloudflare.com:3478" {
			t.Fatal("server policy")
		}
	}
	if len(discoveryServers("", true)) != 0 || len(discoveryServers("stun:custom.example:443", true)) != 1 {
		t.Fatal("custom servers changed")
	}
	for addr, expected := range map[string]bool{"2001:db8::1": true, "192.0.2.1": true, "fe80::1": false, "10.0.1.1": false, "::": false, "": false} {
		if usableMapping(&w.ICECandidate{Typ: w.ICECandidateTypeSrflx, Address: addr}) != expected {
			t.Fatal(addr)
		}
	}
}
func TestRetryCompatibility(t *testing.T) {
	for _, mode := range []string{"initial", "retry", "legacyHost", "legacyViewer"} {
		t.Run(mode, func(t *testing.T) {
			a, err := NewViewerLink("", "", "auto", mode == "retry" || mode == "legacyHost")
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			if err = a.EnableVideoReceiver(); err != nil {
				t.Fatal(err)
			}
			o, err := a.Offer()
			if err != nil {
				t.Fatal(err)
			}
			if mode == "legacyViewer" {
				o = strings.ReplaceAll(o, routingAttribute, "")
			}
			if strings.Contains(o, retryAttribute) != (mode == "retry" || mode == "legacyHost") {
				t.Fatal("bad offer hint")
			}
			var b *Link
			if mode == "legacyHost" {
				b, err = NewLink("", "")
			} else {
				b, err = NewAnswerLink("", o)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			if b.thorough != (mode == "retry") {
				t.Fatal("wrong gather mode")
			}
			ans, err := b.Answer(o)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "legacyHost" {
				ans = strings.ReplaceAll(ans, routingAttribute, "")
			}
			if err = a.Accept(ans); err != nil || !a.Ready(5000) || !b.Ready(5000) {
				t.Fatalf("handshake %v", err)
			}
			if a.planner.enabled.Load() != (mode == "initial" || mode == "retry") {
				t.Fatal("unexpected negotiated path policy")
			}
			if err = a.Send([]byte("ping")); err != nil {
				t.Fatal(err)
			}
			if data, err := b.Read(1000); err != nil || string(data) != "ping" {
				t.Fatal("no data")
			}
		})
	}
}
