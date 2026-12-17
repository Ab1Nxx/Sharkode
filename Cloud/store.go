package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	bolt "go.etcd.io/bbolt"
	"io"
	"math/big"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

//go:embed AppleRootCA-G3.cer
var appleRoot []byte
var decimalID = regexp.MustCompile("^[0-9]{1,24}$")
var appleHTTP = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}

func storeConfigured() bool {
	return os.Getenv("SHARKODE_STORE_KEY") != "" && os.Getenv("SHARKODE_STORE_KID") != "" && os.Getenv("SHARKODE_STORE_ISSUER") != "" && os.Getenv("SHARKODE_BUNDLE") != ""
}

// Credentials can verify renewals and refunds even while new purchases are closed.
func storeSalesOpen() bool {
	return storeConfigured() && os.Getenv("SHARKODE_STORE_SALES_ENABLED") == "1"
}
func environment() string {
	if os.Getenv("SHARKODE_STORE_ENV") == "Sandbox" {
		return "Sandbox"
	}
	return "Production"
}
func appleJWT(prefix string, bundle bool) (string, error) {
	path := os.Getenv(prefix + "_KEY")
	kid := os.Getenv(prefix + "_KID")
	issuer := os.Getenv(prefix + "_ISSUER")
	if path == "" || kid == "" || issuer == "" {
		return "", errors.New("Apple 商店凭证尚未配置")
	}
	now := time.Now()
	claims := map[string]any{"iss": issuer, "iat": now.Unix(), "exp": now.Add(4 * time.Minute).Unix(), "aud": "appstoreconnect-v1"}
	if bundle {
		claims["bid"] = os.Getenv("SHARKODE_BUNDLE")
	}
	return signAppleClaims(path, kid, claims)
}
func signAppleClaims(path, kid string, claims map[string]any) (string, error) {
	data, e := os.ReadFile(path)
	if e != nil {
		return "", e
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return "", errors.New("Apple 密钥格式无效")
	}
	parsed, e := x509.ParsePKCS8PrivateKey(block.Bytes)
	if e != nil {
		return "", e
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return "", errors.New("需要 P-256 密钥")
	}
	head, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": kid, "typ": "JWT"})
	body, _ := json.Marshal(claims)
	value := encode.EncodeToString(head) + "." + encode.EncodeToString(body)
	hash := sha256.Sum256([]byte(value))
	r, s, e := ecdsa.Sign(rand.Reader, key, hash[:])
	if e != nil {
		return "", e
	}
	return value + "." + encode.EncodeToString(append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)), nil
}
func appleRequest(ctx context.Context, prefix, method, url, body string, bundle bool) ([]byte, error) {
	jwt, e := appleJWT(prefix, bundle)
	if e != nil {
		return nil, e
	}
	r, e := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if e != nil {
		return nil, e
	}
	r.Header.Set("Authorization", "Bearer "+jwt)
	if method == "GET" && strings.HasSuffix(url, "/values") {
		r.Header.Set("Accept", "text/csv")
	}
	r.Header.Set("Content-Type", "application/json")
	resp, e := appleHTTP.Do(r)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var info struct{ ErrorCode int }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&info)
		if info.ErrorCode != 0 {
			return nil, fmt.Errorf("Apple HTTP %d (%d)", resp.StatusCode, info.ErrorCode)
		}
		return nil, fmt.Errorf("Apple HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

type appleTx struct {
	Price                                                                                   *int64
	TransactionReason, Currency, OfferDiscountType                                          string
	TransactionID, OriginalTransactionID, ProductID, BundleID, Environment, AppAccountToken string
	PurchaseDate, ExpiresDate, RevocationDate, SignedDate                                   int64
	Quantity                                                                                int
	OfferType                                                                               int
}

func appleSigned(raw string, out any) error {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return errors.New("签名格式无效")
	}
	var h struct {
		Alg string
		X5c []string
	}
	data, e := encode.DecodeString(parts[0])
	if e != nil || json.Unmarshal(data, &h) != nil || h.Alg != "ES256" || len(h.X5c) != 3 {
		return errors.New("无效 Apple 证书链")
	}
	certs := make([]*x509.Certificate, 2)
	for i := range certs {
		der, e := base64.StdEncoding.DecodeString(h.X5c[i])
		if e != nil {
			return e
		}
		certs[i], e = x509.ParseCertificate(der)
		if e != nil {
			return e
		}
	}
	root, e := x509.ParseCertificate(appleRoot)
	if e != nil {
		return e
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	mid := x509.NewCertPool()
	mid.AddCert(certs[1])
	body, e := encode.DecodeString(parts[1])
	if e != nil {
		return e
	}
	var clock struct{ SignedDate int64 }
	if json.Unmarshal(body, &clock) != nil || clock.SignedDate <= 0 || time.UnixMilli(clock.SignedDate).After(time.Now().Add(5*time.Minute)) {
		return errors.New("无效商店签名日期")
	}
	if _, e = certs[0].Verify(x509.VerifyOptions{Roots: roots, Intermediates: mid, CurrentTime: time.UnixMilli(clock.SignedDate), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); e != nil {
		return e
	}
	for i, oid := range []asn1.ObjectIdentifier{{1, 2, 840, 113635, 100, 6, 11, 1}, {1, 2, 840, 113635, 100, 6, 2, 1}} {
		ok := false
		for _, ext := range certs[i].Extensions {
			if ext.Id.Equal(oid) {
				ok = true
				break
			}
		}
		if !ok {
			return errors.New("非 App Store 签名证书")
		}
	}
	sig, e := encode.DecodeString(parts[2])
	key, ok := certs[0].PublicKey.(*ecdsa.PublicKey)
	hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if e != nil || len(sig) != 64 || !ok || key.Curve != elliptic.P256() || !ecdsa.Verify(key, hash[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return errors.New("Apple 签名校验失败")
	}
	return json.Unmarshal(body, out)
}
func lookup(ctx context.Context, id, env string) (a appleTx, e error) {
	if !decimalID.MatchString(id) || !storeConfigured() {
		return a, errors.New("商店尚未开通")
	}
	host := "https://api.storekit.apple.com"
	if env == "Sandbox" {
		host = "https://api.storekit-sandbox.apple.com"
	}
	data, e := appleRequest(ctx, "SHARKODE_STORE", "GET", host+"/inApps/v1/transactions/"+id, "", true)
	if e != nil {
		return
	}
	var resp struct{ SignedTransactionInfo string }
	if e = json.Unmarshal(data, &resp); e != nil {
		return
	}
	if e = appleSigned(resp.SignedTransactionInfo, &a); e != nil {
		return
	}
	if a.TransactionID != id || a.Environment != env || a.BundleID != os.Getenv("SHARKODE_BUNDLE") || !decimalID.MatchString(a.OriginalTransactionID) || !storeProduct(a.ProductID) {
		e = errors.New("商店交易与产品不符")
	}
	return
}

type sale struct {
	Purchased     int64  `json:",omitempty"`
	Reason        string `json:",omitempty"`
	Price         *int64 `json:",omitempty"`
	Currency      string `json:",omitempty"`
	Owner, SKU    string
	Signed, Until int64
	Credits       int
	Revoked       bool
	Offer         int
}

func (b *business) apply(u string, a appleTx, offerProof bool) error {
	lifetime := lifetimeProduct(a.ProductID)
	if lifetime {
		if a.ExpiresDate != 0 || a.PurchaseDate <= 0 || a.AppAccountToken == "" || a.TransactionID == "" || a.OriginalTransactionID == "" || a.SignedDate <= 0 {
			return errDenied
		}
	} else if !subscriptionSKU(a.ProductID) || a.ExpiresDate <= 0 {
		return errDenied
	}
	return b.db.Update(func(t *bolt.Tx) error {
		origin := "origin/" + a.OriginalTransactionID
		var linked string
		if e := load(t, "tokens", origin, &linked); e != nil {
			return e
		}
		if u == "" {
			u = linked
			if u == "" && a.AppAccountToken != "" {
				if e := load(t, "tokens", strings.ToLower(a.AppAccountToken), &u); e != nil {
					return e
				}
			}
		}
		v := sale{Purchased: a.PurchaseDate, Reason: a.TransactionReason, Owner: u, SKU: a.ProductID, Signed: a.SignedDate, Until: a.ExpiresDate / 1000, Revoked: a.RevocationDate != 0, Offer: a.OfferType, Price: a.Price, Currency: a.Currency}
		// External offer redemptions can arrive before the app claims them.
		if u == "" && linked == "" && a.AppAccountToken == "" && a.OfferType == 3 && !offerProof {
			var prev sale
			if err := load(t, "transactions", a.TransactionID, &prev); err != nil {
				return err
			}
			if prev.Owner != "" || prev.Signed >= a.SignedDate {
				return nil
			}
			return save(t, "transactions", a.TransactionID, v)
		}
		if u == "" || linked != "" && linked != u {
			return errDenied
		}
		c, e := person(t, u)
		if e != nil {
			return e
		}
		if a.AppAccountToken != "" {
			if !strings.EqualFold(a.AppAccountToken, c.Token) {
				return errDenied
			}
		} else if linked == "" && (!offerProof || a.OfferType != 3) {
			return errDenied
		}
		var prev sale
		if e = load(t, "transactions", a.TransactionID, &prev); e != nil {
			return e
		}
		if prev.Owner != "" && prev.Owner != u {
			return errDenied
		}
		if prev.Owner == "" && prev.Signed > a.SignedDate {
			v = prev
			v.Owner = u
		}
		if prev.Owner != "" && prev.Signed >= a.SignedDate {
			return nil
		}
		if lifetime {
			if prev.SKU != "" && prev.SKU != a.ProductID {
				return errDenied
			}
			if prev.Owner == "" {
				var order lifetimeOrder
				if err := load(t, "lifetime-orders", u, &order); err != nil {
					return err
				}
				if order.SKU != a.ProductID || order.Reserved == 0 || order.Settled {
					return errDenied
				}
				if err := c.number(t); err != nil {
					return err
				}
				order.Settled = true
				if err := save(t, "lifetime-orders", u, order); err != nil {
					return err
				}
			}
			v.Until = lifetimeUntil
		}
		if prev.Price != nil && v.Price == nil {
			v.Price = prev.Price
			v.Currency = prev.Currency
		}
		// Re-signing must not move a purchase or erase its original reason.
		if prev.Purchased > 0 {
			v.Purchased = prev.Purchased
		}
		if prev.Reason != "" {
			v.Reason = prev.Reason
		}
		if e = save(t, "tokens", origin, u); e != nil {
			return e
		}

		if e = save(t, "transactions", a.TransactionID, v); e != nil {
			return e
		}
		{
			base := max(c.GrantUntil, c.SubscriptionUntil, c.NowUntil)
			c.SubscriptionUntil = 0
			c.Lifetime = false
			e = bucket(t, "transactions").ForEach(func(_, raw []byte) error {
				var x sale
				if e := json.Unmarshal(raw, &x); e != nil {
					return e
				}
				if x.Owner == u && storeProduct(x.SKU) && !x.Revoked {
					c.Lifetime = c.Lifetime || lifetimeProduct(x.SKU)
					c.SubscriptionUntil = max(c.SubscriptionUntil, x.Until)
				}
				return nil
			})
			if e != nil {
				return e
			}
			c.shiftBonus(base, time.Now().Unix())
		}
		if a.Environment == "Production" {
			if e := friendPurchase(t, a.TransactionID, v, time.Now().Unix()); e != nil {
				return e
			}
		}
		return save(t, "accounts", u, c)
	})
}
func verifyStorePurchase(w http.ResponseWriter, r *http.Request, u string, ledger *business, env string) {
	var body struct{ JWS string }
	if ledger == nil || !storeConfigured() {
		w.WriteHeader(503)
		return
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65000)).Decode(&body) != nil {
		w.WriteHeader(400)
		return
	}
	var receipt appleTx
	if appleSigned(body.JWS, &receipt) != nil || receipt.BundleID != os.Getenv("SHARKODE_BUNDLE") || receipt.Environment != env {
		w.WriteHeader(400)
		return
	}
	a, e := lookup(r.Context(), receipt.TransactionID, env)
	if e != nil {
		w.WriteHeader(503)
		return
	}
	if ledger.apply(u, a, true) != nil {
		w.WriteHeader(403)
		return
	}
	w.WriteHeader(204)
}
func (g *gateway) storeNotification(w http.ResponseWriter, r *http.Request) {
	handleStoreNotification(w, r, g.biz, environment())
}
func handleStoreNotification(w http.ResponseWriter, r *http.Request, ledger *business, env string) {
	if ledger == nil || !storeConfigured() {
		w.WriteHeader(503)
		return
	}
	var b struct{ SignedPayload string }
	var n struct {
		NotificationType string
		Data             struct{ SignedTransactionInfo, BundleID, Environment string }
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 130000)).Decode(&b) != nil || appleSigned(b.SignedPayload, &n) != nil || n.Data.BundleID != os.Getenv("SHARKODE_BUNDLE") || n.Data.Environment != env {
		w.WriteHeader(400)
		return
	}
	if n.NotificationType == "TEST" || n.Data.SignedTransactionInfo == "" {
		w.WriteHeader(204)
		return
	}
	var tx appleTx
	if appleSigned(n.Data.SignedTransactionInfo, &tx) != nil {
		w.WriteHeader(400)
		return
	}
	if !storeProduct(tx.ProductID) {
		w.WriteHeader(204)
		return
	}
	a, e := lookup(r.Context(), tx.TransactionID, env)
	if e != nil {
		w.WriteHeader(503)
		return
	}
	if e = ledger.apply("", a, false); e != nil && !errors.Is(e, errDenied) {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(204)
}

// Only enrich legacy rows. Never replay a purchase or overwrite a concurrent refund.
func (b *business) fillPurchaseDates(ctx context.Context, fetch func(context.Context, string, string) (appleTx, error)) {
	for {
		var ids []string
		err := b.db.View(func(tx *bolt.Tx) error {
			return bucket(tx, "transactions").ForEach(func(k, v []byte) error {
				var s sale
				if json.Unmarshal(v, &s) == nil && s.Purchased == 0 && subscriptionSKU(s.SKU) && decimalID.Match(k) {
					ids = append(ids, string(k))
				}
				return nil
			})
		})
		if err != nil || len(ids) == 0 {
			return
		}
		retry := false
		for _, id := range ids {
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
			a, err := fetch(ctx, id, environment())
			if err != nil || a.TransactionID != id || a.PurchaseDate <= 0 {
				retry = true
				continue
			}
			if err = b.db.Update(func(tx *bolt.Tx) error {
				var s sale
				if e := load(tx, "transactions", id, &s); e != nil {
					return e
				}
				if s.Purchased != 0 || s.SKU != a.ProductID {
					return nil
				}
				s.Purchased = a.PurchaseDate
				s.Reason = a.TransactionReason
				return save(tx, "transactions", id, s)
			}); err != nil {
				retry = true
			}
		}
		if !retry {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(6 * time.Hour):
		}
	}
}
