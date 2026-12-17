package main

import (
	"encoding/json"
	"time"

	bolt "go.etcd.io/bbolt"
)

const (
	lifetimeSKU         = "org.example.communityapp.pro.lifetime"
	launchSKU           = lifetimeSKU + ".launch"
	loyaltySKU          = lifetimeSKU + ".returning"
	annualSKU           = lifetimeSKU + ".annual"
	lifetimeUntil int64 = 253402300799 // compatibility with clients expecting an expiry
)

func lifetimeProduct(id string) bool {
	return id == lifetimeSKU || id == launchSKU || id == loyaltySKU || id == annualSKU
}
func storeProduct(id string) bool { return subscriptionSKU(id) || lifetimeProduct(id) }

type lifetimeOrder struct {
	SKU      string
	Reserved int64
	Settled  bool
}

func campaignStart(t *bolt.Tx) (int64, error) {
	a, e := getCampaign(t)
	if e != nil || !a.live(time.Now().Unix()) {
		return 0, e
	}
	var cut int64
	if e = load(t, "settings", "lifetime.start.v1", &cut); e != nil {
		return 0, e
	}
	if cut == 0 {
		cut = a.Start * 1000
		if e = save(t, "settings", "lifetime.start.v1", cut); e != nil {
			return 0, e
		}
	}
	return cut, nil
}

func lifetimeChoice(t *bolt.Tx, u string, c customer) (string, error) {
	if c.Disabled || c.BenefitsPaused || c.permanent() {
		return "", nil
	}
	cutoff, err := campaignStart(t)
	if err != nil || cutoff == 0 {
		return "", err
	}
	a, err := getCampaign(t)
	if err != nil {
		return "", err
	}
	if a.Regular || a.afterLaunch(time.Now().Unix()) {
		return lifetimeSKU, nil
	}
	var choice string
	err = bucket(t, "transactions").ForEach(func(_, raw []byte) error {
		var s sale
		if e := json.Unmarshal(raw, &s); e != nil {
			return e
		}
		if s.Owner != u || s.Revoked || s.Price == nil || *s.Price <= 0 || s.Purchased <= 0 || s.Purchased >= cutoff || !subscriptionSKU(s.SKU) {
			return nil
		}
		if s.SKU == yearlySKU {
			choice = annualSKU
		} else if choice == "" {
			choice = loyaltySKU
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if choice != "" {
		return choice, nil
	}
	return launchSKU, nil
}

// Existing Apple authorizations can settle even after the campaign closes.
func (b *business) lifetimeCheckout(u, sku, token string, cancel bool) error {
	return b.reserveLifetime(u, sku, token, cancel, false)
}

func (b *business) reserveLifetime(u, sku, token string, cancel, sandbox bool) error {
	return b.db.Update(func(t *bolt.Tx) error {
		c, e := person(t, u)
		if e != nil {
			return e
		}
		if !lifetimeProduct(sku) || token != c.Token {
			return errDenied
		}
		var order lifetimeOrder
		if e = load(t, "lifetime-orders", u, &order); e != nil {
			return e
		}
		if cancel {
			if order.SKU != sku || order.Settled {
				return nil
			}
			return bucket(t, "lifetime-orders").Delete([]byte(u))
		}
		if c.NowHold > time.Now().Unix() || activeAndroid(t, c.Token) {
			return errDenied
		}
		id := sku
		if sandbox {
			if c.Disabled || c.BenefitsPaused || c.permanent() {
				return errDenied
			}
		} else {
			id, e = lifetimeChoice(t, u, c)
			if e != nil {
				return e
			}
		}
		// Allow an interrupted system sheet to reopen for the same SKU after
		// a cooldown. Preserve pending approvals when the offer changes.
		if id != sku || order.SKU != "" && !order.Settled && (order.SKU != sku || time.Since(time.UnixMilli(order.Reserved)) < 15*time.Minute) {
			return errDenied
		}
		return save(t, "lifetime-orders", u, lifetimeOrder{SKU: id, Reserved: time.Now().UnixMilli()})
	})
}
