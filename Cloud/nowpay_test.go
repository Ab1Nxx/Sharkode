package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/smartwalle/alipay/v3"
	bolt "go.etcd.io/bbolt"
	np "pulselink/cloud/internal/nowpay"
)

type mockNow struct {
	t       *testing.T
	answers map[string]np.Decision
	buyer   string
	fail    bool
}

func (m *mockNow) Request(_ context.Context, p alipay.Param, result interface{}) error {
	if !p.NeedVerify() {
		m.t.Fatal("unsigned API")
	}
	if m.fail {
		return errors.New("invalid signature")
	}
	switch q := p.(type) {
	case np.Consult:
		if len(q.Buyer) != 64 || m.buyer != "" && m.buyer != q.Buyer {
			m.t.Fatal("unexpected buyer")
		}
		m.buyer = q.Buyer
		*result.(*np.Decision) = m.answers[q.Product]
	case np.Query:
		*result.(*np.Product) = m.answers[q.Product].Product
	default:
		m.t.Fatal("unexpected operation")
	}
	return nil
}
func required(mode, price, period string) np.Decision {
	d := np.Decision{Decision: "PURCHASE_REQUIRED", URL: "alipays://platformapi/startapp?appId=123&page=pages%2Forder"}
	d.Code = "10000"
	d.Status = "ENABLED"
	d.Mode = mode
	d.Options = []np.Option{{ID: "test", Price: price, Period: period}}
	return d
}
func TestNowPayRoundTrip(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	g.androidPay = &androidMerchant{}
	u := "qa-nowpay"
	c := credential{Salt: random(16), Hash: random(32)}
	if err := publishCredential(g.dir, u, c, false); err != nil {
		t.Fatal(err)
	}
	token := g.issue(u, c, "session", time.Hour)
	openLaunch(t, g.biz, time.Now().UnixMilli()-2000)
	mock := &mockNow{t: t, answers: map[string]np.Decision{"life": required(np.Lifetime, "498.00", "")}}
	g.now = &nowGateway{client: mock, products: map[string]string{np.Lifetime: "life"}, sales: true}
	post := func(op, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/commerce/"+op, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: HTTP %d, %s", op, w.Code, w.Body)
		}
		return w.Body.String()
	}
	if !strings.Contains(post("status", "{}", 200), `"NowPay":true`) {
		t.Fatal("no gate")
	}
	var offers nowResult
	if e := json.Unmarshal([]byte(post("nowpay", "{}", 200)), &offers); e != nil || len(offers.Options[np.Lifetime]) != 1 || offers.URL != "" {
		t.Fatal("invalid offers", offers, e)
	}
	post("android-order", `{"SKU":"org.example.communityapp.pro.lifetime.launch"}`, 409)
	post("nowpay", `{"Buy":"ONE_TIME","Options":[{"sku_id":"test","price":"1"}]}`, 409)
	buy := `{"Buy":"ONE_TIME","Options":[{"sku_id":"test","price":"498.00"}]}`
	if !strings.Contains(post("nowpay", buy, 200), "alipays://") {
		t.Fatal("checkout missing")
	}
	post("nowpay", buy, 409)
	if s := post("nowpay", "{}", 200); !strings.Contains(s, `"Pending":"ONE_TIME"`) {
		t.Fatal("not pending", s)
	}
	var pending nowResult
	if err := json.Unmarshal([]byte(post("nowpay", "{}", 200)), &pending); err != nil || pending.Resume == "" || len(pending.Options) != 1 || pending.URL != "" {
		t.Fatal("missing resumable quote", err)
	}
	again := strings.Replace(buy, `{"Buy"`, `{"Resume":"`+pending.Resume+`","Buy"`, 1)
	post("nowpay", strings.Replace(again, "498.00", "1.00", 1), 409)
	g.now.sales = false
	post("nowpay", again, 409)
	g.now.sales = true
	if !strings.Contains(post("nowpay", again, 200), "alipays://") {
		t.Fatal("missing resume link")
	}
	post("nowpay", again, 409)
	if err := json.Unmarshal([]byte(post("nowpay", "{}", 200)), &pending); err != nil {
		t.Fatal(err)
	}
	afterPayment := strings.Replace(buy, `{"Buy"`, `{"Resume":"`+pending.Resume+`","Buy"`, 1)
	v, _ := g.biz.view(u)
	if v.Lifetime || g.biz.lifetimeCheckout(u, launchSKU, v.AppAccountToken, false) == nil {
		t.Fatal("unverified grant or concurrent Apple checkout")
	}
	d := mock.answers["life"]
	d.Decision = "ALLOW"
	mock.answers["life"] = d
	post("nowpay", afterPayment, 409)
	post("nowpay", "{}", 200)
	v, _ = g.biz.view(u)
	if !v.Lifetime || v.LifetimeNumber == 0 {
		t.Fatal("no grant")
	}
	mock.fail = true
	post("nowpay", "{}", 502)
	if current, _ := g.biz.view(u); current.LifetimeNumber != v.LifetimeNumber {
		t.Fatal("lost grant on outage")
	}
	mock.fail = false
	d.Decision = "DENY"
	mock.answers["life"] = d
	post("nowpay", "{}", 200)
	if current, _ := g.biz.view(u); current.Lifetime {
		t.Fatal("revocation ignored")
	}
	if err := g.biz.db.Update(func(tx *bolt.Tx) error {
		acct, e := person(tx, u)
		if e != nil {
			return e
		}
		acct.GiftPermanent = true
		return save(tx, "accounts", u, acct)
	}); err != nil {
		t.Fatal(err)
	}
	post("nowpay", "{}", 200)
	if current, _ := g.biz.view(u); !current.Lifetime {
		t.Fatal("gift removed")
	}
}
func TestNowDuration(t *testing.T) {
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	u := "term"
	b.view(u)
	fen := chinaPrices(time.Now())[memberSKU]
	d := required(np.Duration, fmt.Sprintf("%d.%02d", fen/100, fen%100), "MONTH")
	mock := &mockNow{t: t, answers: map[string]np.Decision{"term": d}}
	g := gateway{biz: b, now: &nowGateway{client: mock, products: map[string]string{np.Duration: "term"}, sales: true}}
	sync := func() nowResult {
		t.Helper()
		r, e := g.syncNow(context.Background(), u, "", nil, false)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	if len(sync().Options[np.Duration]) != 1 {
		t.Fatal("term missing")
	}
	if _, err := g.syncNow(context.Background(), u, np.Duration, d.Options, false); err != nil {
		t.Fatal(err)
	}
	token := sync().Resume
	if token == "" {
		t.Fatal("no duration retry")
	}
	if _, err := g.checkoutNow(context.Background(), u, np.Duration, d.Options, false, token); err != nil {
		t.Fatal(err)
	}
	d.Status = "DISABLED"
	mock.answers["term"] = d
	if len(sync().Options) > 0 {
		t.Fatal("disabled")
	}
	now := time.Now().In(time.FixedZone("CST", 28800))
	end := now.AddDate(0, 1, 0)
	d.Decision = "ALLOW"
	d.From = now.Add(-time.Minute).Format(time.DateTime)
	d.Until = end.Format(time.DateTime)
	mock.answers["term"] = d
	g.now.sales = false
	sync()
	if v, _ := b.view(u); v.Until != end.Unix() || v.Lifetime {
		t.Fatal("wrong term", v.Until)
	}
	if _, _, e := d.Entitlement(np.Duration, end); e == nil {
		t.Fatal("end must be exclusive")
	}
	if _, _, e := d.Entitlement(np.Lifetime, now); e == nil {
		t.Fatal("term escalated to lifetime")
	}
	d.Decision = "DENY"
	mock.answers["term"] = d
	sync()
	if v, _ := b.view(u); v.Until != 0 {
		t.Fatal("term not revoked")
	}
}

func TestNowConfigAndTierGuard(t *testing.T) {
	for _, k := range []string{"SHARKODE_NOWPAY_LIFETIME", "SHARKODE_NOWPAY_DURATION", "SHARKODE_NOWPAY_SALES"} {
		t.Setenv(k, "")
	}
	if n, e := configureNow(nil); n != nil || e != nil {
		t.Fatal("legacy configuration changed")
	}
	t.Setenv("SHARKODE_NOWPAY_SALES", "1")
	if _, e := configureNow(nil); e == nil {
		t.Fatal("missing product accepted")
	}
	m := &androidMerchant{client: &alipay.Client{}}
	t.Setenv("SHARKODE_NOWPAY_LIFETIME", "qa")
	t.Setenv("SHARKODE_NOWPAY_DURATION", "qa")
	if _, e := configureNow(m); e == nil {
		t.Fatal("same product for two modes")
	}
	t.Setenv("SHARKODE_NOWPAY_DURATION", "")
	n, e := configureNow(m)
	if e != nil || !n.sales {
		t.Fatal("single product", e)
	}
	opts := []np.Option{{ID: "one", Price: "468.00"}}
	if nowOffer(np.Lifetime, opts, launchSKU) || !nowOffer(np.Lifetime, opts, loyaltySKU) {
		t.Fatal("wrong discount eligibility")
	}
	if nowOffer(np.Lifetime, append(opts, np.Option{ID: "two", Price: "498.00"}), launchSKU) {
		t.Fatal("mixed tiers")
	}
}
func TestNowPendingTimeout(t *testing.T) {
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	u := "timeout"
	b.view(u)
	openLaunch(t, b, time.Now().UnixMilli()-2000)
	d := required(np.Lifetime, "498.00", "")
	mock := &mockNow{t: t, answers: map[string]np.Decision{"life": d}}
	g := gateway{biz: b, now: &nowGateway{client: mock, products: map[string]string{np.Lifetime: "life"}, sales: true}}
	if _, e := g.syncNow(context.Background(), u, np.Lifetime, d.Options, false); e != nil {
		t.Fatal(e)
	}
	pending, err := g.syncNow(context.Background(), u, "", nil, false)
	if err != nil || pending.Resume == "" {
		t.Fatal("missing pending", err)
	}
	if e := b.db.Update(func(tx *bolt.Tx) error {
		c, e := person(tx, u)
		if e != nil {
			return e
		}
		c.NowHold = time.Now().Unix() - 1
		return save(tx, "accounts", u, c)
	}); e != nil {
		t.Fatal(e)
	}
	if r, err := g.checkoutNow(context.Background(), u, np.Lifetime, d.Options, false, pending.Resume); err != errDenied || r.URL != "" {
		t.Fatal("expired retry started a new purchase")
	}
	out, e := g.syncNow(context.Background(), u, "", nil, false)
	if e != nil || out.Pending != "" || len(out.Options) != 1 {
		t.Fatal("canceled checkout did not recover", e)
	}
	if v, _ := b.view(u); v.Lifetime {
		t.Fatal("timeout granted access")
	}
}

func TestVibeAndroidCatalogue(t *testing.T) {
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	u := "catalog"
	before, e := b.view(u)
	if e != nil || before.LifetimeProduct != "" {
		t.Fatal("Apple sale must start closed")
	}
	life := required(np.Lifetime, "798.00", "")
	life.Options[0].ID = "S0000000000000003"
	term := required(np.Duration, "18.00", "MONTH")
	term.Options = []np.Option{{ID: "S0000000000000006", Price: "168.00", Period: "YEAR"}, {ID: "S0000000000000004", Price: "18.00", Period: "MONTH"}, {ID: "S0000000000000005", Price: "48.00", Period: "QUARTER"}}
	mock := &mockNow{t: t, answers: map[string]np.Decision{vibeLifetimeID: life, vibeDurationID: term}}
	g := gateway{biz: b, now: &nowGateway{client: mock, products: map[string]string{np.Lifetime: vibeLifetimeID, np.Duration: vibeDurationID}, sales: true}}
	sync := func() nowResult {
		t.Helper()
		r, e := g.syncNow(context.Background(), u, "", nil, false)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	r := sync()
	if len(r.Options[np.Duration]) != 3 || len(r.Options[np.Lifetime]) != 1 {
		t.Fatal(r)
	}
	if v, _ := b.view(u); v.LifetimeProduct != "" || v.Until != 0 {
		t.Fatal("unexpected grant or Apple sale")
	}
	toggle := func(hidden bool, rev, want int) {
		w := httptest.NewRecorder()
		g.lifetimeSaleAdmin(w, httptest.NewRequest("POST", "/api/android-lifetime", strings.NewReader(fmt.Sprintf(`{"Hidden":%t,"Revision":%d}`, hidden, rev))))
		if w.Code != want {
			t.Fatal(w.Code)
		}
	}
	toggle(true, 0, 204)
	toggle(false, 0, 409)
	if current := sync(); len(current.Options[np.Lifetime]) != 0 || len(current.Options[np.Duration]) != 3 {
		t.Fatal(current)
	}
	if stale, err := g.syncNow(context.Background(), u, np.Lifetime, r.Options[np.Lifetime], false); err != errDenied || stale.URL != "" {
		t.Fatal(stale, err)
	}
	toggle(false, 1, 204)
	if len(sync().Options[np.Lifetime]) != 1 {
		t.Fatal("missing restored offer")
	}
	if approvedVibeOptions(vibeDurationID, np.Lifetime, life.Options) || approvedVibeOptions(vibeLifetimeID, np.Duration, term.Options) {
		t.Fatal("swapped products")
	}
	if _, err := g.syncNow(context.Background(), u, np.Lifetime, life.Options, false); err != nil {
		t.Fatal(err)
	}
	first := sync()
	if first.Resume == "" || len(first.Options) != 1 || len(first.Options[np.Duration]) != 0 {
		t.Fatal("inconsistent pending product")
	}
	hold := func() int64 {
		var c customer
		if err := b.db.View(func(tx *bolt.Tx) error { return load(tx, "accounts", u, &c) }); err != nil {
			t.Fatal(err)
		}
		return c.NowHold
	}
	original := hold()
	if result, err := g.checkoutNow(context.Background(), u, np.Duration, term.Options, false, first.Resume); err != errDenied || result.URL != "" {
		t.Fatal("cross product resume")
	}
	toggle(true, 2, 204)
	if hidden := sync(); hidden.Resume != "" || len(hidden.Options) != 0 {
		t.Fatal("hidden product resumed")
	}
	if result, err := g.checkoutNow(context.Background(), u, np.Lifetime, life.Options, false, first.Resume); err != errDenied || result.URL != "" {
		t.Fatal("hidden checkout")
	}
	toggle(false, 3, 204)
	if result, err := g.checkoutNow(context.Background(), u, np.Lifetime, life.Options, false, first.Resume); err != nil || result.URL == "" || hold() != original {
		t.Fatal("resume failed or extended hold", err)
	}
	life.Options[0].Price = "498.00"
	term.Options[1].ID = "substituted"
	if len(sync().Options) != 0 {
		t.Fatal("unapproved price or SKU")
	}
}
