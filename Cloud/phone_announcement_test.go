package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPhoneAnnouncement(t *testing.T) {
	f := mailSetup(t)
	a := "/api/phone-announcement"
	p := "/v1/announcements/ios"
	mailRequest(t, f.admin, "POST", a, phoneAnnouncement{Category: "promotion"}, 400)
	n := phoneAnnouncement{Category: "release", Title: "维护", Body: "周末更新"}
	for _, role := range []string{"editor", "reviewer", "support"} {
		if permits(operator{Role: role}, httptest.NewRequest("POST", a, nil)) {
			t.Fatal(role)
		}
	}
	mailRequest(t, f.public, "GET", p, nil, 204)
	mailRequest(t, f.admin, "POST", a, n, 200)
	mailRequest(t, f.public, "GET", p, nil, 204)
	n.Active = true
	mailRequest(t, f.admin, "POST", a, n, 409)
	n.Revision++
	mailRequest(t, f.admin, "POST", a, n, 200)
	if !strings.Contains(mailRequest(t, f.public, "GET", p, nil, 200), n.Body) {
		t.Fatal("missing announcement")
	}
	n.Revision++
	n.Body = ""
	mailRequest(t, f.admin, "POST", a, n, 400)
	n.Active = false
	mailRequest(t, f.admin, "POST", a, n, 200)
	mailRequest(t, f.public, "GET", p, nil, 204)
}

func TestPublishAnnouncementChannels(t *testing.T) {
	f := mailSetup(t)
	const endpoint = "/api/phone-announcement"
	n := map[string]any{"active": true, "title": "更新", "body": "新功能", "markdown": "**新功能**", "frequency": "launch"}
	mailRequest(t, f.admin, "POST", endpoint, n, 200)
	if result := mailRequest(t, f.admin, "GET", "/api/system-push", nil, 200); !strings.Contains(result, `"Revision":0`) {
		t.Fatal(result)
	}
	if result := mailRequest(t, f.public, "GET", "/v1/announcements/ios", nil, 200); !strings.Contains(result, `"frequency":"launch"`) || !strings.Contains(result, `"markdown":"**新功能**"`) {
		t.Fatal(result)
	}
	n["revision"] = 1
	n["push"] = true
	n["frequency"] = "once"
	mailRequest(t, f.admin, "POST", endpoint, n, 200)
	if result := mailRequest(t, f.admin, "GET", "/api/system-push", nil, 200); !strings.Contains(result, `"Revision":2`) {
		t.Fatal(result)
	}
	mailRequest(t, f.admin, "POST", endpoint, n, 409)
	n["revision"] = 2
	n["frequency"] = "invalid"
	mailRequest(t, f.admin, "POST", endpoint, n, 400)
}
