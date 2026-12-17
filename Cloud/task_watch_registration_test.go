package main

import (
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRefreshExistingWatchRegistration(t *testing.T) {
	f := mailSetup(t)
	u := "apple-" + strings.Repeat("a", 30)
	c := credential{Salt: random(16), Hash: random(32)}
	if err := publishCredential(f.g.dir, u, c, false); err != nil {
		t.Fatal(err)
	}
	device := "00000000-0000-4000-8000-000000000010"
	task := strings.Repeat("b", 32)
	key := u + "/" + device + "/" + task
	initial := watchRecord{Environment: "development", Token: strings.Repeat("c", 64), Window: "window", Completed: true, MuteApproval: true, Last: "previous", Expires: time.Now().Add(time.Hour).Unix()}
	for _, active := range []bool{true, false} {
		if !active {
			initial.Expires = time.Now().Add(-time.Hour).Unix()
		}
		if err := f.g.biz.db.Update(func(tx *bolt.Tx) error { return save(tx, "task-watch", key, initial) }); err != nil {
			t.Fatal(err)
		}
		token := strings.Repeat("d", 64)
		req := httptest.NewRequest("POST", "/v1/watch/"+device+"/"+task+"/status", strings.NewReader(`{"environment":"production","token":"`+token+`"}`))
		req.Header.Set("Authorization", "Bearer "+f.g.issue(u, c, "session", time.Hour))
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("HTTP %d", w.Code)
		}
		expected := initial
		if active {
			expected.Environment = "production"
			expected.Token = token
		}
		var actual watchRecord
		if err := f.g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "task-watch", key, &actual) }); err != nil || actual != expected {
			t.Fatal("unexpected watch record", err)
		}
	}
}
