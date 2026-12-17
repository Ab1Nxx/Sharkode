package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	bolt "go.etcd.io/bbolt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func appleAuthForm(ctx context.Context, endpoint string, v url.Values) ([]byte, error) {
	now := time.Now().Unix()
	aud := os.Getenv("SHARKODE_APPLE_AUDIENCE")
	jwt, e := signAppleClaims(os.Getenv("SHARKODE_SIWA_KEY"), os.Getenv("SHARKODE_SIWA_KID"), map[string]any{"iss": os.Getenv("SHARKODE_SIWA_TEAM"), "sub": aud, "aud": "https://appleid.apple.com", "iat": now, "exp": now + 240})
	if e != nil {
		return nil, e
	}
	v.Set("client_id", aud)
	v.Set("client_secret", jwt)
	req, e := http.NewRequestWithContext(ctx, "POST", "https://appleid.apple.com/auth/"+endpoint, strings.NewReader(v.Encode()))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, e := appleHTTP.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("Apple token request rejected")
	}
	return io.ReadAll(io.LimitReader(resp.Body, 32768))
}
func exchangeAppleCode(ctx context.Context, code, nonce, sub, aud string) (string, error) {
	raw, e := appleAuthForm(ctx, "token", url.Values{"grant_type": {"authorization_code"}, "code": {code}})
	if e != nil {
		return "", e
	}
	var v struct {
		Refresh string `json:"refresh_token"`
		ID      string `json:"id_token"`
	}
	if json.Unmarshal(raw, &v) != nil || v.Refresh == "" {
		return "", errDenied
	}
	owner, e := validateIdentity(ctx, v.ID, nonce, aud)
	if e != nil || owner != sub {
		return "", errDenied
	}
	return v.Refresh, nil
}

type sealedAppleToken struct {
	ID            string
	Nonce, Sealed []byte
}

func (g *gateway) appleTokenCipher() (cipher.AEAD, error) {
	b, e := aes.NewCipher(g.mailMAC("apple-refresh", "encryption-v1"))
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func (g *gateway) storeAppleToken(tx *bolt.Tx, u, tok string) error {
	if tok == "" {
		return nil
	}
	// Keep earlier grants until revoked, including when a subsequent sign-in rotates tokens.
	k := u + "/" + encode.EncodeToString(g.mailMAC("apple-token-id", tok))
	if bucket(tx, "apple-refresh").Get([]byte(k)) != nil {
		return nil
	}
	a, e := g.appleTokenCipher()
	if e != nil {
		return e
	}
	v := sealedAppleToken{ID: encode.EncodeToString(random(18)), Nonce: random(a.NonceSize())}
	v.Sealed = a.Seal(nil, v.Nonce, []byte(tok), []byte(v.ID))
	return save(tx, "apple-refresh", k, v)
}
func detachAppleToken(tx *bolt.Tx, u string) error {
	b := bucket(tx, "apple-refresh")
	c := b.Cursor()
	var keys []string
	for k, v := c.Seek([]byte(u + "/")); k != nil && strings.HasPrefix(string(k), u+"/"); k, v = c.Next() {
		var token sealedAppleToken
		if e := json.Unmarshal(v, &token); e != nil {
			return e
		}
		if e := save(tx, "apple-revoke", token.ID, token); e != nil {
			return e
		}
		keys = append(keys, string(k))
	}
	for _, k := range keys {
		if e := b.Delete([]byte(k)); e != nil {
			return e
		}
	}
	return nil
}
func (g *gateway) retryAppleRevocations() error {
	var jobs []sealedAppleToken
	e := g.biz.db.View(func(t *bolt.Tx) error {
		c := bucket(t, "apple-revoke").Cursor()
		for k, v := c.First(); k != nil && len(jobs) < 16; k, v = c.Next() {
			var a sealedAppleToken
			if e := json.Unmarshal(v, &a); e != nil {
				return e
			}
			jobs = append(jobs, a)
		}
		return nil
	})
	if e != nil {
		return e
	}
	var last error
	for _, job := range jobs {
		a, e := g.appleTokenCipher()
		if e != nil {
			return e
		}
		raw, e := a.Open(nil, job.Nonce, job.Sealed, []byte(job.ID))
		if e == nil {
			_, e = appleAuthForm(context.Background(), "revoke", url.Values{"token": {string(raw)}, "token_type_hint": {"refresh_token"}})
		}
		if e != nil {
			last = e
			continue
		}
		if e := g.biz.db.Update(func(t *bolt.Tx) error { return bucket(t, "apple-revoke").Delete([]byte(job.ID)) }); e != nil {
			return e
		}
	}
	return last
}
