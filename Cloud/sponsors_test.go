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

func sponsorFixture(t *testing.T) *gateway {
	t.Helper()
	dir := t.TempDir()
	b, e := openBusiness(dir)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { b.db.Close() })
	if err := b.db.Update(func(tx *bolt.Tx) error {
		var a sponsor
		if err := load(tx, "sponsors", "sample-sponsor", &a); err != nil {
			return err
		}
		a.Enabled = true
		return save(tx, "sponsors", a.ID, a)
	}); err != nil {
		t.Fatal(err)
	}
	return &gateway{dir: dir, biz: b, signing: random(32)}
}
func sponsorCall(t *testing.T, g *gateway, path string, in any, status int, out any) {
	t.Helper()
	method := "GET"
	if in != nil {
		method = "POST"
	}
	body, e := json.Marshal(in)
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	if strings.HasPrefix(path, "/api/") {
		g.adminHandler().ServeHTTP(w, withOperator(r, operator{Name: "operator", Role: "owner"}))
	} else {
		g.handler().ServeHTTP(w, r)
	}
	if w.Code != status {
		t.Fatalf("%s %d: %s", path, w.Code, w.Body.String())
	}
	if out != nil {
		if e = json.Unmarshal(w.Body.Bytes(), out); e != nil {
			t.Fatal(e)
		}
	}
}

type testSponsorPage struct {
	Cards  []struct{ ID, Intro string }
	Page   string
	Proofs map[string]string
}

