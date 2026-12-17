package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"
)

type mailFixture struct {
	g             *gateway
	public, admin http.Handler
	letters       []letter
}

func mailSetup(t *testing.T) *mailFixture {
	t.Helper()
	dir := t.TempDir()
	db, err := openBusiness(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.db.Close() })
	g := &gateway{dir: dir, biz: db, signing: random(32), auth: make(chan struct{}, 2), attempts: map[string][]time.Time{}}
	f := &mailFixture{g: g, public: g.handler(), admin: g.adminHandler()}
	g.mailer = func(m letter) error { f.letters = append(f.letters, m); return nil }
	return f
}
func mailRequest(t *testing.T, h http.Handler, method, path string, form any, want int) string {
	t.Helper()
	b, _ := json.Marshal(form)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return w.Body.String()
}
func TestVerifiedEmailRecovery(t *testing.T) {
	f := mailSetup(t)
	enableFixtureEmail(t, f)
	form := emailForm{Email: "Test+1@example.org", Purpose: "register", Language: "en", Password: "first-password"}
	mailRequest(t, f.public, "POST", "/v1/email/code", form, 202)
	code := f.letters[0].Code
	mailRequest(t, f.public, "POST", "/v1/email/code", form, 429)
	form.Code = "broken"
	mailRequest(t, f.public, "POST", "/v1/email/finish", form, 422)
	form.Code = code
	out := mailRequest(t, f.public, "POST", "/v1/email/finish", form, 200)
	var session map[string]string
	json.Unmarshal([]byte(out), &session)
	if session["token"] == "" {
		t.Fatal("missing token")
	}
	mailRequest(t, f.public, "POST", "/v1/email/finish", form, 422)
	owner := strings.ToLower(form.Email)
	old, err := f.g.user(owner)
	if err != nil {
		t.Fatal(err)
	}
	id := "00000000-0000-4000-8000-000000000001"
	hostToken := f.g.issue(owner, old, "dev."+id+".test", time.Hour)
	if err := f.g.biz.db.Update(func(tx *bolt.Tx) error { return bindDevice(tx, owner, id, hostToken) }); err != nil {
		t.Fatal(err)
	}
	form.Purpose = "reset"
	mailRequest(t, f.public, "POST", "/v1/email/code", form, 202)
	form.Code = f.letters[1].Code
	form.Password = "updated-password"
	mailRequest(t, f.public, "POST", "/v1/email/finish", form, 204)
	newLogin := mailRequest(t, f.public, "POST", "/v1/login", map[string]string{"Username": owner, "Password": form.Password}, 200)
	mailRequest(t, f.public, "POST", "/v1/login", map[string]string{"Username": form.Email, "Password": "first-password"}, 401)
	req := httptest.NewRequest("POST", "/", nil)
	req.Header.Set("Authorization", "Bearer "+session["token"])
	if f.g.principal(req) != "" {
		t.Fatal("password reset retained old session")
	}
	var binding deviceBinding
	if err := f.g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "devices", owner+"/"+id, &binding) }); err != nil || !binding.Revoked {
		t.Fatal("stale device still holds a slot", err)
	}
	check := func(path, token, device string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/"+path, strings.NewReader(`{"device":"`+device+`"}`))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, r)
		if w.Code != want || want == 200 && !strings.Contains(w.Body.String(), `"state":"revoked"`) {
			t.Fatalf("%s returned %d %s", path, w.Code, w.Body.String())
		}
	}
	check("devices/"+id+"/pull", hostToken, id, 401)
	check("commerce/status", hostToken, id, 401)
	check("commerce/binding-state", hostToken, id, 200)
	check("commerce/unlink", hostToken, id, 204)
	// Existing deployments retained active slots before the reset fix.
	setBinding := func(token string) {
		if err := f.g.biz.db.Update(func(tx *bolt.Tx) error {
			return save(tx, "devices", owner+"/"+id, deviceBinding{Fingerprint: fingerprint(token)})
		}); err != nil {
			t.Fatal(err)
		}
	}
	setBinding(hostToken)
	check("commerce/unlink", hostToken+"x", id, 401)
	check("commerce/unlink", hostToken, "00000000-0000-4000-8000-000000000002", 401)
	check("commerce/binding-state", hostToken, id, 200)
	if err := f.g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "devices", owner+"/"+id, &binding) }); err != nil || !binding.Revoked {
		t.Fatal("legacy slot not released")
	}
	var fresh map[string]string
	if err := json.Unmarshal([]byte(newLogin), &fresh); err != nil {
		t.Fatal(err)
	}
	if err := f.g.biz.db.Update(func(tx *bolt.Tx) error {
		return save(tx, "settings", "policy", policy{Enforced: true, Free: limits{0, 0, 1}})
	}); err != nil {
		t.Fatal(err)
	}
	newID := "00000000-0000-4000-8000-000000000003"
	var qr, linked map[string]string
	raw := mailRequest(t, f.public, "POST", "/v1/enroll/start", map[string]string{"device": newID}, 200)
	if err := json.Unmarshal([]byte(raw), &qr); err != nil {
		t.Fatal(err)
	}
	claim := httptest.NewRequest("POST", "/v1/enroll/claim", strings.NewReader(`{"device":"`+newID+`","secret":"`+qr["claim"]+`"}`))
	claim.Header.Set("Authorization", "Bearer "+fresh["token"])
	receipt := httptest.NewRecorder()
	f.public.ServeHTTP(receipt, claim)
	if receipt.Code != 204 {
		t.Fatalf("new QR claim: %d", receipt.Code)
	}
	raw = mailRequest(t, f.public, "POST", "/v1/enroll/poll", map[string]string{"device": newID, "secret": qr["poll"]}, 200)
	if err := json.Unmarshal([]byte(raw), &linked); err != nil {
		t.Fatal(err)
	}
	poll := httptest.NewRequest("POST", "/", nil)
	poll.SetPathValue("device", newID)
	poll.Header.Set("Authorization", "Bearer "+linked["token"])
	poll.Header.Set("X-Sharkode-Meter", "1")
	if user, status := f.g.authorizeDevice(poll, true); user != owner || status != 200 {
		t.Fatalf("fresh device %q expected %q status %d", user, owner, status)
	}
	// A valid host credential remains valid when a release blocks remote traffic.
	gate := updateNotice{Version: "1.0.12", Build: 257, MinimumBuild: 257, Active: true}
	mailRequest(t, f.admin, "POST", "/api/updates/macos", gate, 200)
	poll.SetPathValue("op", "pull")
	poll.Header.Set("X-Sharkode-Client", "macOS/1.0.11/238")
	denied := httptest.NewRecorder()
	f.g.route(denied, poll)
	if denied.Code != 412 {
		t.Fatalf("expected upgrade, got %d", denied.Code)
	}
	gate.MinimumBuild = 0
	gate.Revision++
	mailRequest(t, f.admin, "POST", "/api/updates/macos", gate, 200)
	if f.g.requiresUpgrade(poll, true) {
		t.Fatal("ordinary notice blocked host")
	}
	setBinding("replacement")
	check("commerce/unlink", hostToken, id, 401)
	// Legacy email-shaped usernames never implicitly acquire verified-email recovery.
	if err := publishCredential(f.g.dir, "legacy@example.org", credential{Salt: random(16), Hash: random(32)}, false); err != nil {
		t.Fatal(err)
	}
	form.Email = "legacy@example.org"
	mailRequest(t, f.public, "POST", "/v1/email/code", form, 202)
	if len(f.letters) != 2 {
		t.Fatal("unverified legacy account sent a recovery code")
	}
}
func TestMailConsentLifecycle(t *testing.T) {
	f := mailSetup(t)
	form := map[string]string{"email": "reader@example.org", "language": "en"}
	batch := map[string]string{"ID": "00000000-0000-4000-8000-000000000001", "Title": "Release news", "Body": "Hello <script>"}
	mailRequest(t, f.public, "POST", "/v1/newsletter/subscribe", form, 200)
	if err := f.g.dispatchLetter(); err != nil {
		t.Fatal(err)
	}
	approve, _ := url.Parse(f.letters[0].URL)
	if approve.Scheme != "https" || approve.Host != "legacy.example.invalid" {
		t.Fatal("wrong confirmation origin")
	}
	report := mailRequest(t, f.admin, "GET", "/api/mail", nil, 200)
	if !strings.Contains(report, "reader@example.org") || !strings.Contains(report, "确认邮件已提交") {
		t.Fatal("missing subscriber delivery status")
	}
	mailRequest(t, f.public, "GET", approve.RequestURI(), nil, 200)
	if !strings.Contains(mailRequest(t, f.admin, "POST", "/api/mail", batch, 200), `"queued":0`) {
		t.Fatal("unconfirmed subscriber queued")
	}
	mailRequest(t, f.public, "POST", approve.RequestURI(), nil, 200)
	batch["ID"] = "00000000-0000-4000-8000-000000000002"
	for range 2 {
		mailRequest(t, f.admin, "POST", "/api/mail", batch, 200)
	}
	for range 2 {
		if err := f.g.dispatchLetter(); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.letters) != 2 {
		t.Fatal("duplicate campaign")
	}
	m := f.letters[1]
	raw, err := m.message()
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	_, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	reader := multipart.NewReader(msg.Body, params["boundary"])
	for _, kind := range []string{"text/plain", "text/html"} {
		part, err := reader.NextPart()
		if err != nil || !strings.HasPrefix(part.Header.Get("Content-Type"), kind) {
			t.Fatal("missing MIME alternative")
		}
		io.Copy(io.Discard, part)
	}
	if msg.Header.Get("List-Unsubscribe-Post") == "" {
		t.Fatal("One-Click missing")
	}
	leave, _ := url.Parse(m.Unsubscribe)
	batch["ID"] = "00000000-0000-4000-8000-000000000003"
	mailRequest(t, f.admin, "POST", "/api/mail", batch, 200)
	mailRequest(t, f.public, "POST", leave.RequestURI(), nil, 200)
	if err := f.g.dispatchLetter(); err != nil || len(f.letters) != 2 {
		t.Fatal("sent after unsubscribe")
	}
	mailRequest(t, f.public, "POST", approve.RequestURI(), nil, 410)
	f.g.biz.db.View(func(tx *bolt.Tx) error {
		if bucket(tx, "subscribers").Stats().KeyN != 0 {
			t.Fatal("address retained")
		}
		return nil
	})
}

