package nowpay

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/smartwalle/alipay/v3"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSignedConsult(t *testing.T) {
	merchant, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	platform, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	key, e := x509.MarshalPKIXPublicKey(&platform.PublicKey)
	if e != nil {
		t.Fatal(e)
	}
	m, e := alipay.New("1234567890123456", base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(merchant)), false)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.LoadAliPayPublicKey(base64.StdEncoding.EncodeToString(key)); e != nil {
		t.Fatal(e)
	}
	tamper := false
	m.Client = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		if e := r.ParseForm(); e != nil {
			return nil, e
		}
		var params map[string]string
		if r.Form.Get("method") != "alipay.aipay.nowpaydirect.purchase.consult" || r.Form.Get("sign_type") != "RSA2" || r.Form.Get("sign") == "" || json.Unmarshal([]byte(r.Form.Get("biz_content")), &params) != nil || params["external_buyer_id"] != "user" || params["out_product_id"] != "product" {
			t.Fatal("bad consult request")
		}
		payload := `{"code":"10000","decision":"DENY","capability_status":"ENABLED"}`
		h := sha256.Sum256([]byte(payload))
		signature, err := rsa.SignPKCS1v15(rand.Reader, platform, crypto.SHA256, h[:])
		if err != nil {
			return nil, err
		}
		if tamper {
			payload = strings.Replace(payload, "DENY", "ALLOW", 1)
		}
		body := fmt.Sprintf(`{"alipay_aipay_nowpaydirect_purchase_consult_response":%s,"sign":"%s"}`, payload, base64.StdEncoding.EncodeToString(signature))
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	var d Decision
	q := Consult{Product: "product", Buyer: "user"}
	if e := m.Request(context.Background(), q, &d); e != nil || d.Decision != "DENY" || d.Code != "10000" {
		t.Fatal("valid signature", e, d.Code, d.Decision)
	}
	tamper = true
	if e := m.Request(context.Background(), q, &d); e == nil {
		t.Fatal("accepted tampered decision")
	}
}
func TestConsultLink(t *testing.T) {
	var d Decision
	if e := json.Unmarshal([]byte(`{"code":"10000","decision":"PURCHASE_REQUIRED","capability_status":"ENABLED","charging_options":[{"sku_id":"sku","price":"498.00"}],"purchase_url":"alipays://platformapi/startapp?appId=123&page=pages%2Forder"}`), &d); e != nil || !d.LinkOK() || len(d.Options) != 1 {
		t.Fatal(e)
	}
	for _, url := range []string{"intent://platformapi/startapp", "alipays://user@platformapi/startapp?appId=1&page=x", "https://example.org", "alipays://platformapi/startapp"} {
		d.URL = url
		if d.LinkOK() {
			t.Fatal("accepted", url)
		}
	}
	d.Decision = "UNKNOWN"
	if _, _, e := d.Entitlement(Lifetime, time.Now()); e == nil {
		t.Fatal("unknown decision")
	}
}
