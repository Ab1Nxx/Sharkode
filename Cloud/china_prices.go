package main

import "time"

// Mainland storefront only. Amounts are integer fen, never Apple transaction milliunits.
func chinaPrices(now time.Time) map[string]int {
	p := map[string]int{memberSKU: 980, quarterlySKU: 2680, yearlySKU: 8880, lifetimeSKU: 79800, launchSKU: 49800, loyaltySKU: 46800, annualSKU: 31800}
	if !now.Before(time.Date(2026, 12, 16, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))) {
		p[memberSKU], p[quarterlySKU], p[yearlySKU] = 1800, 4800, 16800
	}
	return p
}
