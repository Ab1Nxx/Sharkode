// Read-only direct-mode product check. Never creates an order or changes access.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"pulselink/cloud/internal/nowpay"
	"time"

	"github.com/smartwalle/alipay/v3"
)

func run() error {
	if len(os.Args) != 3 || (os.Args[1] != "ONE_TIME" && os.Args[1] != "ONE_TIME_DURATION") || len(os.Args[2]) == 0 || len(os.Args[2]) > 128 {
		return errors.New("用法 nowpay-check ONE_TIME|ONE_TIME_DURATION 商品ID")
	}
	key, e := os.ReadFile(os.Getenv("SHARKODE_ALIPAY_KEY_FILE"))
	if e != nil {
		return errors.New("无法读取应用签名密钥")
	}
	pub, e := os.ReadFile(os.Getenv("SHARKODE_ALIPAY_PLATFORM_FILE"))
	if e != nil {
		return errors.New("无法读取平台公钥")
	}
	client, e := alipay.New(os.Getenv("SHARKODE_ALIPAY_APP"), string(key), true)
	if e != nil || client.LoadAliPayPublicKey(string(pub)) != nil {
		return errors.New("支付宝验签配置无效")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	var p nowpay.Product
	if e = client.Request(ctx, nowpay.Query{Product: os.Args[2]}, &p); e != nil {
		return errors.New("商品查询或响应验签失败，请核对授权与商品归属")
	}
	fmt.Println(p.Code, p.SubCode, p.Status, p.Mode)
	if e = p.Check(os.Args[1]); e != nil {
		return e
	}
	for _, o := range p.Options {
		fmt.Println(o.ID, o.Period, o.Price)
	}
	return nil
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
