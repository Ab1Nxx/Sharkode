package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

func TestLedgerDateWindow(t *testing.T) {
	dir := t.TempDir()
	b, err := openBusiness(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	g := gateway{dir: dir, biz: b}
	for _, name := range []string{"alice", "bob", "carol"} {
		if err = os.WriteFile(filepath.Join(dir, "user-"+name), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = b.db.Update(func(tx *bolt.Tx) error {
		if err := save(tx, "accounts", "alice", customer{Confirmed: 5}); err != nil {
			return err
		}
		for key, revoked := range map[string]bool{"alice/device1": false, "alice/device2": false, "bob/device3": true} {
			if err := save(tx, "devices", key, deviceBinding{Fingerprint: "fixture", Revoked: revoked}); err != nil {
				return err
			}
		}
		for _, day := range []string{"alice/day/2025-03-03", "alice/day/2025-03-04", "bob/day/2025-03-02"} {
			if e := indexActive(tx, day); e != nil {
				return e
			}
		}
		for key, n := range map[string]int{"2025-03-02/attempt": 4, "2025-03-03/attempt": 10, "2025-03-03/direct": 8, "2025-03-04/ws": 1300, "2025-03-05/ws": 2100} {
			if e := bump(tx, "/transport/"+key, n); e != nil {
				return e
			}
		}
		return save(tx, "support", "ticket", supportTicket{At: time.Now().Add(-5 * time.Hour).Unix()})
	}); err != nil {
		t.Fatal(err)
	}
	h := g.adminHandler()
	read := func(query string, status int) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/overview?"+query, nil))
		if w.Code != status {
			t.Fatalf("%s: %d", query, w.Code)
		}
		return w.Body.Bytes()
	}
	for _, q := range []string{"start=bad&end=2025-03-03", "start=2025-03-05&end=2025-03-03", "start=2025-01-01&end=2025-12-01", "start=2099-01-01&end=2099-01-02", "days=17"} {
		read(q, 400)
	}
	var out struct {
		Accounts, BoundDevices, BoundAccounts, SendingAccounts int
		Active, PriorActive, Pending, Overdue                  int
		Routes, PriorRoutes                                    map[string]int
		Days                                                   []struct {
			Date                string
			Ws, Attempt, Direct int
		}
	}
	if e := json.Unmarshal(read("start=2025-03-03&end=2025-03-04", 200), &out); e != nil {
		t.Fatal(e)
	}
	if out.Accounts != 3 || out.BoundDevices != 2 || out.BoundAccounts != 1 || out.SendingAccounts != 1 || out.Active != 1 || out.PriorActive != 1 || out.Overdue != 1 || out.Pending != 1 || out.Routes["ws"] != 1300 || out.PriorRoutes["attempt"] != 4 || len(out.Days) != 2 || out.Days[0].Direct != 8 || out.Days[1].Date != "2025-03-04" {
		t.Fatalf("%+v", out)
	}
}
