package main

import (
	"bytes"
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestSelfServiceEraseIsolation(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	sb, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer sb.db.Close()
	g.sandboxBiz = sb
	u := "erase-me"
	c := credential{Salt: random(16), Hash: random(32)}
	if e := publishCredential(g.dir, u, c, false); e != nil {
		t.Fatal(e)
	}
	token := g.issue(u, c, "phone", time.Hour)
	for _, b := range []*business{g.biz, sb} {
		if e := b.db.Update(func(tx *bolt.Tx) error {
			if _, e := person(tx, u); e != nil {
				return e
			}
			if _, e := person(tx, u+"-other"); e != nil {
				return e
			}
			if e := save(tx, "tokens", "apple/test", u); e != nil {
				return e
			}
			if e := bindDevice(tx, u, "one", "secret"); e != nil {
				return e
			}
			return g.storeAppleToken(tx, u, "test-private-refresh")
		}); e != nil {
			t.Fatal(e)
		}
	}
	post := func(bearer, confirm string, want int) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"confirm": confirm})
		r := httptest.NewRequest("POST", "/v1/account/delete", bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+bearer)
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
	}
	post("", u, 401)
	post(g.issue(u, c, "dev.one.token", time.Hour), u, 401)
	post(token, "other", 400)
	post(token, u, 204)
	post(token, u, 401)
	if _, e := g.user(u); !os.IsNotExist(e) {
		t.Fatal("credential still available", e)
	}
	for _, b := range []*business{g.biz, sb} {
		if e := b.db.View(func(tx *bolt.Tx) error {
			if bucket(tx, "accounts").Get([]byte(u)) != nil || bucket(tx, "accounts").Get([]byte(u+"-other")) == nil || bucket(tx, "tokens").Get([]byte("apple/test")) != nil || bucket(tx, "devices").Get([]byte(u+"/one")) != nil {
				t.Fatal("erasure scope")
			}
			if bucket(tx, "apple-refresh").Stats().KeyN != 0 || bucket(tx, "apple-revoke").Stats().KeyN != 1 {
				t.Fatal("bad revocation queue")
			}
			return bucket(tx, "apple-revoke").ForEach(func(_, v []byte) error {
				if bytes.Contains(v, []byte("test-private-refresh")) || bytes.Contains(v, []byte(u)) {
					t.Fatal("raw token or owner in queue")
				}
				return nil
			})
		}); e != nil {
			t.Fatal(e)
		}
	}
}
