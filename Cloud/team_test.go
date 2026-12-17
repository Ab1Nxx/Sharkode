package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTeamPublishingAndRevocation(t *testing.T) {
	dir := t.TempDir()
	b, err := openBusiness(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	g := gateway{dir: dir, biz: b}
	salt := random(16)
	password := "isolated-test-passphrase"
	h := g.adminSession(adminCredential{"lead", credential{Salt: salt, Hash: derive(password, salt)}})
	call := func(c *http.Cookie, method, path string, body any, code int) *httptest.ResponseRecorder {
		t.Helper()
		payload, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(payload))
		r.Host = "127.0.0.1:48701"
		r.Header.Set("X-Sharkode-Admin", "1")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, code, w.Body.String())
		}
		return w
	}
	login := func(user string) *http.Cookie {
		return call(nil, "POST", "/session", map[string]string{"Username": user, "Password": password}, 204).Result().Cookies()[0]
	}
	owner := login("lead")
	for _, role := range []string{"editor", "reviewer", "support"} {
		call(owner, "POST", "/api/team", map[string]any{"Name": role, "Role": role, "Password": password}, 204)
	}
	result := call(owner, "GET", "/api/team", nil, 200)
	if bytes.Contains(result.Body.Bytes(), []byte("Hash")) || bytes.Contains(result.Body.Bytes(), []byte("Password")) {
		t.Fatal("credential exposure")
	}
	editor, reviewer, support := login("editor"), login("reviewer"), login("support")
	for _, pair := range []struct {
		c *http.Cookie
		p string
	}{{editor, "/api/accounts"}, {reviewer, "/api/mail"}, {support, "/api/editorial"}, {editor, "/api/overview"}, {reviewer, "/internal-film.mp4"}} {
		call(pair.c, "GET", pair.p, nil, 403)
	}
	call(support, "POST", "/api/customer", nil, 403)
	call(editor, "POST", "/api/team", nil, 403)
	call(editor, "GET", "/api/editorial", nil, 200)
	body := map[string]any{"ID": "dy-01", "Title": "fixture", "Copy": "text", "Channel": "抖音", "Planned": "2026-12-20", "Action": "submit", "Version": 0}
	call(editor, "POST", "/api/editorial", body, 204)
	call(editor, "POST", "/api/editorial", body, 409)
	body["Version"] = 1
	body["Action"] = "approve"
	call(editor, "POST", "/api/editorial", body, 403)
	call(reviewer, "POST", "/api/editorial", body, 204)
	body["Version"] = 2
	body["Action"] = "published"
	body["URL"] = "https://example.com/video/1"
	call(editor, "POST", "/api/editorial", body, 409)
	body["URL"] = "https://www.douyin.com/video/1"
	call(editor, "POST", "/api/editorial", body, 204)
	body["Version"] = 3
	body["Action"] = "measure"
	body["Views"] = 135
	call(editor, "POST", "/api/editorial", body, 204)
	log := call(owner, "GET", "/api/records/audit?q=reviewer", nil, 200)
	if !bytes.Contains(log.Body.Bytes(), []byte("approve")) {
		t.Fatal("reviewer audit")
	}
	trash := map[string]any{"ID": "dy-02", "Action": "archive", "Version": 0}
	call(reviewer, "POST", "/api/editorial", trash, 403)
	call(editor, "POST", "/api/editorial", trash, 204)
	call(editor, "POST", "/api/editorial", trash, 409)
	trash["Version"] = 1
	trash["Action"] = "restore"
	call(editor, "POST", "/api/editorial", trash, 204)
	trash["Version"] = 2
	trash["Action"] = "archive"
	call(owner, "POST", "/api/editorial", trash, 204)
	trash["Version"] = 3
	trash["Action"] = "delete"
	call(editor, "POST", "/api/editorial", trash, 403)
	call(owner, "POST", "/api/editorial", trash, 204)
	if bytes.Contains(call(owner, "GET", "/api/editorial", nil, 200).Body.Bytes(), []byte(`"ID":"dy-02"`)) {
		t.Fatal("deleted seed resurrected")
	}
	call(owner, "POST", "/api/team", map[string]any{"Name": "editor", "Role": "editor", "Version": 1, "Disabled": true}, 204)
	call(editor, "GET", "/api/me", nil, 401)
	call(owner, "POST", "/api/team", map[string]any{"Name": "editor", "Role": "editor", "Version": 1}, 409)
	body["Version"] = 0
	body["ID"] = "self-review"
	body["Action"] = "submit"
	call(owner, "POST", "/api/editorial", body, 204)
	body["Version"] = 1
	body["Action"] = "approve"
	call(owner, "POST", "/api/editorial", body, 403)
}
