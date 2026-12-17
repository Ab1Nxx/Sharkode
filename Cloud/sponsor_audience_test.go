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

func TestSponsorAudience(t *testing.T) {
	g := sponsorFixture(t)
	var p struct {
		Page, SiteProof string
		Proofs          map[string]string
	}
	sponsorCall(t, g, "/v1/sponsors", nil, 200, &p)
	const ad = "sample-sponsor"
	hit := sponsorHit{Visitor: strings.Repeat("a", 32), Page: p.Page, Proof: p.SiteProof}
	send := func(agent, dnt string) {
		b, _ := json.Marshal(hit)
		req := httptest.NewRequest("POST", "/v1/sponsors/event", bytes.NewReader(b))
		req.Header.Set("User-Agent", agent)
		req.Header.Set("DNT", dnt)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		g.handler().ServeHTTP(w, req)
		if w.Code != 204 {
			t.Fatal(w.Code)
		}
	}
	send("Googlebot", "")
	send("Mozilla", "1")
	hit.Visitor = strings.Repeat("b", 32)
	send("Chrome", "")
	send("Chrome", "")
	hit.Visitor = strings.Repeat("c", 32)
	hit.Home = true
	send("Android", "")
	hit.ID = ad
	hit.Proof = p.Proofs[ad]
	hit.Sampled = true
	hit.VisibleMS = 400
	hit.Click = 1
	send("Android", "")
	hit.Timer = true
	hit.Click = 0
	hit.VisibleMS = 800
	send("Android", "")
	hit.VisibleMS = 500
	send("Android", "")
	var report struct {
		Site, Home, SiteIPs int
		Audience            audienceStats
		Rows                []sponsorRow
	}
	sponsorCall(t, g, "/api/sponsors", nil, 200, &report)
	a := report.Audience
	if report.Site != 2 || report.Home != 1 || report.SiteIPs != 1 || a.Mobile != 1 || a.Reached != 1 || a.VisibleMS != 800 || a.IPs != 1 || a.Timed != 1 || a != report.Rows[0].Audience || report.Rows[0].Total.Clicks != 1 {
		t.Fatalf("%+v", report)
	}
	if err := g.biz.db.Update(func(tx *bolt.Tx) error {
		root := bucket(tx, audienceTable)
		day := root.Bucket([]byte(routeDay()))
		if err := day.ForEach(func(k, v []byte) error {
			if bytes.Contains(append(bytes.Clone(k), v...), []byte("192.0.2.1")) {
				t.Fatal("raw IP")
			}
			return nil
		}); err != nil {
			return err
		}
		_, err := audienceDay(tx, time.Now().AddDate(0, 0, 90))
		if root.Bucket([]byte(routeDay())) != nil {
			t.Fatal("retention")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSponsorShare(t *testing.T) {
	g := sponsorFixture(t)
	const path = "/api/sponsors/access"
	var access struct {
		Token string
		Until int64
	}
	issue := map[string]any{"ID": "sample-sponsor", "Action": "issue"}
	w := httptest.NewRecorder()
	g.adminHandler().ServeHTTP(w, withOperator(httptest.NewRequest("POST", path, nil), operator{Role: "support"}))
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	sponsorCall(t, g, path, issue, 200, &access)
	read := func(token string, code int) {
		r := httptest.NewRequest("GET", "/v1/sponsors/report", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		g.handler().ServeHTTP(w, r)
		if w.Code != code {
			t.Fatal(w.Code)
		}
		if code == 200 {
			var obj map[string]any
			if json.Unmarshal(w.Body.Bytes(), &obj) != nil || obj["name"] == nil || obj["rows"] != nil || obj["site"] != nil || obj["Ad"] != nil || strings.Contains(w.Body.String(), token) {
				t.Fatal("unscoped response")
			}
		}
	}
	read(access.Token, 200)
	read("other."+strings.Split(access.Token, ".")[1], 403)
	sponsorCall(t, g, path, issue, 409, nil)
	old := access.Token
	issue["Previous"] = access.Until
	time.Sleep(2 * time.Millisecond)
	sponsorCall(t, g, path, issue, 200, &access)
	read(old, 403)
	read(access.Token, 200)
	issue["Action"] = "revoke"
	issue["Previous"] = access.Until
	sponsorCall(t, g, path, issue, 200, nil)
	read(access.Token, 403)
}
