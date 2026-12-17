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

func TestFriendsLifecycle(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	admin := g.adminHandler()
	const h = "host@example.org"
	const u = "guest@example.org"
	const v = "second@example.org"
	const pc = "aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa"
	tokens := map[string]string{}
	for _, name := range []string{h, u, v} {
		c := credential{Salt: random(16), Hash: random(32), VerifiedEmail: name}
		if e := publishCredential(g.dir, name, c, false); e != nil {
			t.Fatal(e)
		}
		tokens[name] = g.issue(name, c, "phone", time.Hour)
	}
	api := func(name string, body any, want int) friendPage {
		t.Helper()
		b, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		if name == "" {
			admin.ServeHTTP(w, httptest.NewRequest("POST", "/api/friends", bytes.NewReader(b)))
		} else {
			r := httptest.NewRequest("POST", "/v1/commerce/friends", bytes.NewReader(b))
			r.Header.Set("Authorization", "Bearer "+tokens[name])
			f.public.ServeHTTP(w, r)
		}
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		var out friendPage
		if name != "" && want == 200 {
			if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
				t.Fatal(e)
			}
		}
		return out
	}
	call := func(user, code, phone string) friendPage {
		return api(user, friendRequest{Code: code, Phone: fingerprint(phone)}, 200)
	}
	update := func(fn func(*bolt.Tx) error) {
		t.Helper()
		if e := g.biz.db.Update(fn); e != nil {
			t.Fatal(e)
		}
	}
	p := call(h, "", h).Rules
	if p.Enabled || p.Hours != 72 {
		t.Fatal(p)
	}
	p.Enabled = true
	p.Minutes = 1

	api("", map[string]any{"Rules": p}, 204)
	api("", map[string]any{"Rules": p}, 409)
	host := call(h, "", h)
	if len(host.Code) != 8 || host.Deadline-host.Now < 259190 {
		t.Fatal(host)
	}
	if call(h, host.Code, h).State != "" || call(u, host.Code, h).State != "" {
		t.Fatal("self referral")
	}
	a := call(u, strings.ToLower(host.Code), u)
	if a.State != "待验证" || a.Deadline != 0 {
		t.Fatal(a)
	}
	if call(v, host.Code, u).State != "" || call(h, a.Code, h).State != "" {
		t.Fatal("reuse or cycle")
	}
	if call(u, host.Code, u).Message != "此账号已填写过邀请码" {
		t.Fatal("duplicate")
	}
	bind := func(user string) {
		update(func(tx *bolt.Tx) error { return save(tx, "devices", user+"/"+pc, deviceBinding{Fingerprint: "bound"}) })
		for _, op := range []string{"reserve", "commit"} {
			if e := g.biz.measure(user, pc, pc, op); e != nil {
				t.Fatal(e)
			}
		}
	}
	bind(u)
	now := time.Now().Unix()
	tick := func(user string, offset int64) {
		update(func(tx *bolt.Tx) error { return inviteUsage(tx, user, pc, now+offset, false) })
	}
	tick(u, 100)
	tick(u, 120)
	if call(h, "", h).Total != 0 {
		t.Fatal("offline gap credited")
	}
	tick(u, 140)
	tick(u, 160)
	tick(u, 180)
	if x := call(h, "", h); x.Total != 3 || x.Count != 1 || len(x.History) != 1 {
		t.Fatal(x)
	}
	if x, e := g.biz.view(u); e != nil || x.Until != now+160+3*daySeconds {
		t.Fatal(x, e)
	}
	price := int64(9800)
	purchase := sale{Owner: u, Price: &price, SKU: memberSKU, Purchased: (now + 200) * 1000}
	pay := func() { update(func(tx *bolt.Tx) error { return friendPurchase(tx, "tx1", purchase, now+200) }) }
	pay()
	pay()
	if x := call(h, "", h); x.Total != 10 {
		t.Fatal(x)
	}
	purchase.Revoked = true
	pay()
	pay()
	if x := call(h, "", h); x.Total != 3 {
		t.Fatal(x)
	}
	call(v, host.Code, v)
	bind(v)
	if x := call(v, "", v); x.State != "待复核" {
		t.Fatal(x)
	}
	var review friendInvite
	update(func(tx *bolt.Tx) error { return load(tx, friends, "in/"+v, &review) })
	rec := httptest.NewRecorder()
	admin.ServeHTTP(rec, httptest.NewRequest("GET", "/api/friends", nil))
	var report struct{ List []friendInvite }
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &report) != nil || len(report.List) != 2 {
		t.Fatal("expected one dashboard record per guest")
	}
	for _, row := range report.List {
		if row.Phone != "" || row.Computer != "" || row.Payment != "" {
			t.Fatal("private identifiers in invitation report")
		}
		if row.From != h || !row.Confirmed ||
			(row.To == u && (row.State != "已生效" || row.Earned != 3 || row.Extra != 0 || row.Granted == 0)) ||
			(row.To == v && (row.State != "待复核" || row.Reason == "")) {
			t.Fatal("incorrect reward or review state")
		}
	}
	decision := map[string]any{"User": v, "At": review.At, "Decision": "approve"}
	api("", decision, 204)
	api("", decision, 409)
	tick(v, 180)
	tick(v, 210)
	tick(v, 240)
	if x := call(h, "", h); x.Total != 6 || x.Count != 2 {
		t.Fatal(x)
	}
	update(func(tx *bolt.Tx) error { return removeFriends(tx, u) })
	if x := call(h, "", h); len(x.History) != 1 {
		t.Fatal(x)
	}
	if x := call(u, host.Code, u); x.State != "" {
		t.Fatal("reclaimed")
	}
}
func TestFriendCarryAndRegular(t *testing.T) {
	c := customer{SubscriptionUntil: 1000000}
	c.reward(3, 1000)
	c.SubscriptionUntil = 2000000
	c.shiftBonus(1000000, 2000)
	if c.expiry() != 2000000+3*daySeconds {
		t.Fatal(c)
	}
	a := permanentCampaign{Enabled: true, Start: 10, End: 100, AutoRegular: true}
	if !a.live(100) || a.afterLaunch(99) || !a.afterLaunch(100) {
		t.Fatal(a)
	}
	a.Enabled = false
	if a.live(101) {
		t.Fatal("manual off")
	}
}

