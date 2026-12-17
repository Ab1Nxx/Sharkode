package main

import (
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"strings"
	"testing"
)

func enableFixtureEmail(t *testing.T, f *mailFixture) {
	t.Helper()
	mailRequest(t, f.admin, "POST", "/api/email-access", map[string]any{"enabled": true, "revision": 0}, 200)
}

func TestEmailAccessSwitch(t *testing.T) {
	t.Setenv("SHARKODE_MAIL_READY", "0")
	f := mailSetup(t)
	cfg := func(value bool, rev int, want int) {
		t.Helper()
		mailRequest(t, f.admin, "POST", "/api/email-access", map[string]any{"enabled": value, "revision": rev}, want)
	}
	avail := func(want int, reason string) {
		t.Helper()
		if got := mailRequest(t, f.public, "POST", "/v1/email/availability", nil, want); !strings.Contains(got, reason) {
			t.Fatal(got)
		}
	}
	avail(503, "email_login_disabled")
	body := mailRequest(t, f.admin, "GET", "/api/email-access", nil, 200)
	if !strings.Contains(body, `"enabled":false`) || !strings.Contains(body, `"deliveryReady":true`) {
		t.Fatal(body)
	}
	mailRequest(t, f.admin, "POST", "/api/email-access", map[string]bool{"enabled": true}, 400)
	for _, role := range []string{"editor", "support", "reviewer"} {
		for _, method := range []string{"GET", "POST"} {
			if permits(operator{Role: role}, httptest.NewRequest(method, "/api/email-access", nil)) {
				t.Fatal(role)
			}
		}
	}
	form := emailForm{Email: "closed@example.org", Purpose: "login"}
	for _, purpose := range []string{"login", "register"} {
		form.Purpose = purpose
		for _, step := range []string{"code", "finish"} {
			mailRequest(t, f.public, "POST", "/v1/email/"+step, form, 503)
		}
	}
	if len(f.letters) != 0 {
		t.Fatal("delivered while closed")
	}
	cfg(true, 0, 200)
	cfg(false, 0, 409)
	avail(204, "")
	form.Purpose = "login"
	mailRequest(t, f.public, "POST", "/v1/email/code", form, 202)
	form.Code = f.letters[0].Code
	cfg(false, 1, 200)
	avail(503, "email_login_disabled")
	mailRequest(t, f.public, "POST", "/v1/email/finish", form, 503)
	cfg(true, 2, 200)
	mailRequest(t, f.public, "POST", "/v1/email/finish", form, 422)
	mailRequest(t, f.public, "POST", "/v1/email/code", form, 202)
	form.Code = f.letters[1].Code
	var session map[string]string
	if err := json.Unmarshal([]byte(mailRequest(t, f.public, "POST", "/v1/email/finish", form, 200)), &session); err != nil {
		t.Fatal(err)
	}
	cfg(false, 3, 200)
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Authorization", "Bearer "+session["token"])
	if f.g.principal(r) != form.Email {
		t.Fatal("old session lost")
	}
	cfg(true, 4, 200)
	f.g.mailer = nil
	avail(503, "mail_unavailable")
	mailRequest(t, f.public, "POST", "/v1/email/code", form, 503)
	if e := f.g.biz.db.View(func(tx *bolt.Tx) error {
		p, e := readEmailAccess(tx)
		if !p.Enabled || p.Revision != 5 || bucket(tx, "audit").Stats().KeyN != 5 {
			t.Fatal(p)
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
