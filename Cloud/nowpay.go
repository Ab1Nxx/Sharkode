package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/smartwalle/alipay/v3"
	bolt "go.etcd.io/bbolt"
	np "pulselink/cloud/internal/nowpay"
)

type nowClient interface {
	Request(context.Context, alipay.Param, interface{}) error
}
type nowGateway struct {
	client   nowClient
	products map[string]string
	sales    bool
	busy     sync.Map
}

func configureNow(m *androidMerchant) (*nowGateway, error) {
	life, term := strings.TrimSpace(os.Getenv("SHARKODE_NOWPAY_LIFETIME")), strings.TrimSpace(os.Getenv("SHARKODE_NOWPAY_DURATION"))
	sales := os.Getenv("SHARKODE_NOWPAY_SALES") == "1"
	if life == "" && term == "" && !sales {
		return nil, nil
	}
	if life == vibeDurationID || term == vibeLifetimeID || m == nil || m.client == nil || life == term || len(life) > 128 || len(term) > 128 {
		return nil, errors.New("invalid NowPay merchant or product configuration")
	}
	return &nowGateway{client: m.client, products: map[string]string{np.Lifetime: life, np.Duration: term}, sales: sales}, nil
}

type nowResult struct {
	Options map[string][]np.Option
	Pending string
	Resume  string `json:",omitempty"`
	URL     string `json:",omitempty"`
}

