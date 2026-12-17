package main

import (
	"testing"
	"time"
)

func TestChinaPrices(t *testing.T) {
	at := time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC)
	for sku, want := range map[string][2]int{memberSKU: {980, 1800}, quarterlySKU: {2680, 4800}, yearlySKU: {8880, 16800}, launchSKU: {49800, 49800}, annualSKU: {31800, 31800}, loyaltySKU: {46800, 46800}, lifetimeSKU: {79800, 79800}} {
		if chinaPrices(at.Add(-time.Second))[sku] != want[0] || chinaPrices(at)[sku] != want[1] {
			t.Fatal(sku)
		}
	}
}
