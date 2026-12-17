package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDirectOnly(t *testing.T) {
	g := &gateway{lanes: make(map[string]*lane), dir: t.TempDir(), signing: random(32), requests: make(chan struct{}, 12)}
	c := credential{Salt: random(16), Hash: random(32)}
	b, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(g.dir, "user-reader"), b, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHARKODE_DIRECT_USER", "reader")
	t.Setenv("SHARKODE_DIRECT_UNTIL", time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	if directOnly("other") || !directOnly("reader") {
		t.Fatal("scope")
	}
	id := "00000000-0000-4000-8000-000000000001"
	check := func(method, path, video, client string, want int) {
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+g.issue("reader", c, "mobile", time.Hour))
		r.Header.Set("X-Sharkode-Video", video)
		r.Header.Set("X-Sharkode-Client", client)
		w := httptest.NewRecorder()
		g.handler().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", path, video, w.Code, want)
		}
	}
	path := "/v1/devices/" + id + "/call"
	check("GET", "/v1/preview/"+id+"/"+id+"/viewer", "", "", 403)
	check("POST", path, "relay", "iOS/1.0/252", 403)
	check("POST", path, "", "", 412)
	check("POST", path, "direct", "iOS/1.0/252", 400)
	check("POST", path, "", "Android/1.0/12", 400)
	t.Setenv("SHARKODE_DIRECT_UNTIL", time.Now().Add(-time.Second).UTC().Format(time.RFC3339))
	check("POST", path, "relay", "", 400)
}
