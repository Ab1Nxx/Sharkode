package main

import (
	"encoding/json"
	"errors"
	bolt "go.etcd.io/bbolt"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func openLaunch(t *testing.T, b *business, cut int64) {
	t.Helper()
	if err := b.db.Update(func(tx *bolt.Tx) error {
		return save(tx, "settings", "permanent.v2", permanentCampaign{Enabled: true, Start: cut / 1000})
	}); err != nil {
		t.Fatal(err)
	}
}
func TestLifetimeEligibility(t *testing.T) {
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	const date = "2026-01-01T00:00:00+08:00"
	start, _ := time.Parse(time.RFC3339, date)
	cut := start.UnixMilli()

	v, _ := b.view("off")
	if v.LifetimeProduct != "" || b.lifetimeCheckout("off", launchSKU, v.AppAccountToken, false) == nil {
		t.Fatal("closed")
	}
	openLaunch(t, b, cut)
	for i, x := range []struct {
		sku       string
		price, at int64
		refund    bool
		want      string
	}{
		{memberSKU, 9800, cut - 1, false, loyaltySKU}, {quarterlySKU, 26800, cut - 1, false, loyaltySKU}, {yearlySKU, 88800, cut - 1, false, annualSKU},
		{memberSKU, 9800, cut, false, launchSKU}, {yearlySKU, 88800, cut + 1, false, launchSKU}, {yearlySKU, 0, cut - 1, false, launchSKU}, {memberSKU, 900, cut - 1, true, launchSKU}, {yearlySKU, 88800, 0, false, launchSKU},
	} {
		u := strconv.Itoa(i)
		a, _ := b.view(u)
		row := appleTx{TransactionID: u, OriginalTransactionID: u, ProductID: x.sku, Price: &x.price, PurchaseDate: x.at, ExpiresDate: cut, SignedDate: cut + 100, AppAccountToken: a.AppAccountToken, Currency: "USD"}
		if x.refund {
			row.RevocationDate = cut
		}
		if e = b.apply(u, row, false); e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			if e = b.db.Update(func(tx *bolt.Tx) error {
				if err := setAppleSale(tx, true, 0, "test"); err != nil {
					return err
				}
				return setAppleSale(tx, false, 1, "test")
			}); e != nil {
				t.Fatal(e)
			}
		}
		a, e = b.view(u)
		if e != nil || a.LifetimeProduct != x.want {
			t.Fatalf("%d got %v %v", i, a, e)
		}
		if x.want != annualSKU && !errors.Is(b.lifetimeCheckout(u, annualSKU, a.AppAccountToken, false), errDenied) {
			t.Fatal("unauthorized upgrade")
		}
	}
	u := "0"
	a, _ := b.view(u)
	price := int64(100)
	if e = b.apply(u, appleTx{TransactionID: "12345", OriginalTransactionID: "12345", ProductID: yearlySKU, Price: &price, PurchaseDate: cut - 10, ExpiresDate: time.Now().Add(time.Hour).UnixMilli(), SignedDate: cut + 10, AppAccountToken: a.AppAccountToken}, false); e != nil {
		t.Fatal(e)
	}
	a, _ = b.view(u)
	if a.LifetimeProduct != annualSKU {
		t.Fatal("lowest price")
	}
	buy := appleTx{TransactionID: "999", OriginalTransactionID: "999", ProductID: annualSKU, PurchaseDate: time.Now().UnixMilli(), SignedDate: time.Now().UnixMilli(), AppAccountToken: a.AppAccountToken}
	if b.apply(u, buy, true) == nil {
		t.Fatal("no checkout")
	}
	if e = b.lifetimeCheckout(u, annualSKU, a.AppAccountToken, false); e != nil {
		t.Fatal(e)
	}
	if e = b.apply("", buy, false); e != nil {
		t.Fatal(e)
	}
	if b.apply(u, buy, true) != nil || b.apply("other", buy, true) == nil {
		t.Fatal("replay")
	}
	a, _ = b.view(u)
	if !a.Lifetime || a.LifetimeNumber != 1 || a.Until != lifetimeUntil || len(a.Products) > 0 || a.LifetimeProduct != "" {
		t.Fatal(a)
	}
	buy.SignedDate++
	buy.RevocationDate = buy.SignedDate
	if e = b.apply("", buy, false); e != nil {
		t.Fatal(e)
	}
	a, _ = b.view(u)
	if a.Lifetime || a.Until <= time.Now().Unix() || a.Until == lifetimeUntil {
		t.Fatal("refund lost original subscription", a)
	}
}
func TestLifetimeUnlimited(t *testing.T) {
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	openLaunch(t, b, time.Now().UnixMilli()-1000)
	var wg sync.WaitGroup
	var accepted atomic.Int32
	for i := 0; i < 104; i++ {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			a, _ := b.view(u)
			if b.lifetimeCheckout(u, launchSKU, a.AppAccountToken, false) == nil {
				accepted.Add(1)
			}
		}(strconv.Itoa(i))
	}
	wg.Wait()
	next, _ := b.view("next")
	if accepted.Load() != 104 || next.LifetimeProduct != launchSKU {
		t.Fatal(accepted.Load(), next)
	}
	for i := 0; i < 104; i++ {
		u := strconv.Itoa(i)
		a, _ := b.view(u)
		if a.LifetimeProduct == launchSKU {
			if e = b.lifetimeCheckout(u, launchSKU, a.AppAccountToken, true); e != nil {
				t.Fatal(e)
			}
			break
		}
	}
	if e = b.lifetimeCheckout("next", launchSKU, next.AppAccountToken, false); e != nil {
		t.Fatal(e)
	}
}
func TestLifetimeAPI(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	for _, v := range []string{"SHARKODE_STORE_KEY", "SHARKODE_STORE_ISSUER", "SHARKODE_STORE_KID", "SHARKODE_BUNDLE", "SHARKODE_STORE_SALES_ENABLED"} {
		t.Setenv(v, "1")
	}
	openLaunch(t, g.biz, time.Now().UnixMilli()-1000)
	u := "qa"
	c := credential{Salt: random(16), Hash: random(32)}
	if e := publishCredential(g.dir, u, c, false); e != nil {
		t.Fatal(e)
	}
	token := g.issue(u, c, "test", time.Hour)
	post := func(path, body string, want int) string {
		r := httptest.NewRequest("POST", "/v1/commerce/"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s got %d", path, w.Code)
		}
		return w.Body.String()
	}
	var v accountView
	if e := json.Unmarshal([]byte(post("status", "", 200)), &v); e != nil {
		t.Fatal(e)
	}
	post("lifetime-checkout", "{}", 409)
	post("lifetime-checkout", `{"SKU":"`+v.LifetimeProduct+`","Token":"`+v.AppAccountToken+`"}`, 200)
}

