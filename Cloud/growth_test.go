package main

import (
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestGrowthAndDailyRoutes(t *testing.T) {
	dir := t.TempDir()
	b, err := openBusiness(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	g := gateway{dir: dir, biz: b, signing: random(32)}
	now := time.Date(2026, 12, 16, 3, 0, 0, 0, time.UTC)
	for user, age := range map[string]int{"first": 2, "second": 9, "third": 0} {
		raw, _ := json.Marshal(map[string]int64{"RegisteredAt": now.AddDate(0, 0, -age).Unix()})
		if err := os.WriteFile(dir+"/user-"+user, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	d := "2026-12-15"
	g.relayDay(d, "first")
	add := func(u, id string, success bool) {
		g.routes.Lock()
		defer g.routes.Unlock()
		g.markProbe(d, u, id, success)
		g.countLocked(d+"/fixture", 1)
	}
	add("first", "a", false)
	g.flushRoute()
	add("first", "b", false)
	add("first", "b", true)
	add("second", "c", false)
	add("second", "d", false)
	add("second", "d", true)
	add("second", "c", true)
	add("third", "e", false)
	g.flushRoute()
	price := int64(48000)
	err = b.db.Update(func(tx *bolt.Tx) error {
		for name, s := range map[string]sale{
			"valid":     {Owner: "second", SKU: quarterlySKU, Purchased: now.AddDate(0, 0, -8).UnixMilli(), Price: &price, Currency: "CNY", Until: now.AddDate(0, 3, 0).Unix()},
			"gift":      {Owner: "first", Purchased: now.UnixMilli(), Price: &price, Currency: "CNY", Offer: 3},
			"revoked":   {Owner: "second", Purchased: now.UnixMilli(), Price: &price, Currency: "CNY", Revoked: true},
			"permanent": {Owner: "first", SKU: lifetimeSKU, Purchased: now.UnixMilli(), Price: &price, Currency: "CNY"},
		} {
			if e := save(tx, "transactions", name, s); e != nil {
				return e
			}
		}
		if e := indexActive(tx, "first/day/"+d); e != nil {
			return e
		}
		return save(tx, "settings", "remote.since", "2026-12-11")
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = g.snapshotOverview(now); err != nil {
		t.Fatal(err)
	}
	if err = g.snapshotOverview(now); err != nil {
		t.Fatal(err)
	}
	r, err := g.growth(10, bizDate(now), now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Payers != 2 || r.MRR["CNY"] != 16000 || r.Days[0].Pay7 != (ratio{1, 1}) || r.Days[7].D1 != (ratio{1, 1}) || r.Days[8].Remote.D1 != (ratio{1, 1}) || r.Days[9].Lifetime != 1 || r.Days[9].D1.Eligible != 0 || r.Days[9].Gross["CNY"] != price {
		t.Fatalf("%+v", r)
	}
	result, e := g.overview(1, bizDate(now).AddDate(0, 0, -1))
	if e != nil {
		t.Fatal(e)
	}
	stats := result.(map[string]any)["routes"].(map[string]int)
	if stats["viewers"] != 3 || stats["everDirect"] != 2 || stats["firstDirect"] != 1 || stats["remoteActive"] != 2 {
		t.Fatal(stats)
	}
	for _, role := range []string{"support", "owner"} {
		req := withOperator(httptest.NewRequest("GET", "/api/overview?growth=1", nil), operator{Role: role})
		w := httptest.NewRecorder()
		g.adminHandler().ServeHTTP(w, req)
		if role == "support" && w.Code != 403 || role == "owner" && (w.Code != 200 || !strings.Contains(w.Body.String(), "MRR") || strings.Contains(w.Body.String(), "second")) {
			t.Fatal(role, w.Code, w.Body.String())
		}
	}
}