func TestSponsorControl(t *testing.T) {
	g := sponsorFixture(t)
	for _, role := range []string{"editor", "reviewer", "support"} {
		for _, m := range []string{"GET", "POST"} {
			r := httptest.NewRequest(m, "/api/sponsors", nil)
			if permits(operator{Role: role}, r) {
				t.Fatalf("unexpected %s access", role)
			}
			w := httptest.NewRecorder()
			g.adminHandler().ServeHTTP(w, withOperator(r, operator{Role: role}))
			if w.Code != 403 {
				t.Fatal(w.Code)
			}
		}
	}
	const endpoint = "/api/sponsors"
	change := func(a sponsor, k string, status int) sponsor {
		var result sponsor
		input := map[string]any{"Ad": a, "Action": k}
		if status == 200 {
			sponsorCall(t, g, endpoint, input, status, &result)
		} else {
			sponsorCall(t, g, endpoint, input, status, nil)
		}
		return result
	}
	listing := func() testSponsorPage {
		var p testSponsorPage
		sponsorCall(t, g, "/v1/sponsors?lang=ja", nil, 200, &p)
		return p
	}
	if len(listing().Cards) != 1 {
		t.Fatal("missing seed")
	}
	seed := sponsor{ID: "sample-sponsor", Version: 1}
	paused := change(seed, "pause", 200)
	change(seed, "enable", 409)
	if e := g.biz.db.Update(seedSponsors); e != nil || len(listing().Cards) != 0 {
		t.Fatal("paused seed returned")
	}
	change(paused, "enable", 200)
	a := sponsor{Name: "QA", Enabled: true, Copy: map[string]sponsorText{"zh-CN": {Intro: "测试"}}}
	for _, invalid := range []string{"", "javascript:alert(1)", "http://example.test", "https://abc@example.test"} {
		a.URL = invalid
		change(a, "save", 400)
	}
	a.URL = "https://example.test"
	a.Start = time.Now().Unix() + 1000
	a.End = a.Start - 20
	change(a, "save", 400)
	a.End = 0
	a = change(a, "save", 200)
	if len(listing().Cards) != 1 {
		t.Fatal("not started")
	}
	a.Start = 0
	a.End = time.Now().Unix() - 1
	a = change(a, "save", 200)
	if len(listing().Cards) != 1 {
		t.Fatal("ended")
	}
	a.End = 0
	a = change(a, "save", 200)
	p := listing()
	if len(p.Cards) != 2 || p.Cards[0].ID != a.ID || p.Cards[0].Intro != "测试" {
		t.Fatal("rank or fallback")
	}
	a = change(a, "archive", 200)
	if len(listing().Cards) != 1 {
		t.Fatal("archive")
	}
	a = change(a, "restore", 200)
	if a.Enabled || a.Archived {
		t.Fatal("restored without approval")
	}
	sponsorCall(t, g, endpoint, map[string]any{"Action": "save", "Ad": a, "Image": "YWJj"}, 400, nil)
}
func TestSponsorMeasurement(t *testing.T) {
	g := sponsorFixture(t)
	const id = "sample-sponsor"
	const event = "/v1/sponsors/event"
	var page testSponsorPage
	sponsorCall(t, g, "/v1/sponsors", nil, 200, &page)
	visitor := strings.Repeat("a", 32)
	hit := sponsorHit{ID: id, Page: page.Page, Visitor: visitor}
	sponsorCall(t, g, event, hit, 403, nil)
	hit.Proof = page.Proofs[id]
	for _, value := range []int{2, 1, 0, 1, 0} {
		hit.Click = value
		sponsorCall(t, g, event, hit, 204, nil)
	}
	hit.Visitor = strings.Repeat("b", 32)
	hit.Click = 3
	sponsorCall(t, g, event, hit, 204, nil)
	sponsorCall(t, g, "/v1/sponsors", nil, 200, &page)
	hit.Page = page.Page
	hit.Proof = page.Proofs[id]
	hit.Click = 0
	sponsorCall(t, g, event, hit, 204, nil)
	today := routeDay()
	date, _ := time.Parse(time.DateOnly, today)
	if e := g.biz.db.Update(func(tx *bolt.Tx) error {
		yesterday := date.Add(-24 * time.Hour)
		return recordSponsorHit(tx, yesterday, sponsorHit{ID: id, Page: "yesterday", Click: 1}, g.sponsorProof("visitor", visitor))
	}); e != nil {
		t.Fatal(e)
	}
	var report struct {
		Total sponsorStats
		Rows  []sponsorRow
	}
	sponsorCall(t, g, "/api/sponsors", nil, 200, &report)
	if report.Total != (sponsorStats{3, 3, 2, 1}) || report.Rows[0].Total != report.Total {
		t.Fatalf("period totals %+v", report)
	}
	if report.Rows[0].Days[today] != (sponsorStats{2, 2, 2, 1}) {
		t.Fatal("today")
	}
	sponsorCall(t, g, "/api/sponsors?start="+today+"&end="+today, nil, 200, &report)
	if report.Total != (sponsorStats{2, 2, 2, 1}) {
		t.Fatal("range")
	}
	sponsorCall(t, g, "/api/sponsors?start=2020-01-01&end=2020-01-01", nil, 400, nil)
	if g.public != nil {
		t.Fatal("sponsor events consumed account limits")
	}
	if e := g.biz.db.Update(func(tx *bolt.Tx) error {
		if err := recordSponsorHit(tx, date.AddDate(0, 0, 90), hit, g.sponsorProof("visitor", visitor)); err != nil {
			return err
		}
		if bucket(tx, "sponsor-pages").Bucket([]byte(today)) != nil {
			t.Fatal("retention")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestSponsorMultiplePlacements(t *testing.T) {
	g := sponsorFixture(t)
	var second sponsor
	sponsorCall(t, g, "/api/sponsors", map[string]any{"Action": "save", "Ad": sponsor{
		Name: "Second", Rank: 2, Enabled: true, URL: "https://example.test/", Copy: map[string]sponsorText{"zh-CN": {Intro: "第二条"}}}}, 200, &second)
	var p testSponsorPage
	sponsorCall(t, g, "/v1/sponsors", nil, 200, &p)
	if len(p.Cards) != 2 {
		t.Fatal("expected both cards")
	}
	for _, card := range p.Cards {
		hit := sponsorHit{ID: card.ID, Visitor: strings.Repeat("e", 32), Page: p.Page, Proof: p.Proofs[card.ID], Click: 1}
		sponsorCall(t, g, "/v1/sponsors/event", hit, 204, nil)
	}
	sponsorCall(t, g, "/api/sponsors", map[string]any{"Action": "pause", "Ad": second}, 200, nil)
	sponsorCall(t, g, "/v1/sponsors/event", sponsorHit{ID: second.ID, Visitor: strings.Repeat("e", 32), Page: p.Page, Proof: p.Proofs[second.ID], Click: 2}, 204, nil)
	var report struct {
		Total sponsorStats
		Rows  []sponsorRow
	}
	sponsorCall(t, g, "/api/sponsors", nil, 200, &report)
	if len(report.Rows) != 2 || report.Total != (sponsorStats{2, 2, 1, 1}) {
		t.Fatalf("cross-ad totals: %+v", report.Total)
	}
	for _, row := range report.Rows {
		if row.Total != (sponsorStats{1, 1, 1, 1}) {
			t.Fatalf("per-ad totals: %+v", row.Total)
		}
	}
}
