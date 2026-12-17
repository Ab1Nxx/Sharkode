package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	bolt "go.etcd.io/bbolt"
	"io"
	"math"
	"net/http"
	"time"
)

type referenceRates struct {
	date    string
	perEuro map[string]float64
}

func readRates(src io.Reader, now time.Time) *referenceRates {
	var doc struct {
		Daily struct {
			Date  string `xml:"time,attr"`
			Rates []struct {
				Code  string  `xml:"currency,attr"`
				Value float64 `xml:"rate,attr"`
			} `xml:"Cube"`
		} `xml:"Cube>Cube"`
	}
	if xml.NewDecoder(io.LimitReader(src, 128<<10)).Decode(&doc) != nil {
		return nil
	}
	date, err := time.Parse("2006-01-02", doc.Daily.Date)
	if err != nil || date.After(now) || now.Sub(date) > 7*24*time.Hour {
		return nil
	}
	r := &referenceRates{doc.Daily.Date, map[string]float64{"EUR": 1}}
	for _, v := range doc.Daily.Rates {
		if len(v.Code) != 3 || !(v.Value > 0) || math.IsInf(v.Value, 0) || r.perEuro[v.Code] != 0 {
			return nil
		}
		r.perEuro[v.Code] = v.Value
	}
	if r.perEuro["CNY"] == 0 {
		return nil
	}
	return r
}

// Fetch a public reference table without sending account data or delaying ledger requests.
func (g *gateway) updateRates(ctx context.Context) {
	go g.updateBackupRates(ctx)
	client := http.Client{Timeout: 8 * time.Second}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml", nil)
		if err != nil {
			return
		}
		delay := 15 * time.Minute
		if resp, err := client.Do(req); err == nil {
			if resp.StatusCode == http.StatusOK {
				if rates := readRates(resp.Body, time.Now()); rates != nil {
					g.fx.Store(rates)
					delay = time.Hour
				}
			}
			resp.Body.Close()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (s *transactionSummary) convert(r *referenceRates, now time.Time) {
	if s.MissingCurrency || s.Positive == 0 {
		return
	}
	sum := float64(s.Amounts["CNY"])
	date := ""
	for code, value := range s.Amounts {
		if code == "CNY" {
			continue
		}
		if r == nil || r.perEuro[code] == 0 || r.date < now.UTC().AddDate(0, 0, -6).Format("2006-01-02") {
			return
		}
		date = r.date
		sum += float64(value) * r.perEuro["CNY"] / r.perEuro[code]
	}
	if math.IsNaN(sum) || math.IsInf(sum, 0) || sum < 0 || sum >= math.MaxInt64 {
		return
	}
	cents := int64(math.Round(sum / 10))
	s.CNYCents = &cents
	s.RateDate = date
}

// Keep each total on a single source and date, including storefronts outside ECB coverage.
func (s *transactionSummary) convertAvailable(primary, backup *referenceRates, now time.Time) {
	s.convert(primary, now)
	if s.CNYCents != nil {
		if s.RateDate != "" {
			s.RateSource = "ECB"
		}
		return
	}
	s.convert(backup, now)
	if s.RateDate != "" {
		s.RateSource = "ExchangeRate-API"
	}
}

func backupRates(raw []byte, now time.Time) *referenceRates {
	var doc struct {
		Result  string
		Base    string `json:"base_code"`
		Updated int64  `json:"time_last_update_unix"`
		Rates   map[string]float64
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Result != "success" || doc.Base != "EUR" || doc.Rates["EUR"] != 1 || doc.Rates["CNY"] <= 0 || doc.Rates["TWD"] <= 0 {
		return nil
	}
	stamp := time.Unix(doc.Updated, 0).UTC()
	if stamp.After(now) || now.Sub(stamp) > 7*24*time.Hour {
		return nil
	}
	for k, v := range doc.Rates {
		if len(k) != 3 || v <= 0 || math.IsInf(v, 0) {
			return nil
		}
	}
	return &referenceRates{stamp.Format("2006-01-02"), doc.Rates}
}

func (g *gateway) updateBackupRates(ctx context.Context) {
	const key = "ledger-fx-eur-v1"
	var cached []byte
	if g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "settings", key, &cached) }) == nil {
		if rates := backupRates(cached, time.Now()); rates != nil {
			g.fxBackup.Store(rates)
		}
	}
	client := http.Client{Timeout: 15 * time.Second}
	retry := 20 * time.Second
	for {
		delay := retry
		retry = min(2*retry, time.Hour)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://open.er-api.com/v6/latest/EUR", nil)
		if err != nil {
			return
		}
		if resp, err := client.Do(req); err == nil {
			raw, err := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
			resp.Body.Close()
			if err == nil && resp.StatusCode == http.StatusOK {
				if rates := backupRates(raw, time.Now()); rates != nil {
					g.fxBackup.Store(rates)
					delay = 12 * time.Hour
					retry = time.Hour
					_ = g.biz.db.Update(func(tx *bolt.Tx) error { return save(tx, "settings", key, raw) })
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
