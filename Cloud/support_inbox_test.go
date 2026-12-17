package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSupportInboxIsPrivate(t *testing.T) {
	f := mailSetup(t)
	r := httptest.NewRequest("POST", "/v1/support", strings.NewReader("email=qa%40example.com&message=sample+support+request"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	f.public.ServeHTTP(w, r)
	if w.Code != 303 {
		t.Fatal(w.Code)
	}
	r = httptest.NewRequest("GET", "/api/support", nil)
	if permits(operator{Role: "editor"}, r) || !permits(operator{Role: "support"}, r) {
		t.Fatal("role")
	}
	w = httptest.NewRecorder()
	f.g.supportInbox(w, r)
	if !strings.Contains(w.Body.String(), "sample support request") {
		t.Fatal("missing submission")
	}
	w = httptest.NewRecorder()
	f.public.ServeHTTP(w, r)
	if w.Code == 200 {
		t.Fatal("public inbox")
	}
}
