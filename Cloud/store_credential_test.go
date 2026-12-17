package main

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

// Opt-in read-only probe. Never print signed notifications, JWTs or Apple key material.
func TestLiveAppleVerification(t *testing.T) {
	if os.Getenv("SHARKODE_PROBE_STORE") != "1" {
		t.Skip("live verification is opt-in")
	}
	for _, env := range []struct{ name, host string }{{"Sandbox", "api.storekit-sandbox.apple.com"}, {"Production", "api.storekit.apple.com"}} {
		t.Run(env.name, func(t *testing.T) {
			end := time.Now().Add(-5 * time.Second)
			body, err := appleRequest(t.Context(), "SHARKODE_STORE", "POST", "https://"+env.host+"/inApps/v1/notifications/history", fmt.Sprintf(`{"startDate":%d,"endDate":%d}`, end.Add(-5*time.Minute).UnixMilli(), end.UnixMilli()), true)
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				HasMore *bool `json:"hasMore"`
			}
			if json.Unmarshal(body, &result) != nil || result.HasMore == nil {
				t.Fatal("unexpected history response")
			}
		})
	}
}

func TestStoreSalesRequireExplicitRelease(t *testing.T) {
	for _, name := range []string{"SHARKODE_STORE_KEY", "SHARKODE_STORE_ISSUER", "SHARKODE_STORE_KID", "SHARKODE_BUNDLE"} {
		t.Setenv(name, "configured")
	}
	for _, val := range []string{"", "0", "true", "1"} {
		t.Setenv("SHARKODE_STORE_SALES_ENABLED", val)
		if !storeConfigured() || storeSalesOpen() != (val == "1") {
			t.Errorf("unexpected sales state for %q", val)
		}
	}
	t.Setenv("SHARKODE_STORE_KEY", "")
	if storeSalesOpen() {
		t.Fatal("sales without verification credentials")
	}
}

// Deliberately requests only a sandbox TEST notification. No purchase, account or entitlement is involved.
func TestLiveSandboxNotificationDelivery(t *testing.T) {
	if os.Getenv("SHARKODE_TEST_NOTIFICATION") != "1" {
		t.Skip("explicit test only")
	}
	const base = "https://api.storekit-sandbox.apple.com/inApps/v1/notifications/test"
	data, e := appleRequest(t.Context(), "SHARKODE_STORE", "POST", base, "", true)
	if e != nil {
		t.Fatal(e)
	}
	var code struct{ TestNotificationToken string }
	if json.Unmarshal(data, &code) != nil || code.TestNotificationToken == "" {
		t.Fatal("missing Apple test notification token")
	}
	for range 18 {
		time.Sleep(4 * time.Second)
		d, e := appleRequest(t.Context(), "SHARKODE_STORE", "GET", base+"/"+code.TestNotificationToken, "", true)
		if e != nil {
			t.Fatal(e)
		}
		var reply struct {
			SendAttempts []struct{ SendAttemptResult string }
		}
		if json.Unmarshal(d, &reply) != nil {
			t.Fatal("invalid Apple response")
		}
		for _, a := range reply.SendAttempts {
			if a.SendAttemptResult == "SUCCESS" {
				return
			}
			t.Log(a.SendAttemptResult)
		}
	}
	t.Fatal("Apple did not confirm notification delivery")
}
