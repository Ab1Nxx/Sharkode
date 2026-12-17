package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAdminLoginRevocation(t *testing.T) {
	salt := random(16)
	dir := t.TempDir()
	fixture := []byte("private video fixture")
	if err := os.WriteFile(filepath.Join(dir, "internal-film.mp4"), fixture, 0600); err != nil {
		t.Fatal(err)
	}
	handler := (&gateway{dir: dir}).adminSession(adminCredential{"operator", credential{Salt: salt, Hash: derive("fixture", salt)}})
	call := func(method, path, password string, cookie *http.Cookie, header bool) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"Username": "operator", "Password": password})
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Host = "127.0.0.1:48701"
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if header {
			r.Header.Set("X-Sharkode-Admin", "1")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/", "", nil, false); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := call("GET", "/api/overview", "", nil, false); w.Code != 401 || w.Header().Get("WWW-Authenticate") != "" {
		t.Fatal("unprotected dashboard or browser password dialog")
	}
	if w := call("POST", "/session", "fixture", nil, false); w.Code != 403 {
		t.Fatal("missing request header allowed")
	}
	if w := call("POST", "/session", "incorrect", nil, true); w.Code != 401 {
		t.Fatal("invalid password accepted")
	}
	w := call("POST", "/session", "fixture", nil, true)
	if w.Code != 204 || len(w.Result().Cookies()) != 1 {
		t.Fatal("sign in", w.Code)
	}
	c := w.Result().Cookies()[0]
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/manage/" {
		t.Fatal("cookie scope")
	}
	if w := call("GET", "/", "", c, false); !bytes.Contains(w.Body.Bytes(), []byte("logout")) {
		t.Fatal("missing private dashboard")
	}
	if w := call("GET", "/?view=film", "", c, false); !bytes.Contains(w.Body.Bytes(), []byte("<video")) {
		t.Fatal("missing private screening")
	}
	if w := call("GET", "/internal-film.mp4", "", nil, false); w.Code != 401 {
		t.Fatal("public video", w.Code)
	}
	if w := call("GET", "/internal-film.mp4", "", c, false); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), fixture) {
		t.Fatal("authenticated video", w.Code)
	}
	if w := call("POST", "/logout", "", c, true); w.Code != 204 {
		t.Fatal(w.Code)
	}
	if w := call("GET", "/api/overview", "", c, false); w.Code != 401 {
		t.Fatal("session survived logout")
	}
	if w := call("GET", "/internal-film.mp4", "", c, false); w.Code != 401 {
		t.Fatal("media available after logout")
	}
}
