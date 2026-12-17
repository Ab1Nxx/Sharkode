package main

import (
	"bytes"
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMemberRebindAfterRemoval(t *testing.T) {
	f := mailSetup(t)
	u := "apple-" + strings.Repeat("a", 30)
	c := credential{Salt: random(16), Hash: random(32)}
	if err := publishCredential(f.g.dir, u, c, false); err != nil {
		t.Fatal(err)
	}
	token := f.g.issue(u, c, "session", time.Hour)
	if err := f.g.biz.db.Update(func(tx *bolt.Tx) error {
		if err := save(tx, "settings", "policy", policy{Enforced: true, Free: limits{0, 0, 0}, Member: limits{0, 0, 1}}); err != nil {
			return err
		}
		return save(tx, "accounts", u, customer{GrantUntil: time.Now().Add(time.Hour).Unix()})
	}); err != nil {
		t.Fatal(err)
	}
	post := func(route string, body map[string]string, want int) map[string]string {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/v1/"+route, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s = %d, expected %d", route, w.Code, want)
		}
		if want == 402 && strings.TrimSpace(w.Body.String()) != "device_limit" {
			t.Fatal("missing device limit reason")
		}
		var d map[string]string
		if want == 200 {
			if e := json.Unmarshal(w.Body.Bytes(), &d); e != nil {
				t.Fatal(e)
			}
		}
		return d
	}
	invite := func(id string) map[string]string {
		g := post("enroll/start", map[string]string{"device": id}, 200)
		return map[string]string{"device": id, "secret": g["claim"]}
	}
	old := invite("00000000-0000-4000-8000-000000000010")
	post("enroll/claim", old, 204)
	next := invite("00000000-0000-4000-8000-000000000011")
	post("enroll/claim", next, 204)
	post("commerce/unlink", old, 204)
	post("enroll/claim", old, 410)
	post("enroll/claim", invite("00000000-0000-4000-8000-000000000012"), 204)
	if v, e := f.g.biz.view(u); e != nil || v.Credits != 0 || v.Confirmed != 0 {
		t.Fatal("pairing consumed sends")
	}
}
