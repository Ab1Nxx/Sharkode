package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccountConsolePagingAndChanges(t *testing.T) {
	dir := t.TempDir()
	biz, err := openBusiness(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer biz.db.Close()
	g := gateway{dir: dir, biz: biz}
	for i := 0; i < 62; i++ {
		if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("user-Studio%03d", i)), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h := g.adminHandler()
	call := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	var result accountPage
	if err = json.Unmarshal(call("GET", "/api/accounts?q=STUDIO&page=2", "").Body.Bytes(), &result); err != nil || result.Total != 62 || len(result.Rows) != 25 || result.Rows[0].User != "Studio025" {
		t.Fatalf("paging: total %d, rows %d, error %v", result.Total, len(result.Rows), err)
	}
	change := `{"User":"Studio025","Action":"credits","Value":7,"Reason":"test","RequestID":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa","Previous":{"Credits":0}}`
	for i := 0; i < 2; i++ {
		if w := call("POST", "/api/customer", change); w.Code != 204 {
			t.Fatalf("change: %d", w.Code)
		}
	}
	if w := call("POST", "/api/customer", strings.Replace(change, "aaaaaaaa-", "baaaaaaa-", 1)); w.Code != 409 {
		t.Fatal("stale balance accepted", w.Code)
	}
	var detail struct {
		Credits int
		Log     []auditLine
	}
	if err = json.Unmarshal(call("GET", "/api/accounts/Studio025", "").Body.Bytes(), &detail); err != nil || detail.Credits != 7 || len(detail.Log) != 1 {
		t.Fatal(detail, err)
	}
	if w := call("POST", "/api/customer", `{"User":"Studio025","Action":"disable"}`); w.Code != 204 {
		t.Fatal(w.Code)
	}
	if err = json.Unmarshal(call("GET", "/api/accounts?status=disabled", "").Body.Bytes(), &result); err != nil || result.Total != 1 || result.Rows[0].User != "Studio025" {
		t.Fatal("filter", result, err)
	}
	p := `{"Enforced":true,"Free":{"Daily":3,"Period":45,"Devices":1},"Member":{"Daily":-1,"Period":-1,"Devices":-1},"Previous":{"Free":{"Daily":5,"Period":-1,"Devices":1},"Member":{"Daily":-1,"Period":-1,"Devices":-1}}}`
	if w := call("POST", "/api/policy", p); w.Code != 204 {
		t.Fatal("policy", w.Code)
	}
	if w := call("POST", "/api/policy", p); w.Code != 409 {
		t.Fatal("stale policy accepted", w.Code)
	}
	if w := call("GET", "/api/accounts?page=-1", ""); w.Code != 400 {
		t.Fatal("invalid page", w.Code)
	}
}
