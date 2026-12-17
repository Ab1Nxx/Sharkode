package nowpay

import (
	"errors"
	"github.com/smartwalle/alipay/v3"
	"regexp"
)

type Query struct {
	alipay.AuxParam
	Product string `json:"out_product_id"`
}

func (Query) APIName() string           { return "alipay.aipay.nowpaydirect.charge.query" }
func (Query) Params() map[string]string { return map[string]string{} }

type Option struct {
	ID     string `json:"sku_id"`
	Price  string `json:"price"`
	Period string `json:"duration_period"`
}
type Product struct {
	alipay.Error
	Status  string   `json:"capability_status"`
	Mode    string   `json:"billing_mode"`
	Options []Option `json:"charging_options"`
}

var amount = regexp.MustCompile("^[0-9]+([.][0-9]{1,2})?$")

func (p Product) Check(mode string) error {
	if p.Code != "10000" || p.Status != "ENABLED" || p.Mode != mode || len(p.Options) == 0 {
		return errors.New("商品未通过可售状态、模式或档位核验")
	}
	seen := map[string]bool{}
	for _, o := range p.Options {
		if o.ID == "" || seen[o.ID] || !amount.MatchString(o.Price) || !regexp.MustCompile("[1-9]").MatchString(o.Price) {
			return errors.New("档位标识或价格无效")
		}
		seen[o.ID] = true
		if mode == "ONE_TIME_DURATION" && o.Period != "YEAR" && o.Period != "MONTH" && o.Period != "QUARTER" {
			return errors.New("会员周期不匹配")
		}
	}
	return nil
}