func TestAppleManualSaleReplacesLegacySchedule(t *testing.T) {
	now := time.Now().Unix()
	for _, tc := range []struct {
		name   string
		old    permanentCampaign
		hidden bool
		want   string
	}{
		{"pending", permanentCampaign{Enabled: true, Start: now + 1000, End: now + 2000}, true, launchSKU},
		{"expired", permanentCampaign{Enabled: true, Start: now - 1000, End: now - 500}, true, launchSKU},
		{"auto", permanentCampaign{Enabled: true, Start: now - 1000, End: now - 500, AutoRegular: true}, false, lifetimeSKU},
		{"regular", permanentCampaign{Regular: true}, true, lifetimeSKU},
		{"live", permanentCampaign{Enabled: true, Start: now - 100, End: now + 1000, AutoRegular: true}, false, launchSKU},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := mailSetup(t)
			b := f.g.biz
			if err := b.db.Update(func(tx *bolt.Tx) error {
				if err := save(tx, "settings", androidSaleKey, androidSale{Hidden: true, Revision: 4}); err != nil {
					return err
				}
				return save(tx, "settings", "permanent.v2", tc.old)
			}); err != nil {
				t.Fatal(err)
			}
			var cfg struct{ AppleSale, AndroidSale androidSale }
			if err := json.Unmarshal([]byte(mailRequest(t, f.admin, "GET", "/api/configuration", nil, 200)), &cfg); err != nil || cfg.AppleSale.Hidden != tc.hidden {
				t.Fatal(cfg, err)
			}
			if !tc.hidden {
				mailRequest(t, f.admin, "POST", "/api/apple-lifetime", androidSale{Hidden: true}, 204)
				cfg.AppleSale.Revision++
			}
			mailRequest(t, f.admin, "POST", "/api/apple-lifetime", androidSale{Revision: cfg.AppleSale.Revision}, 204)
			v, err := b.view("buyer")
			if err != nil || v.LifetimeProduct != tc.want || v.LifetimeEnd != 0 {
				t.Fatal(v, err)
			}
			if err := json.Unmarshal([]byte(mailRequest(t, f.admin, "GET", "/api/configuration", nil, 200)), &cfg); err != nil || cfg.AppleSale.Hidden || !cfg.AndroidSale.Hidden || cfg.AndroidSale.Revision != 4 {
				t.Fatal(cfg, err)
			}
		})
	}
}
