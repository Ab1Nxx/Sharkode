package main

import (
	"fmt"
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestUploadMeter(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	b := g.biz
	u := "filetest"
	cred := credential{Salt: random(16), Hash: random(32)}
	if err := publishCredential(g.dir, u, cred, false); err != nil {
		t.Fatal(err)
	}
	device := "00000000-0000-4000-8000-000000000001"
	token := g.issue(u, cred, "dev."+device+".test", time.Hour)
	view := func() accountView {
		a, e := b.view(u)
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	if a := view(); a.FileUploadDaily != -1 || a.FullscreenProOnly {
		t.Fatal("legacy")
	}
	policyPost := func(limit int, expected int) {
		body := fmt.Sprintf(`{"Free":{"Daily":5,"Period":-1,"Devices":1},"Member":{"Daily":-1,"Period":-1,"Devices":-1},"FullscreenProOnly":true,"FileUploadDaily":%d}`, limit)
		w := httptest.NewRecorder()
		g.adminHandler().ServeHTTP(w, httptest.NewRequest("POST", "/api/policy", strings.NewReader(body)))
		if w.Code != expected {
			t.Fatal("policy", w.Code, w.Body.String())
		}
	}
	policyPost(-1, 400)
	policyPost(1000001, 400)
	policyPost(2, 204)
	if a := view(); a.FileUploadRemaining != 2 || !a.FullscreenProOnly {
		t.Fatal("config")
	}
	// A legacy computer cannot count encrypted attachments. Refuse only
	// the upload lane, not the rest of its session.
	g.lanes = map[string]*lane{}
	g.requests = make(chan struct{}, 2)
	g.polls = make(chan struct{}, 2)
	legacy := httptest.NewRequest("POST", "/v1/devices/"+device+"/pull", nil)
	legacy.Header.Set("Authorization", "Bearer "+token)
	call := httptest.NewRequest("POST", "/v1/devices/"+device+"/call", strings.NewReader(`{"id":"00000000-0000-4000-8000-000000000111","data":"sealed"}`))
	call.Header.Set("Authorization", "Bearer "+g.issue(u, cred, "phone", time.Hour))
	call.Header.Set("X-Sharkode-Traffic", "attachment")
	done := make(chan int, 1)
	go func() { w := httptest.NewRecorder(); f.public.ServeHTTP(w, call); done <- w.Code }()
	w := httptest.NewRecorder()
	f.public.ServeHTTP(w, legacy)
	if code := <-done; code != 426 || w.Code != 204 {
		t.Fatal("legacy", code, w.Code)
	}
	meter := func(tok string, i int, phase string) int {
		body := fmt.Sprintf(`{"Device":"%s","Action":"00000000-0000-4000-8000-%012d","Phase":"%s"}`, device, i, phase)
		r := httptest.NewRequest("POST", "/v1/commerce/upload-meter", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, r)
		return w.Code
	}
	if code := meter(g.issue(u, cred, "phone", time.Hour), 1, "save"); code != 403 {
		t.Fatal("phone", code)
	}
	for range 2 {
		if code := meter(token, 1, "save"); code != 204 {
			t.Fatal("device", code)
		}
	}
	if view().FileUploadRemaining != 1 {
		t.Fatal("retry")
	}
	var wg sync.WaitGroup
	var ok atomic.Int32
	for i := 2; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			switch code := meter(token, i, "save"); code {
			case 204:
				ok.Add(1)
			case 402:
			default:
				t.Error(code)
			}
		}(i)
	}
	wg.Wait()
	if ok.Load() != 1 || view().FileUploadRemaining != 0 {
		t.Fatal("race", ok.Load())
	}
	for range 2 {
		if meter(token, 1, "refund") != 204 {
			t.Fatal("refund")
		}
	}
	if view().FileUploadRemaining != 1 {
		t.Fatal("refund twice")
	}
	if err := b.db.Update(func(tx *bolt.Tx) error {
		return save(tx, "counts", u+"/watch/upload", watchDaily{Day: "2000-01-01", Used: 2})
	}); err != nil {
		t.Fatal(err)
	}
	if view().FileUploadRemaining != 2 {
		t.Fatal("reset")
	}
	if err := b.db.Update(func(tx *bolt.Tx) error {
		c, e := person(tx, u)
		if e != nil {
			return e
		}
		c.GrantUntil = time.Now().Unix() + 3600
		return save(tx, "accounts", u, c)
	}); err != nil {
		t.Fatal(err)
	}
	if view().FileUploadDaily != -1 || meter(token, 11, "save") != 204 {
		t.Fatal("pro")
	}
}
