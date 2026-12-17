package main

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	bolt "go.etcd.io/bbolt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var appleKeys struct {
	sync.Mutex
	keys  map[string]*rsa.PublicKey
	until time.Time
}

func signInKey(ctx context.Context, id string) (*rsa.PublicKey, error) {
	appleKeys.Lock()
	defer appleKeys.Unlock()
	if time.Now().Before(appleKeys.until) {
		if k := appleKeys.keys[id]; k != nil {
			return k, nil
		}
		return nil, errDenied
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://appleid.apple.com/auth/keys", nil)
	res, e := appleHTTP.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errDenied
	}
	var body struct {
		Keys []struct{ Kid, N, E, Kty, Alg string }
	}
	if json.NewDecoder(io.LimitReader(res.Body, 64000)).Decode(&body) != nil {
		return nil, errDenied
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range body.Keys {
		n, e := encode.DecodeString(k.N)
		if e != nil || k.Kty != "RSA" || k.Alg != "RS256" || len(n) < 256 {
			continue
		}
		ex, e := encode.DecodeString(k.E)
		if e != nil || len(ex) > 4 {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(ex).Int64())}
	}
	if len(keys) == 0 {
		return nil, errDenied
	}
	appleKeys.keys = keys
	appleKeys.until = time.Now().Add(15 * time.Minute)
	if keys[id] == nil {
		return nil, errDenied
	}
	return keys[id], nil
}
func validateIdentity(ctx context.Context, raw, nonce, aud string) (string, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return "", errDenied
	}
	data, e := encode.DecodeString(parts[0])
	var h struct{ Alg, Kid string }
	if e != nil || json.Unmarshal(data, &h) != nil || h.Alg != "RS256" {
		return "", errDenied
	}
	k, e := signInKey(ctx, h.Kid)
	if e != nil {
		return "", e
	}
	sig, e := encode.DecodeString(parts[2])
	hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if e != nil || rsa.VerifyPKCS1v15(k, crypto.SHA256, hash[:], sig) != nil {
		return "", errDenied
	}
	data, e = encode.DecodeString(parts[1])
	var c struct {
		Iss, Aud, Sub, Nonce string
		Exp, Iat             int64
	}
	n := sha256.Sum256([]byte(nonce))
	now := time.Now().Unix()
	if e != nil || json.Unmarshal(data, &c) != nil || c.Iss != "https://appleid.apple.com" || c.Aud != aud || c.Nonce != hex.EncodeToString(n[:]) || c.Exp <= now || c.Iat > now+60 || c.Iat < now-600 || c.Sub == "" {
		return "", errDenied
	}
	return c.Sub, nil
}
func (g *gateway) appleLogin(w http.ResponseWriter, r *http.Request) {
	audience := os.Getenv("SHARKODE_APPLE_AUDIENCE")
	if g.biz == nil || audience == "" {
		w.WriteHeader(503)
		return
	}
	if !g.publicBudget(r, "apple", 40, time.Minute) {
		w.WriteHeader(429)
		return
	}
	owner := ""
	if r.Header.Get("Authorization") != "" {
		owner = g.principal(r)
		if owner == "" || deviceScope(r) != "" {
			w.WriteHeader(401)
			return
		}
	}
	if r.PathValue("step") == "challenge" {
		n := encode.EncodeToString(random(32))
		g.mu.Lock()
		if g.challenges == nil {
			g.challenges = map[string]time.Time{}
		}
		for k, exp := range g.challenges {
			if time.Now().After(exp) {
				delete(g.challenges, k)
			}
		}
		if len(g.challenges) > 8192 {
			g.mu.Unlock()
			w.WriteHeader(429)
			return
		}
		g.challenges[owner+"/"+n] = time.Now().Add(5 * time.Minute)
		g.mu.Unlock()
		respond(w, map[string]string{"nonce": n})
		return
	}
	if r.PathValue("step") != "finish" {
		w.WriteHeader(404)
		return
	}
	var v struct{ Nonce, IdentityToken, AuthorizationCode string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16000)).Decode(&v) != nil {
		w.WriteHeader(400)
		return
	}
	key := owner + "/" + v.Nonce
	g.mu.Lock()
	exp := g.challenges[key]
	delete(g.challenges, key)
	g.mu.Unlock()
	if !exp.After(time.Now()) {
		w.WriteHeader(401)
		return
	}
	sub, e := validateIdentity(r.Context(), v.IdentityToken, v.Nonce, audience)
	if e != nil {
		w.WriteHeader(401)
		return
	}
	var refresh string
	if v.AuthorizationCode != "" {
		refresh, e = exchangeAppleCode(r.Context(), v.AuthorizationCode, v.Nonce, sub, audience)
		if e != nil {
			w.WriteHeader(503)
			return
		}
	}
	var u string
	var c credential
	e = g.biz.db.Update(func(t *bolt.Tx) error {
		mapKey := "apple/" + fingerprint(sub)
		if e := load(t, "tokens", mapKey, &u); e != nil {
			return e
		}
		if owner != "" && u != "" && owner != u {
			return errDenied
		}
		if u == "" {
			u = owner
			if u == "" {
				u = "apple-" + fingerprint(sub)[:30]
			}
			if e := save(t, "tokens", mapKey, u); e != nil {
				return e
			}
		}
		var e error
		c, e = g.user(u)
		if e == nil {
			return g.storeAppleToken(t, u, refresh)
		}
		if !errors.Is(e, os.ErrNotExist) || owner != "" {
			return e
		}
		c.RegisteredAt = time.Now().Unix()
		c.Salt = random(16)
		c.Hash = random(32)
		data, _ := json.Marshal(c)
		if e := os.WriteFile(filepath.Join(g.dir, "user-"+u), data, 0600); e != nil {
			return e
		}
		return g.storeAppleToken(t, u, refresh)
	})
	if e != nil || g.biz.blocked(u) {
		w.WriteHeader(403)
		return
	}
	respond(w, map[string]string{"username": u, "token": g.issue(u, c, encode.EncodeToString(random(16)), 90*24*time.Hour)})
}