func TestPasswordlessEmailLifecycle(t *testing.T) {
	f := mailSetup(t)
	enableFixtureEmail(t, f)
	form := emailForm{Email: "ALICE@example.org", Purpose: "login", Language: "en"}
	send := func() {
		mailRequest(t, f.public, "POST", "/v1/email/code", form, 202)
		form.Code = f.letters[len(f.letters)-1].Code
	}
	finish := func() {
		data := mailRequest(t, f.public, "POST", "/v1/email/finish", form, 200)
		var out map[string]string
		if json.Unmarshal([]byte(data), &out) != nil || out["username"] != "alice@example.org" || out["token"] == "" {
			t.Fatal("invalid session")
		}
	}
	send()
	correct := form.Code
	if _, e := f.g.user("alice@example.org"); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("created account before email proof")
	}
	form.Code = "......"
	mailRequest(t, f.public, "POST", "/v1/email/finish", form, 422)
	form.Code = correct
	finish()
	mailRequest(t, f.public, "POST", "/v1/email/finish", form, 422)
	first, e := f.g.user("alice@example.org")
	if e != nil || !first.OTPOnly {
		t.Fatal("expected verified passwordless account")
	}
	send()
	finish()
	second, _ := f.g.user("alice@example.org")
	if !bytes.Equal(first.Hash, second.Hash) {
		t.Fatal("repeat login changed account credential")
	}
	form.Purpose = "reset"
	mailRequest(t, f.public, "POST", "/v1/email/code", form, 202)
	if len(f.letters) != 3 {
		t.Fatal("missing password setup code")
	}
	form.Code = f.letters[2].Code
	form.Password = "new-password"
	mailRequest(t, f.public, "POST", "/v1/email/finish", form, 204)
	f.g.mailer = nil
	mailRequest(t, f.public, "POST", "/v1/email/availability", map[string]string{"method": "password"}, 204)
	login := map[string]string{"username": form.Email, "password": form.Password}
	mailRequest(t, f.public, "POST", "/v1/login", login, 200)
	mailRequest(t, f.admin, "POST", "/api/email-access", map[string]any{"enabled": false, "revision": 1}, 200)
	mailRequest(t, f.public, "POST", "/v1/login", login, 503)
	mailRequest(t, f.admin, "POST", "/api/email-access", map[string]any{"enabled": true, "revision": 2}, 200)
	f.g.mailer = func(m letter) error { f.letters = append(f.letters, m); return nil }
	form.Email = "legacy@example.org"
	form.Purpose = "login"
	if e := publishCredential(f.g.dir, form.Email, credential{Salt: random(16), Hash: random(32)}, false); e != nil {
		t.Fatal(e)
	}
	mailRequest(t, f.public, "POST", "/v1/email/code", form, 202)
	if len(f.letters) != 3 {
		t.Fatal("unverified username accepted for email auth")
	}
}
