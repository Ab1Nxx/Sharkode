package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUpdateNoticeLifecycle(t *testing.T) {
	f := mailSetup(t)
	path := "/v1/updates/windows"
	admin := "/api/updates/windows"
	mailRequest(t, f.public, "GET", path, nil, 204)
	n := updateNotice{Version: "1.1.0", Build: 125, Active: true}
	mailRequest(t, f.admin, "POST", admin, n, 200)
	if !strings.Contains(mailRequest(t, f.public, "GET", path, nil, 200), "1.1.0") {
		t.Fatal("missing notice")
	}
	mailRequest(t, f.admin, "POST", admin, n, 409)
	n.Active = false
	n.Revision++
	mailRequest(t, f.admin, "POST", admin, n, 200)
	mailRequest(t, f.public, "GET", path, nil, 204)
}

func TestRequiredUpdatePolicy(t *testing.T) {
	f := mailSetup(t)
	n := updateNotice{Version: "1.0.12", Build: 257, MinimumBuild: 258, Active: true}
	admin := "/api/updates/ios"
	mailRequest(t, f.admin, "POST", admin, n, 400)
	n.MinimumBuild = 257
	n.StartsAt = time.Now().Unix() + 3600
	mailRequest(t, f.admin, "POST", admin, n, 200)
	mailRequest(t, f.public, "GET", "/v1/updates/ios", nil, 204)
	r := httptest.NewRequest("POST", "/", nil)
	r.Header.Set("User-Agent", "Sharkode/238 CFNetwork/1")
	if f.g.requiresUpgrade(r, false) {
		t.Fatal("early block")
	}
	n.StartsAt = 0
	n.Revision++
	mailRequest(t, f.admin, "POST", admin, n, 200)
	if !f.g.requiresUpgrade(r, false) || f.g.requiresUpgrade(r, true) {
		t.Fatal("legacy Apple role")
	}
	r.Header.Del("User-Agent")
	for header, want := range map[string]bool{"": false, "Android/0.8.23/32": false, "iOS/1.0.12/256": true, "iOS/1.0.12/257": false, "iOS/1.0.13/260": false} {
		r.Header.Set("X-Sharkode-Client", header)
		if f.g.requiresUpgrade(r, false) != want {
			t.Fatal(header)
		}
	}
	r.Header.Set("X-Sharkode-Client", "iOS/1.0.12/256")
	n.Active = false
	n.Revision++
	mailRequest(t, f.admin, "POST", admin, n, 200)
	if f.g.requiresUpgrade(r, false) {
		t.Fatal("withdraw")
	}
	n.Active = true
	n.Revision = 0
	n.DownloadURL = "https://gateway.example.invalid.example/downloads/x.apk"
	mailRequest(t, f.admin, "POST", "/api/updates/android", n, 400)
	n.DownloadURL = "https://download.gateway.example.invalid/downloads/Sharkode.apk"
	mailRequest(t, f.admin, "POST", "/api/updates/android", n, 200)
}

func TestAndroidForceAndWithdraw(t *testing.T) {
	f := mailSetup(t)
	n := updateNotice{Version: "0.8.30", Build: 39, MinimumBuild: 38, Active: true, DownloadURL: "https://gateway.example.invalid/downloads/android/39/Sharkode-0.8.30.apk"}
	const admin = "/api/updates/android"
	mailRequest(t, f.admin, "POST", admin, n, 200)
	mailRequest(t, f.public, "GET", "/v1/updates/android", nil, 200)
	r := httptest.NewRequest("POST", "/", nil)
	for header, want := range map[string]bool{"Android/0.8.28/37": true, "Android/0.8.29/38": false, "Android/0.8.30/39": false, "iOS/0.8.28/37": false} {
		r.Header.Set("X-Sharkode-Client", header)
		if f.g.requiresUpgrade(r, false) != want || f.g.requiresUpgrade(r, true) {
			t.Fatal(header)
		}
	}
	n.Active = false
	n.Revision++
	mailRequest(t, f.admin, "POST", admin, n, 200)
	mailRequest(t, f.public, "GET", "/v1/updates/android", nil, 204)
	r.Header.Set("X-Sharkode-Client", "Android/0.8.28/37")
	if f.g.requiresUpgrade(r, false) {
		t.Fatal("withdrawn Android requirement")
	}
}
