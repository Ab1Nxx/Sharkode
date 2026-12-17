package nowpay

import (
	"errors"
	"github.com/smartwalle/alipay/v3"
	"net/url"
	"time"
)

const (
	Lifetime = "ONE_TIME"
	Duration = "ONE_TIME_DURATION"
)

type Consult struct {
	alipay.AuxParam
	Product string `json:"out_product_id"`
	Buyer   string `json:"external_buyer_id"`
}

func (Consult) APIName() string           { return "alipay.aipay.nowpaydirect.purchase.consult" }
func (Consult) Params() map[string]string { return map[string]string{} }

type Decision struct {
	Product
	Decision string `json:"decision"`
	From     string `json:"valid_from"`
	Until    string `json:"valid_until"`
	URL      string `json:"purchase_url"`
}

var Invalid = errors.New("invalid NowPay result")

func (d Decision) Entitlement(mode string, now time.Time) (bool, int64, error) {
	if d.Code != "10000" || d.Mode != "" && d.Mode != mode {
		return false, 0, Invalid
	}
	switch d.Decision {
	case "DENY", "PURCHASE_REQUIRED":
		return false, 0, nil
	case "ALLOW":
		if mode == Lifetime && d.From == "" && d.Until == "" {
			return true, 0, nil
		}
		if mode == Duration {
			zone := time.FixedZone("Asia/Shanghai", 8*3600)
			start, e := time.ParseInLocation(time.DateTime, d.From, zone)
			end, f := time.ParseInLocation(time.DateTime, d.Until, zone)
			if e == nil && f == nil && start.Before(end) && !now.Before(start) && now.Before(end) {
				return true, end.Unix(), nil
			}
		}
	}
	return false, 0, Invalid
}
func (d Decision) LinkOK() bool {
	if d.Decision != "PURCHASE_REQUIRED" || d.Status != "ENABLED" || d.Code != "10000" || len(d.URL) > 512 {
		return false
	}
	u, e := url.Parse(d.URL)
	if e != nil || u.User != nil || u.Fragment != "" {
		return false
	}
	return u.Scheme == "alipays" && u.Host == "platformapi" && u.Path == "/startapp" && u.Query().Get("appId") != "" && u.Query().Get("page") != ""
}