func nowPrice(s string, fen int) bool {
	return fen > 0 && (s == fmt.Sprintf("%d.%02d", fen/100, fen%100) || s == strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%02d", fen/100, fen%100), "0"), "."))
}

// The hosted page can present every option. Never expose a lower, unauthorized tier.
func nowOffer(mode string, options []np.Option, sku string) bool {
	prices := chinaPrices(time.Now())
	if mode == np.Lifetime {
		return len(options) == 1 && options[0].Period == "" && nowPrice(options[0].Price, prices[sku])
	}
	if mode != np.Duration || len(options) == 0 {
		return false
	}
	periods := map[string]string{"MONTH": memberSKU, "QUARTER": quarterlySKU, "YEAR": yearlySKU}
	for _, o := range options {
		if !nowPrice(o.Price, prices[periods[o.Period]]) {
			return false
		}
		delete(periods, o.Period)
	}
	return true
}
func (g *gateway) nowPayAPI(w http.ResponseWriter, r *http.Request, u string) {
	w.Header().Set("Cache-Control", "private, no-store")
	if g.now == nil {
		w.WriteHeader(503)
		return
	}
	var q struct {
		Buy     string
		Resume  string
		Options []np.Option
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || q.Buy != "" && g.now.products[q.Buy] == "" || q.Resume != "" && q.Buy == "" {
		w.WriteHeader(400)
		return
	}
	if !g.publicBudget(r, "nowpay", 90, time.Minute) {
		w.WriteHeader(429)
		return
	}
	result, e := g.checkoutNow(r.Context(), u, q.Buy, q.Options, false, q.Resume)
	if e != nil {
		if errors.Is(e, errDenied) {
			w.WriteHeader(409)
		} else {
			w.WriteHeader(502)
		}
		return
	}
	respond(w, result)
}

func (g *gateway) syncNow(parent context.Context, u, buy string, expected []np.Option, background bool) (nowResult, error) {
	return g.checkoutNow(parent, u, buy, expected, background, "")
}

func (g *gateway) checkoutNow(parent context.Context, u, buy string, expected []np.Option, background bool, resume string) (nowResult, error) {
	n := g.now
	out := nowResult{Options: map[string][]np.Option{}}
	if _, busy := n.busy.LoadOrStore(u, true); busy {
		return out, errDenied
	}
	defer n.busy.Delete(u)
	ctx, cancel := context.WithTimeout(parent, 14*time.Second)
	defer cancel()
	var prior customer
	e := g.biz.db.View(func(t *bolt.Tx) error { return load(t, "accounts", u, &prior) })
	if e != nil || prior.Disabled || prior.BenefitsPaused || prior.Token == "" {
		return out, errDenied
	}
	buyer := fingerprint("sharkode/nowpay/" + prior.Token)
	decisions := map[string]np.Decision{}
	var checkErr error
	for _, mode := range []string{np.Lifetime, np.Duration} {
		id := n.products[mode]
		if id == "" {
			continue
		}
		var d np.Decision
		if err := n.client.Request(ctx, np.Consult{Product: id, Buyer: buyer}, &d); err != nil {
			checkErr = err
			continue
		}
		allowed, _, err := d.Entitlement(mode, time.Now())
		if err != nil {
			checkErr = err
			continue
		}
		// Consult may omit billing_mode. Cross-check against the configured product
		// before granting, even if sales are currently disabled.
		quote := !background && n.sales && d.LinkOK() && (buy == "" || buy == mode)
		if allowed || quote {
			var product np.Product
			if err := n.client.Request(ctx, np.Query{Product: id}, &product); err != nil {
				checkErr = err
				continue
			}
			if product.Code != "10000" || product.Mode != mode {
				checkErr = np.Invalid
				continue
			}
			if quote && product.Check(mode) == nil && sameNowOptions(product.Options, d.Options) {
				out.Options[mode] = product.Options
			}
		}
		decisions[mode] = d
	}
	if checkErr != nil {
		if len(decisions) == 0 {
			return out, checkErr
		}
		// Recover independently verified purchases but do not sell on partial data.
		clear(out.Options)
	}
	// Re-read the account in the write transaction. A concurrent gift, Apple purchase,
	// account deletion or policy change must not be overwritten by a slow response.
	e = g.biz.db.Update(func(t *bolt.Tx) error {
		var c customer
		if err := load(t, "accounts", u, &c); err != nil {
			return err
		}
		if c.Token != prior.Token || c.Disabled || c.BenefitsPaused {
			return errDenied
		}
		now := time.Now()
		for mode, d := range decisions {
			allowed, end, err := d.Entitlement(mode, now)
			if err != nil {
				return err
			}
			if mode == np.Lifetime {
				if allowed || c.NowLifetime {
					if err := recordEntitlement(t, u, c, true, 0, now.Unix(), allowed, nil); err != nil {
						return err
					}
				}
				c.NowLifetime = allowed
				if allowed {
					if err = c.number(t); err != nil {
						return err
					}
				}
			} else {
				base := max(c.GrantUntil, c.SubscriptionUntil, c.NowUntil)
				if allowed {
					if err := recordEntitlement(t, u, c, false, end, now.Unix(), true, &d); err != nil {
						return err
					}
				} else if c.NowUntil > 0 {
					if err := recordEntitlement(t, u, c, false, c.NowUntil, now.Unix(), false, nil); err != nil {
						return err
					}
				}
				c.NowUntil = end
				c.shiftBonus(base, now.Unix())
			}
			if c.NowPending == mode && (allowed || d.Decision == "DENY") {
				c.NowHold = 0
				c.NowPending = ""
			}
		}
		if c.NowHold <= now.Unix() && checkErr == nil {
			c.NowPending = ""
			c.NowHold = 0
		}
		if checkErr == nil {
			c.NowChecked = now.Unix()
		}
		if c.NowPending == "" {
			c.NowResume = ""
			c.NowProduct = ""
		}
		out.Pending = c.NowPending
		// Keep entitlement checks and settlement active while sales are hidden.
		var sale androidSale
		if err := load(t, "settings", androidSaleKey, &sale); err != nil {
			return err
		}
		if sale.Hidden {
			delete(out.Options, np.Lifetime)
		}
		for mode, opts := range out.Options {
			id := n.products[mode]
			dedicated := id == vibeDurationID || id == vibeLifetimeID
			sku := ""
			if !dedicated && mode == np.Lifetime {
				var err error
				sku, err = lifetimeChoice(t, u, c)
				if err != nil {
					return err
				}
			}
			var apple lifetimeOrder
			if err := load(t, "lifetime-orders", u, &apple); err != nil {
				return err
			}
			blocked := c.permanent() || mode == np.Duration && c.expiry() > now.Unix() || activeAndroid(t, c.Token) ||
				apple.SKU != "" && !apple.Settled && now.UnixMilli()-apple.Reserved < 900000
			approved := approvedVibeOptions(id, mode, opts)
			if !dedicated {
				approved = nowOffer(mode, opts, sku)
			}
			if blocked || !approved || c.NowHold > 0 && (mode != c.NowPending || c.NowProduct != "" && c.NowProduct != id) {
				delete(out.Options, mode)
				continue
			}
			// A fresh consult and a fully verified quote are required even on return.
			// Never persist purchase_url. Bind retries to this account and product.
			if c.NowHold > 0 {
				if c.NowResume == "" {
					c.NowResume = fmt.Sprintf("%x", random(16))
					c.NowProduct = id
				}
				out.Resume = c.NowResume
			}
		}
		fresh := resume == "" && c.NowHold == 0
		retry := resume != "" && resume == out.Resume && buy == c.NowPending && c.NowHold > now.Unix()
		if buy != "" && (fresh || retry) && sameNowOptions(out.Options[buy], expected) {
			out.URL = decisions[buy].URL
			if fresh {
				c.NowHold = now.Add(15 * time.Minute).Unix()
			}
			c.NowPending = buy
			c.NowProduct = n.products[buy]
			// Consume the retry token even if the client loses the response.
			c.NowResume = fmt.Sprintf("%x", random(16))
			out.Resume = ""
			out.Pending = buy
		}
		return save(t, "accounts", u, c)
	})
	if e == nil && buy != "" && out.URL == "" {
		e = errDenied
	}
	return out, e
}
func sameNowOptions(a, b []np.Option) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	seen := map[string]np.Option{}
	for _, o := range a {
		seen[o.ID] = o
	}
	for _, o := range b {
		if v, ok := seen[o.ID]; !ok || v != o {
			return false
		}
		delete(seen, o.ID)
	}
	return len(seen) == 0
}

// Reconcile interrupted purchases and revocations without requiring the app to stay open.
func (g *gateway) refreshNow(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	firstPass := true
	for {
		var users []string
		now := time.Now().Unix()
		err := g.biz.db.View(func(t *bolt.Tx) error {
			return bucket(t, "accounts").ForEach(func(k, v []byte) error {
				var c customer
				if json.Unmarshal(v, &c) == nil && !c.Disabled && !c.BenefitsPaused && (c.NowPending != "" || (c.NowLifetime || c.NowUntil > now) && (now-c.NowChecked >= 3600 || firstPass && c.NowUntil > now)) {
					users = append(users, string(k))
				}
				return nil
			})
		})
		if err == nil {
			firstPass = false
			for _, u := range users {
				if ctx.Err() != nil {
					return
				}
				_, _ = g.syncNow(ctx, u, "", nil, true)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
