package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"github.com/smartwalle/alipay/v3"
	"net/url"
	"sort"

	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAndroidPurchase(t *testing.T) {
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	const u = "checkout"
	if _, e = b.androidReserve(u, launchSKU); e == nil {
		t.Fatal("closed campaign")
	}
	openLaunch(t, b, time.Now().UnixMilli()-2000)
	if _, e = b.androidReserve(u, annualSKU); e == nil {
		t.Fatal("unauthorized discount")
	}
	o, e := b.androidReserve(u, launchSKU)
	if e != nil || o.Amount != "498.00" {
		t.Fatal(e)
	}
	if v, err := b.view(u); err != nil || v.PendingAndroidOrder != o.ID {
		t.Fatal("missing recoverable order", err)
	}
	if v, err := b.view("other"); err != nil || v.PendingAndroidOrder != "" {
		t.Fatal("cross-account order", err)
	}
	repeat, e := b.androidReserve(u, launchSKU)
	if e != nil || o.ID != repeat.ID {
		t.Fatal("duplicate order")
	}
	if b.lifetimeCheckout(u, launchSKU, o.Token, false) == nil {
		t.Fatal("overlapping checkout")
	}
	g := gateway{biz: b, androidPay: &androidMerchant{}}
	w := httptest.NewRecorder()
	g.androidCheckout(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"ID":"`+o.ID+`"}`)), "other", "android-query")
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
	if b.androidSettle(o.ID, "trade", "0.01", "TRADE_SUCCESS") == nil {
		t.Fatal("wrong amount")
	}
	if b.androidSettle(o.ID, "trade", o.Amount, "WAIT_BUYER_PAY") == nil {
		t.Fatal("unpaid")
	}
	var n uint64
	for i := 0; i < 2; i++ {
		if e = b.androidSettle(o.ID, "trade", o.Amount, "TRADE_SUCCESS"); e != nil {
			t.Fatal(e)
		}
		v, e := b.view(u)
		if e != nil || !v.Lifetime || v.LifetimeNumber == 0 || i == 1 && n != v.LifetimeNumber {
			t.Fatal("entitlement")
		}
		n = v.LifetimeNumber
	}
	if _, e = b.androidReserve(u, launchSKU); e == nil {
		t.Fatal("already owned")
	}
	if e = b.androidSettle(o.ID, "trade", o.Amount, "TRADE_CLOSED"); e != nil {
		t.Fatal(e)
	}
	if e = b.androidSettle(o.ID, "trade", o.Amount, "TRADE_SUCCESS"); e != nil {
		t.Fatal(e)
	}
	if v, e := b.view(u); e != nil || v.Lifetime {
		t.Fatal("replayed after close")
	}
}

func TestAndroidSignedCallback(t *testing.T) {
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	openLaunch(t, b, time.Now().UnixMilli()-2000)
	merchant, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	platform, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	key, e := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	if e != nil {
		t.Fatal(e)
	}
	m := &androidMerchant{app: "1234567890123456", seller: "2088123456789012"}
	m.client, e = alipay.New(m.app, base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(merchant)), false)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.client.LoadAliPayPublicKey(base64.StdEncoding.EncodeToString(key)); e != nil {
		t.Fatal(e)
	}
	g := gateway{biz: b, androidPay: m}
	w := httptest.NewRecorder()
	g.androidCheckout(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"SKU":"`+launchSKU+`"}`)), "buyer", "android-order")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "alipay.trade.app.pay") {
		t.Fatal(w.Code)
	}
	o, e := b.androidReserve("buyer", launchSKU)
	if e != nil {
		t.Fatal(e)
	}
	v := url.Values{"app_id": {m.app}, "seller_id": {m.seller}, "trade_no": {"123456"}, "trade_status": {"TRADE_SUCCESS"}, "total_amount": {o.Amount}, "out_trade_no": {o.ID}}
	var fields []string
	for k := range v {
		fields = append(fields, k+"="+v.Get(k))
	}
	sort.Strings(fields)
	h := sha256.Sum256([]byte(strings.Join(fields, "&")))
	signature, e := rsa.SignPKCS1v15(rand.Reader, platform, crypto.SHA256, h[:])
	if e != nil {
		t.Fatal(e)
	}
	v.Set("sign_type", "RSA2")
	v.Set("sign", base64.StdEncoding.EncodeToString(signature))
	for _, amount := range []string{"0.01", o.Amount, o.Amount} {
		v.Set("total_amount", amount)
		r := httptest.NewRequest("POST", "/v1/alipay/notify", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w = httptest.NewRecorder()
		g.androidNotify(w, r)
		view, e := b.view("buyer")
		if e != nil || (amount == o.Amount) != (w.Body.String() == "success") || view.Lifetime != (amount == o.Amount) {
			t.Fatal(w.Code, e)
		}
	}
}

func TestAndroidOperationsDisabled(t *testing.T) {
	g := gateway{androidPay: &androidMerchant{}}
	for _, role := range []string{"support", "owner"} {
		t.Setenv("SHARKODE_ALIPAY_OPERATIONS", "0")
		if role != "owner" {
			t.Setenv("SHARKODE_ALIPAY_OPERATIONS", "1")
		}
		r := httptest.NewRequest("POST", "/api/android-order", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		g.manageAndroidOrder(w, withOperator(r, operator{Role: role}))
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
}
