package main

import np "pulselink/cloud/internal/nowpay"

// A dedicated Android catalogue. The hosted checkout can show the entire product,
// so verify all tiers even when a user only intends to buy a single period.
const (
	vibeDurationID = "DIRECT_00000000000000000000000000000001"
	vibeLifetimeID = "DIRECT_00000000000000000000000000000002"
)

func approvedVibeOptions(id, mode string, options []np.Option) bool {
	if id == vibeLifetimeID {
		return mode == np.Lifetime && len(options) == 1 && options[0].ID == "S0000000000000003" && options[0].Period == "" && nowPrice(options[0].Price, 79800)
	}
	if id != vibeDurationID || mode != np.Duration || len(options) != 3 {
		return false
	}
	prices := map[string]int{"MONTH": 1800, "QUARTER": 4800, "YEAR": 16800}
	ids := map[string]string{"MONTH": "S0000000000000004", "QUARTER": "S0000000000000005", "YEAR": "S0000000000000006"}
	for _, o := range options {
		if o.ID != ids[o.Period] || !nowPrice(o.Price, prices[o.Period]) {
			return false
		}
		delete(prices, o.Period)
	}
	return len(prices) == 0
}
