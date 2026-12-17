package main

import (
	"encoding/json"
	"fmt"
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCustomLifetimeNumber(t *testing.T) {
	g := mailSetup(t).g
	admin := g.adminHandler()
	for _, u := range []string{"alpha", "bravo", "charlie", "delta"} {
		if e := publishCredential(g.dir, u, credential{Salt: random(16), Hash: random(32)}, false); e != nil {
			t.Fatal(e)
		}
	}
	post := func(u, action string, old, n int, status int) {
		t.Helper()
		fields := ""
		if n >= 0 {
			fields = fmt.Sprintf(`,"LifetimeNumber":%d,"Previous":{"LifetimeNumber":%d}`, n, old)
		}
		if u == "alpha" && action == "giftPermanent" && n == 2 {
			fields += `,"RequestID":"aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa"`
		}
		w := httptest.NewRecorder()
		admin.ServeHTTP(w, httptest.NewRequest("POST", "/api/customer", strings.NewReader(fmt.Sprintf(`{"User":%q,"Action":%q%s}`, u, action, fields))))
		if w.Code != status {
			t.Fatal(u, action, n, w.Code, w.Body.String())
		}
	}
	check := func(u string, n uint64) {
		t.Helper()
		v, e := g.biz.view(u)
		if e != nil || !v.Lifetime || v.LifetimeNumber != n {
			t.Fatal(u, v.LifetimeNumber, e)
		}
		w := httptest.NewRecorder()
		admin.ServeHTTP(w, httptest.NewRequest("GET", "/api/accounts/"+u, nil))
		var detail struct{ LifetimeNumber uint64 }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || detail.LifetimeNumber != n {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	const gift, edit = "giftPermanent", "setLifetimeNumber"
	post("alpha", edit, 0, 1, 409)
	post("alpha", gift, 0, 0, 400)
	post("alpha", gift, 0, 1000000, 400)
	post("alpha", gift, 0, 2, 204)
	post("alpha", edit, 2, 888888, 204)
	post("alpha", gift, 0, 2, 204)
	post("alpha", edit, 2, 9, 409)
	check("alpha", 888888)
	post("bravo", gift, 0, 2, 409)
	post("bravo", gift, 0, -1, 204)
	check("bravo", 1)
	post("alpha", edit, 888888, 1, 409)
	post("alpha", edit, 888888, 2, 204)
	post("charlie", gift, 0, -1, 204)
	check("charlie", 3)
	post("alpha", "removePermanentGift", 0, -1, 204)
	post("bravo", edit, 1, 2, 409)
	post("alpha", gift, 0, -1, 204)
	check("alpha", 2)
	if e := g.biz.db.Update(func(tx *bolt.Tx) error {
		c, e := person(tx, "delta")
		if e != nil {
			return e
		}
		c.Lifetime = true
		if e = c.number(tx); e != nil {
			return e
		}
		return save(tx, "accounts", "delta", c)
	}); e != nil {
		t.Fatal(e)
	}
	post("delta", edit, 4, 999999, 204)
	post("bravo", edit, 1, 4, 409)
	post("delta", edit, 999999, 4, 204)
	post("delta", "removePermanentGift", 0, -1, 409)
	check("delta", 4)
}
