package main

import (
	"strings"
	"testing"
	"time"
)

func TestLedgerConversion(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	rates := readRates(strings.NewReader(`<gesmes:Envelope xmlns:gesmes="urn:test"><Cube><Cube time="2026-12-11"><Cube currency="USD" rate="1.0820"/><Cube currency="CNY" rate="7.2284"/></Cube></Cube></gesmes:Envelope>`), now)
	if rates == nil {
		t.Fatal("daily rates")
	}
	for _, test := range []struct {
		currency string
		want     int64
		rates    *referenceRates
		when     time.Time
	}{
		{"USD", 32851, rates, now}, {"CAD", -1, rates, now}, {"USD", -1, nil, now}, {"USD", -1, rates, now.AddDate(0, 0, 10)}, {"CNY", 28318, nil, now}, {"", -1, rates, now}} {
		s := transactionSummary{Amounts: map[string]int64{"CNY": 275200}, Positive: 1}
		v := int64(7980)
		s.add(consoleRecord{Price: &v, Currency: test.currency})
		s.convert(test.rates, test.when)
		if test.want < 0 {
			if s.CNYCents != nil {
				t.Fatal("partial sum")
			}
		} else if s.CNYCents == nil || *s.CNYCents != test.want {
			t.Fatal(test.currency, s)
		}
	}
}

func TestBackupLedgerRates(t *testing.T) {
	now := time.Unix(1797206551, 0)
	raw := []byte(`{"result":"success","base_code":"EUR","time_last_update_unix":1797206551,"rates":{"EUR":1,"CNY":7,"USD":1.25,"TWD":35}}`)
	backup := backupRates(raw, now)
	if backup == nil || backupRates(raw, now.Add(8*24*time.Hour)) != nil || backupRates(raw, now.Add(-time.Second)) != nil {
		t.Fatal("date")
	}
	primary := &referenceRates{backup.date, map[string]float64{"CNY": 8, "USD": 1}}
	for _, test := range []struct {
		code, source string
		want         int64
	}{{"TWD", "ExchangeRate-API", 3000}, {"CNY", "ECB", 5000}, {"XYZ", "", 0}} {
		s := transactionSummary{Positive: 2, Amounts: map[string]int64{"USD": 5000, test.code: 10000}}
		s.convertAvailable(primary, backup, now)
		if s.RateSource != test.source || test.want == 0 && s.CNYCents != nil || test.want > 0 && (s.CNYCents == nil || *s.CNYCents != test.want) {
			t.Fatalf("%s %+v", test.code, s)
		}
	}
}
