package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVPNDiagnostics(t *testing.T) {
	if rules := vpnRules("example.test", nil); rules != "DOMAIN,example.test,DIRECT" {
		t.Fatal(rules)
	}
	for _, status := range []int{200, 204, 503} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/health" {
				t.Errorf("unexpected path %s", r.URL.Path)
			}
			w.WriteHeader(status)
		}))
		ok := vpnHealth(context.Background(), server.URL)
		server.Close()
		if ok != (status == 204) {
			t.Fatalf("status %d: %t", status, ok)
		}
	}
	h := new(host)
	h.recordVideoPath("点对点直连")
	if h.recentVideoPath() != "点对点直连" {
		t.Fatal("missing direct observation")
	}
	h.recordVideoPath("服务器中继")
	if h.recentVideoPath() != "服务器中继" {
		t.Fatal("stale direct observation")
	}
	h.videoSeen = time.Now().Add(-time.Minute)
	if h.recentVideoPath() != "尚未观察到画面传输" {
		t.Fatal("stale observation")
	}
}
