package main

import (
	"encoding/json"
	np "pulselink/cloud/internal/nowpay"
	"strconv"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

const androidHistory = "android-entitlement-history"

// Consult verifies access, but does not identify a payment or its amount.
// Keep one observation per entitlement period, independent of polling frequency.
func recordEntitlement(tx *bolt.Tx, user string, c customer, permanent bool, until int64, checked int64, active bool, decision *np.Decision) error {
	if !permanent && until <= 0 {
		return nil
	}
	plan := "安卓时长会员"
	if permanent {
		plan = lifetimeSKU
	}
	id := "rights-" + fingerprint(c.Token + "/" + user + "/" + plan + "/" + strconv.FormatInt(until, 10))[:32]
	row := consoleRecord{ID: id, User: user, Source: "android", Reason: "ENTITLEMENT", Description: plan, Until: until, State: "valid"}
	if err := load(tx, androidHistory, id, &row); err != nil {
		return err
	}
	row.State = "valid"
	if decision != nil && !permanent && row.At == nil {
		start, err := time.ParseInLocation(time.DateTime, decision.From, time.FixedZone("Asia/Shanghai", 8*3600))
		if err == nil && start.Unix() < until {
			row.At = &start
			if approvedVibeOptions(vibeDurationID, np.Duration, decision.Options) {
				for _, opt := range decision.Options {
					months := map[string]int{"MONTH": 1, "QUARTER": 3, "YEAR": 12}[opt.Period]
					target := start.AddDate(0, months, 1-start.Day())
					lastDay := target.AddDate(0, 1, -1).Day()
					if target.AddDate(0, 0, min(start.Day(), lastDay)-1).Unix() != until {
						continue
					}
					row.Description = map[string]string{"MONTH": memberSKU, "QUARTER": quarterlySKU, "YEAR": yearlySKU}[opt.Period]
					whole, _, _ := strings.Cut(opt.Price, ".")
					yuan, _ := strconv.ParseInt(whole, 10, 64)
					row.ListPrice = yuan * 1000
				}
			}
		}
	}
	if checked > 0 {
		at := time.Unix(checked, 0)
		row.SignedAt = &at
	}
	if !active && (permanent || until > checked) {
		row.State = "revoked"
	}
	return save(tx, androidHistory, id, row)
}

func initAndroidHistory(tx *bolt.Tx) error {
	if bucket(tx, androidHistory) != nil {
		return nil
	}
	if _, err := tx.CreateBucket([]byte(androidHistory)); err != nil {
		return err
	}
	return bucket(tx, "accounts").ForEach(func(k, v []byte) error {
		var c customer
		if err := json.Unmarshal(v, &c); err != nil {
			return err
		}
		if c.NowLifetime {
			if err := recordEntitlement(tx, string(k), c, true, 0, c.NowChecked, true, nil); err != nil {
				return err
			}
		}
		return recordEntitlement(tx, string(k), c, false, c.NowUntil, c.NowChecked, true, nil)
	})
}

func androidRecords(tx *bolt.Tx, add func(consoleRecord)) error {
	if err := bucket(tx, androidHistory).ForEach(func(_, v []byte) error {
		var row consoleRecord
		if err := json.Unmarshal(v, &row); err != nil {
			return err
		}
		// Use the saved tier price only when no settlement amount is available.
		if row.Price == nil && row.ListPrice > 0 {
			row.Price = &row.ListPrice
			row.Currency = "CNY"
		}
		add(row)
		return nil
	}); err != nil {
		return err
	}
	return bucket(tx, payTable).ForEach(func(k, v []byte) error {
		if len(k) != 32 {
			return nil
		}
		var o appOrder
		if err := json.Unmarshal(v, &o); err != nil {
			return err
		}
		if o.State != "paid" && !(o.State == "closed" && o.PaidAt > 0) {
			return nil
		}
		var user string
		if err := load(tx, "tokens", o.Token, &user); err != nil {
			return err
		}
		if user == "" {
			user = "待关联账号"
		}
		row := consoleRecord{ID: o.ID, Trade: o.Trade, User: user, Source: "android", Reason: "ALIPAY", Description: o.SKU, State: "valid", Currency: "CNY"}
		if o.State == "closed" {
			row.State = "revoked"
		}
		if o.PaidAt > 0 {
			at := time.Unix(o.PaidAt, 0)
			row.SignedAt = &at
		}
		whole, frac, _ := strings.Cut(o.Amount, ".")
		if len(frac) <= 2 && len(whole) <= 9 {
			if cents, err := strconv.ParseInt(whole+frac+strings.Repeat("0", 2-len(frac)), 10, 64); err == nil && cents >= 0 {
				price := cents * 10
				row.Price = &price
			}
		}
		add(row)
		return nil
	})
}
