package nowpay

import (
	"encoding/json"
	"testing"
)

func TestCharge(t *testing.T) {
	var p Product
	if e := json.Unmarshal([]byte(`{"code":"10000","capability_status":"ENABLED","billing_mode":"ONE_TIME","charging_options":[{"sku_id":"qa","price":"498.00"}]}`), &p); e != nil {
		t.Fatal(e)
	}
	if p.Check("ONE_TIME") != nil || p.Check("ONE_TIME_DURATION") == nil {
		t.Fatal("mode")
	}
	for _, s := range []string{"PENDING", "ACTION_REQUIRED", "NOT_CONFIGURED", "DISABLED", "TERMINATED", "CONFIGURING"} {
		p.Status = s
		if p.Check("ONE_TIME") == nil {
			t.Fatal(s)
		}
	}
	p.Status = "ENABLED"
	p.Mode = "ONE_TIME_DURATION"
	if p.Check(p.Mode) == nil {
		t.Fatal("period missing")
	}
	p.Options[0].Period = "MONTH"
	if p.Check(p.Mode) != nil {
		t.Fatal("month")
	}
	p.Options[0].Price = "0.00"
	if p.Check(p.Mode) == nil {
		t.Fatal("zero price")
	}
	if !(Query{}).NeedVerify() {
		t.Fatal("response signature required")
	}
}
