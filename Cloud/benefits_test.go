package main

import (
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPermanentAndReminderPolicy(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	b := g.biz
	admin := g.adminHandler()
	u := "customer"
	c := credential{Salt: random(16), Hash: random(32)}
	if e := publishCredential(g.dir, u, c, false); e != nil {
		t.Fatal(e)
	}
	token := g.issue(u, c, "phone", time.Hour)
	post := func(path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		w := httptest.NewRecorder()
		if strings.HasPrefix(path, "/api/") {
			admin.ServeHTTP(w, r)
		} else {
			r.Header.Set("Authorization", "Bearer "+token)
			f.public.ServeHTTP(w, r)
		}
		if w.Code != want {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	view := func() accountView {
		t.Helper()
		v, e := b.view(u)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	now := time.Now().Unix()
	post("/api/apple-lifetime", `{"Hidden":false}`, 400)
	post("/api/apple-lifetime", `{"Revision":0}`, 400)
	if view().LifetimeProduct != "" {
		t.Fatal("invalid listing")
	}
	post("/api/apple-lifetime", `{"Hidden":false,"Revision":0}`, 204)
	post("/api/apple-lifetime", `{"Hidden":true,"Revision":0}`, 409)
	v := view()
	if v.LifetimeProduct != launchSKU || v.LifetimeEnd != 0 {
		t.Fatal(v)
	}
	post("/api/permanent-contact", `{"Revision":1,"ContactTitle":"微信号"}`, 400)
	post("/api/permanent-contact", `{"Revision":1,"ContactTitle":"微信号","ContactValue":"`+strings.Repeat("x", 257)+`"}`, 400)
	post("/api/permanent-contact", `{"Revision":1,"ContactTitle":"客服邮箱","ContactValue":" help@example.org ","Text":"contact","Enabled":false}`, 204)
	if view().LifetimeProduct != launchSKU {
		t.Fatal("contact changed listing")
	}
	post("/api/apple-lifetime", `{"Hidden":true,"Revision":2}`, 204)
	post("/api/permanent-contact", `{"Revision":2}`, 409)
	if view().LifetimeProduct != "" || b.lifetimeCheckout(u, launchSKU, v.AppAccountToken, false) == nil {
		t.Fatal("closed campaign sold")
	}
	post("/v1/commerce/permanent-contact", "{}", 403)
	post("/v1/commerce/member-group", "{}", 403)
	if view().GroupAvailable || !view().SupportAvailable {
		t.Fatal("unconfigured group")
	}
	post("/api/member-group", `{"ContactTitle":"群号"}`, 400)
	post("/api/member-group", `{"Image":"bm90YW5pbWFnZQ=="}`, 400)
	post("/api/member-group", `{"ContactTitle":"群号","ContactValue":"12345","Text":"备注","Enabled":true}`, 204)
	w := httptest.NewRecorder()
	admin.ServeHTTP(w, httptest.NewRequest("GET", "/api/configuration", nil))
	var cfg struct {
		MemberGroup, PermanentContact permanentCampaign
		AppleSale, AndroidSale        androidSale
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &cfg) != nil || cfg.MemberGroup.ContactValue != "12345" || !cfg.AppleSale.Hidden || cfg.AndroidSale.Hidden || cfg.PermanentContact.ContactValue != "help@example.org" {
		t.Fatal("admin configuration mixed contact tiers")
	}
	raw := post("/v1/commerce/status", "{}", 200)
	if strings.Contains(raw, "help@example.org") || strings.Contains(raw, "群号") || !strings.Contains(raw, `"GroupAvailable":true`) {
		t.Fatal("public membership status should expose availability only")
	}
	post("/api/member-group", "{}", 409)
	if !view().GroupAvailable || view().LifetimeProduct != "" {
		t.Fatal("group affected campaign")
	}
	post("/v1/commerce/member-group", "{}", 403)
	post("/api/policy", `{"Free":{"Daily":5,"Period":-1,"Devices":1},"Member":{"Daily":-1,"Period":-1,"Devices":-1},"PrivacyProOnly":true,"CustomTasks":true,"Tasks":{"Input":2,"Approval":0,"Completed":1,"Failure":-1}}`, 204)
	post("/v1/commerce/privacy-access", "{}", 402)
	sub := watchRecord{Expires: now + 120, Completed: true}
	allow := func(id, k string) bool {
		v, e := b.allowWatch(u, u+"/dev/task", id, k, sub)
		if e != nil {
			t.Error(e)
		}
		return v
	}
	if allow("1", "approval") || !allow("2", "input_required") || !allow("2", "input_required") || view().TaskRemaining["input"] != 1 {
		t.Fatal("duplicate/denied")
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if allow(string(rune('a'+i)), "input_required") {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 || !allow("3", "running") || !allow("4", "turn_finished") || allow("5", "finished") || !allow("6", "failed") {
		t.Fatal("quota", accepted.Load())
	}
	gift := `{"User":"customer","Action":"giftPermanent","RequestID":"aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa"}`
	post("/api/customer", gift, 204)
	post("/api/customer", gift, 204)
	if v = view(); !v.Lifetime || v.Until != lifetimeUntil || v.LifetimeNumber == 0 || !allow("7", "approval") {
		t.Fatal(v)
	}
	post("/v1/commerce/privacy-access", "{}", 204)
	post("/v1/commerce/member-group", "{}", 403)
	var info struct{ Text, ContactTitle, ContactValue, Note string }
	if json.Unmarshal([]byte(post("/v1/commerce/permanent-contact", "{}", 200)), &info) != nil || info.Text != "客服邮箱：help@example.org\ncontact" || info.ContactTitle != "客服邮箱" || info.ContactValue != "help@example.org" || info.Note != "contact" {
		t.Fatal("missing contact")
	}
	if err := b.db.Update(func(tx *bolt.Tx) error {
		c, e := person(tx, u)
		if e != nil {
			return e
		}
		c.SubscriptionUntil = now + 600
		return save(tx, "accounts", u, c)
	}); err != nil {
		t.Fatal(err)
	}
	post("/api/customer", `{"User":"customer","Action":"removePermanentGift"}`, 204)
	if v = view(); v.Lifetime || v.Until != now+600 {
		t.Fatal(v)
	}
	post("/v1/commerce/permanent-contact", "{}", 403)
	if json.Unmarshal([]byte(post("/v1/commerce/member-group", "{}", 200)), &info) != nil || info.ContactValue != "12345" || info.ContactTitle != "群号" || info.Note != "备注" {
		t.Fatal("wrong group")
	}
	for _, paused := range []bool{true, false} {
		if err := b.db.Update(func(tx *bolt.Tx) error {
			c, e := person(tx, u)
			if e != nil {
				return e
			}
			c.BenefitsPaused = paused
			if !paused {
				c.SubscriptionUntil = now - 1
			}
			return save(tx, "accounts", u, c)
		}); err != nil {
			t.Fatal(err)
		}
		post("/v1/commerce/member-group", "{}", 403)
	}
	post("/api/member-group", `{"Revision":1}`, 204)
	if view().GroupAvailable || !view().SupportAvailable {
		t.Fatal("clearing group affected lifetime support")
	}
}

func TestLegacySupportContact(t *testing.T) {
	for _, sep := range []string{"•", "·", "：", ":"} {
		a := permanentCampaign{Text: "微信号" + sep + "Test_Id-01"}
		if k, v, n := a.contactFields(); k != "微信号" || v != "Test_Id-01" || n != "" {
			t.Fatal(sep)
		}
	}
	for _, a := range []permanentCampaign{{Text: "微信号•ID 添加请备注"}, {Text: "微信号•demo123", ContactTitle: "邮箱", ContactValue: "test@example.org"}} {
		if k, v, n := a.contactFields(); k != a.ContactTitle || v != a.ContactValue || n != a.Text {
			t.Fatal("overrode custom contact")
		}
	}
}
