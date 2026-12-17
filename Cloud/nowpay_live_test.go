package main

import (
	"context"
	"os"
	np "pulselink/cloud/internal/nowpay"
	"testing"
)

// Explicit read-only merchant check. Uses a fresh local test account, never a production user.
func TestNowLiveConsult(t *testing.T) {
	if os.Getenv("SHARKODE_NOWPAY_LIVE_TEST") != "1" {
		t.Skip("requires explicit merchant QA environment")
	}
	m, e := loadMerchant()
	if e != nil || m == nil {
		t.Fatal("merchant unavailable")
	}
	n, e := configureNow(m)
	if e != nil || n == nil {
		t.Fatal("missing product mapping")
	}
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	const user = "nowpay-integration-test"
	v, e := b.view(user)
	if e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{np.Duration, np.Lifetime} {
		id := n.products[mode]
		if id == "" {
			continue
		}
		var d np.Decision
		if e := n.client.Request(context.Background(), np.Consult{Product: id, Buyer: fingerprint("sharkode/nowpay/" + v.AppAccountToken)}, &d); e != nil {
			t.Fatal("consult verification failed")
		}
		t.Log(mode, d.Code, d.SubCode, d.Status, d.Decision, "linkOK", d.LinkOK(), "options", len(d.Options))
		if d.Decision != "PURCHASE_REQUIRED" || !d.LinkOK() {
			t.Fail()
		}
	}
	g := gateway{now: n, biz: b}
	out, e := g.syncNow(context.Background(), user, "", nil, false)
	t.Log("eligible plans", len(out.Options[np.Duration]), len(out.Options[np.Lifetime]), "error", e)
	if e != nil || out.URL != "" || n.sales && ((n.products[np.Duration] == vibeDurationID && len(out.Options[np.Duration]) != 3) || (n.products[np.Lifetime] == vibeLifetimeID && len(out.Options[np.Lifetime]) != 1)) {
		t.Fail()
	}
}