func TestFriendTestersAndRegistration(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	h, u, outsider := "lead@example.org", "new@example.org", "hidden@example.org"
	p := friendRules{Enabled: true, Testers: []string{h, u}, Hours: 72, Minutes: 1}
	if e := g.biz.db.Update(func(tx *bolt.Tx) error { return save(tx, friends, "rules", p) }); e != nil {
		t.Fatal(e)
	}
	get := func(name, code string, age time.Duration) friendPage {
		t.Helper()
		c := credential{Salt: random(16), Hash: random(32), VerifiedEmail: name, RegisteredAt: time.Now().Add(-age).Unix()}
		if e := publishCredential(g.dir, name, c, true); e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(friendRequest{Phone: fingerprint(name), Code: code})
		r := httptest.NewRequest("POST", "/v1/commerce/friends", bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+g.issue(name, c, "phone", time.Hour))
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, r)
		var d friendPage
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &d) != nil || len(d.Rules.Testers) > 0 {
			t.Fatal(w.Code, w.Body.String())
		}
		return d
	}
	code := get(h, "", 0).Code
	if len(code) != 8 {
		t.Fatal("missing code")
	}
	if d := get(outsider, code, 0); d.Rules.Enabled || d.Code != "" {
		t.Fatal(d)
	}
	if d := get(u, code, 72*time.Hour); d.State != "" || d.Message != "填写期限已结束" {
		t.Fatal(d)
	}
	if d := get(u, code, 71*time.Hour); d.State != "待验证" {
		t.Fatal(d)
	}
	if e := g.biz.db.Update(func(tx *bolt.Tx) error {
		if e := removeFriends(tx, h); e != nil {
			return e
		}
		if e := removeFriends(tx, u); e != nil {
			return e
		}
		q, e := inviteRules(tx)
		if q.Enabled {
			t.Fatal("test access became public")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
