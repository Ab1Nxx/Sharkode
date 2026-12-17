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

func TestSystemNoticeDispatch(t *testing.T) {
	f := mailSetup(t)
	install := strings.Repeat("a", 32)
	sub := noticeSub{"test-user", strings.Repeat("a", 64), "development"}
	mailRequest(t, f.public, "POST", "/v1/system-notices/subscription", map[string]string{"op": "enable"}, 401)
	for _, role := range []string{"editor", "reviewer", "support"} {
		if permits(operator{Role: role}, httptest.NewRequest("POST", "/api/system-push", nil)) {
			t.Fatal("role can send")
		}
	}
	if e := f.g.biz.db.Update(func(tx *bolt.Tx) error { return save(tx, "notice-subs", install, sub) }); e != nil {
		t.Fatal(e)
	}
	n := phoneAnnouncement{Title: "维护", Body: "明天凌晨", Category: "maintenance", Active: true}
	mailRequest(t, f.admin, "POST", "/api/phone-announcement", n, 200)
	mailRequest(t, f.admin, "POST", "/api/system-push", map[string]int{"Revision": 1}, 200)
	mailRequest(t, f.admin, "POST", "/api/system-push", map[string]int{"Revision": 1}, 409)
	if e := f.g.biz.db.Update(func(tx *bolt.Tx) error { return bucket(tx, "notice-subs").Delete([]byte(install)) }); e != nil {
		t.Fatal(e)
	}
	if e := f.g.dispatchNotice(); e != nil {
		t.Fatal(e)
	}
	var j noticeJob
	f.g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "notice-jobs", "1", &j) })
	if j.Skipped != 1 || j.Claimed != 0 {
		t.Fatal(j)
	}
	n.Revision = 1
	n.Title = "版本更新"
	mailRequest(t, f.admin, "POST", "/api/phone-announcement", n, 200)
	cred := credential{Salt: random(16), Hash: random(32)}
	if e := publishCredential(f.g.dir, sub.Owner, cred, false); e != nil {
		t.Fatal(e)
	}
	token := f.g.issue(sub.Owner, cred, "session", time.Hour)
	post := func(op string) {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"op": op, "install": install, "token": sub.Token, "environment": "development"})
		r := httptest.NewRequest("POST", "/v1/system-notices/subscription", bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	post("enable")
	calls := 0
	f.g.deliverNotice = func(notice phoneAnnouncement, target noticeSub, k string) int {
		calls++
		if notice.Title != n.Title || target != sub {
			t.Fatal("wrong destination")
		}
		return 200
	}
	mailRequest(t, f.admin, "POST", "/api/system-push", map[string]int{"Revision": 2}, 200)
	for i := 0; i < 2; i++ {
		if e := f.g.dispatchNotice(); e != nil {
			t.Fatal(e)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	if !strings.Contains(mailRequest(t, f.admin, "GET", "/api/system-push", nil, 200), `"Accepted":1`) {
		t.Fatal("missing receipt")
	}
	post("disable")
}
