package main

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStoreSandboxesNeverGrantLiveEntitlements(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	g.sandboxBiz = b
	for _, v := range []string{"SHARKODE_STORE_KEY", "SHARKODE_STORE_ISSUER", "SHARKODE_STORE_KID", "SHARKODE_BUNDLE"} {
		t.Setenv(v, "fixture")
	}
	t.Setenv("SHARKODE_STORE_SALES_ENABLED", "0")
	u := "qa"
	c := credential{Salt: random(16), Hash: random(32)}
	if e := publishCredential(g.dir, u, c, false); e != nil {
		t.Fatal(e)
	}
	token := g.issue(u, c, "test", time.Hour)
	post := func(path, token string, code int) accountView {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/"+path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s got %d", path, w.Code)
		}
		var v accountView
		if code == 200 {
			if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
				t.Fatal(e)
			}
		}
		return v
	}
	sb := post("commerce/sandbox-status", token, 200)
	prod := post("commerce/status", token, 200)
	if !sb.StoreReady || prod.StoreReady || sb.AppAccountToken == prod.AppAccountToken {
		t.Fatal("store configuration leaked")
	}
	for _, sku := range []string{launchSKU, loyaltySKU, annualSKU, lifetimeSKU} {
		if !slices.Contains(sb.Products, sku) || slices.Contains(prod.Products, sku) {
			t.Fatal("wrong catalog")
		}
		for _, cancel := range []bool{false, true} {
			raw, _ := json.Marshal(map[string]any{"SKU": sku, "Token": sb.AppAccountToken, "Cancel": cancel})
			r := httptest.NewRequest("POST", "/v1/commerce/sandbox-lifetime-checkout", strings.NewReader(string(raw)))
			r.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			f.public.ServeHTTP(w, r)
			if w.Code != 200 {
				t.Fatalf("sandbox %s: %d", sku, w.Code)
			}
		}
		if g.biz.lifetimeCheckout(u, sku, prod.AppAccountToken, false) == nil {
			t.Fatal("live checkout while closed")
		}
	}
	tx := appleTx{TransactionID: "123", OriginalTransactionID: "123", ProductID: memberSKU, SignedDate: time.Now().UnixMilli(), ExpiresDate: time.Now().Add(time.Hour).UnixMilli(), AppAccountToken: sb.AppAccountToken}
	if e := b.apply(u, tx, true); e != nil {
		t.Fatal(e)
	}
	if post("commerce/sandbox-status", token, 200).Until <= 0 || post("commerce/status", token, 200).Until != 0 {
		t.Fatal("sandbox entitlement leaked")
	}
	post("commerce/sandbox-status", "", 401)
	post("commerce/sandbox-verify", token, 400)
	// A development phone must honor a live gift without offering StoreKit products.
	for _, action := range []string{"giftPermanent", "removePermanentGift"} {
		mailRequest(t, f.admin, "POST", "/api/customer", map[string]string{"User": u, "Action": action}, 204)
		live := post("commerce/status", token, 200)
		dev := post("commerce/sandbox-status", token, 200)
		if action == "giftPermanent" {
			if !live.Lifetime || !dev.Lifetime || live.LifetimeNumber == 0 || dev.LifetimeNumber != live.LifetimeNumber ||
				dev.Until != lifetimeUntil || len(dev.Products) != 0 || len(live.Products) != 0 {
				t.Fatal("gift must override both catalogs")
			}
		} else if live.Lifetime || dev.Lifetime || live.Until != 0 || dev.Until <= 0 || !slices.Contains(dev.Products, memberSKU) {
			t.Fatal("revocation must preserve only the sandbox subscription")
		}
	}
}
