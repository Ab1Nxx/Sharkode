package main

import (
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"os"
	"testing"
	"time"
)

// Opt-in verification on an offline, read-only production copy. No identifiers in output.
func TestGrowthExport(t *testing.T) {
	path := os.Getenv("GROWTH_SNAPSHOT")
	if path == "" {
		t.Skip()
	}
	db, e := bolt.Open(path, 0600, &bolt.Options{ReadOnly: true, Timeout: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	g := gateway{biz: &business{db: db}, dir: os.Getenv("GROWTH_USERS")}
	now := time.Now()
	end := bizDate(now).AddDate(0, 0, -1)
	r, e := g.growth(30, end, now)
	if e != nil {
		t.Fatal(e)
	}
	var rules friendRules
	var archive growthReport
	routes := []map[string]any{}
	e = db.View(func(tx *bolt.Tx) error {
		var err error
		rules, err = inviteRules(tx)
		if err != nil {
			return err
		}
		if err = load(tx, "settings", "growth.v1/"+end.Format(time.DateOnly), &archive); err != nil {
			return err
		}
		for err := range tx.Check() {
			if err != nil {
				return err
			}
		}
		for i := 29; i >= 0; i-- {
			d := end.AddDate(0, 0, -i).Format(time.DateOnly)
			m := map[string]any{"date": d}
			for _, key := range append([]string{"attempt", "direct", "ws", "rpc", "tier-free", "tier-pro", "pickupTimeout", "replyTimeout"}, probeFields...) {
				n, err := counter(tx, "/transport/"+d+"/"+key)
				if err != nil {
					return err
				}
				m[key] = n
			}
			routes = append(routes, m)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = json.NewEncoder(os.Stdout).Encode(map[string]any{"growth": r, "routes": routes, "archiveSchema": archive.Schema, "invitation": map[string]any{"enabled": rules.Enabled, "testers": len(rules.Testers), "hours": rules.Hours, "guest": rules.Guest, "host": rules.Host, "bonus": rules.Bonus, "minutes": rules.Minutes}}); e != nil {
		t.Fatal(e)
	}
}
