package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBindingStateBeforeDisplayingCode(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		code             int
	}{
		{"existing", `{"state":"active"}`, "active", 200},
		{"removed", `{"state":"revoked"}`, "revoked", 200},
		{"unexpected", `{"state":"unknown"}`, "", 200},
		{"unavailable", "", "", 503},
		{"credential expired", "", "", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var v struct{ Device string }
				if r.Method != "POST" || r.URL.Path != "/v1/commerce/binding-state" || r.Header.Get("Authorization") != "Bearer test-token" || json.NewDecoder(r.Body).Decode(&v) != nil || v.Device != "test-device" {
					t.Error("unexpected binding state request")
				}
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer s.Close()
			result, err := (profile{Server: s.URL, Token: "test-token", Device: "test-device"}).bindingState(context.Background())
			if result != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("unexpected binding result %q, error %v", result, err)
			}
		})
	}
}

func TestPullExitsOnExpiredCredential(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	expired := 0
	(profile{Server: s.URL, Device: "test-device", Token: "expired"}).work(ctx, nil, nil, func(bool) { t.Fatal("unexpected reconnect") }, func() { expired++ })
	if expired != 1 {
		t.Fatal(expired)
	}
}
