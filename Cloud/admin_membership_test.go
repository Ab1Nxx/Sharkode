package main

import (
	"encoding/json"
	"fmt"
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDirectorySourceAndRegistrationFilters(t *testing.T) {
	dir := t.TempDir()
	b, err := openBusiness(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	g := gateway{dir: dir, biz: b}
	if err = publishCredential(dir, "tester", credential{}, false); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(48 * time.Hour).Unix()
	err = b.db.Update(func(tx *bolt.Tx) error {
		if e := save(tx, "accounts", "tester", customer{GrantUntil: until, SubscriptionUntil: until}); e != nil {
			return e
		}
		if e := save(tx, "transactions", "100", sale{Owner: "tester", SKU: memberSKU, Until: until, Offer: 3}); e != nil {
			return e
		}
		return save(tx, "transactions", "101", sale{Owner: "tester", SKU: memberSKU, Until: until, Revoked: true})
	})
	if err != nil {
		t.Fatal(err)
	}
	h := g.adminHandler()
	for _, tc := range []struct {
		url  string
		want int
	}{{"source=gift&pageSize=10&from=2020-01-01", 1}, {"source=admin", 1}, {"source=store", 0}, {"source=none", 0}, {"to=2020-01-01", 0}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/accounts?"+tc.url, nil))
		var result accountPage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Total != tc.want {
			t.Fatalf("%s %s", tc.url, w.Body.String())
		}
		if tc.want > 0 && (result.Rows[0].RegisteredAt == 0 || len(result.Rows[0].Sources) != 2) {
			t.Fatal("missing registration or sources")
		}
	}
}

func TestAccountSortingAcrossPages(t *testing.T) {
	dir := t.TempDir()
	b, err := openBusiness(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	g := gateway{dir: dir, biz: b}
	for i := 0; i < 12; i++ {
		name := fmt.Sprintf("tester%02d", i)
		if err := publishCredential(dir, name, credential{RegisteredAt: int64(100 + i)}, true); err != nil {
			t.Fatal(err)
		}
		if err := b.db.Update(func(tx *bolt.Tx) error { return save(tx, "accounts", name, customer{GrantUntil: int64(120 - i)}) }); err != nil {
			t.Fatal(err)
		}
	}
	for order, want := range map[string]string{"registered_desc": "tester01", "registered_asc": "tester10", "until_desc": "tester10", "until_asc": "tester01"} {
		w := httptest.NewRecorder()
		g.adminHandler().ServeHTTP(w, httptest.NewRequest("GET", "/api/accounts?pageSize=10&page=2&sort="+order, nil))
		var result accountPage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Rows) != 2 || result.Rows[0].User != want {
			t.Fatalf("%s: %s", order, w.Body.String())
		}
	}
}
