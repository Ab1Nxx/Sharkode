package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"
)

func TestAppleSessionLifecycle(t *testing.T) {
	const aud = "org.example.community.mobile"
	t.Setenv("SHARKODE_APPLE_AUDIENCE", aud)
	fixture := mailSetup(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	appleKeys.Lock()
	keys, until := appleKeys.keys, appleKeys.until
	appleKeys.keys, appleKeys.until = map[string]*rsa.PublicKey{"fixture": &key.PublicKey}, time.Now().Add(time.Hour)
	appleKeys.Unlock()
	t.Cleanup(func() { appleKeys.Lock(); defer appleKeys.Unlock(); appleKeys.keys, appleKeys.until = keys, until })
	json64 := func(v any) string {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return encode.EncodeToString(b)
	}
	issue := func(nonce, audience string) map[string]string {
		n := sha256.Sum256([]byte(nonce))
		now := time.Now().Unix()
		raw := json64(map[string]string{"alg": "RS256", "kid": "fixture"}) + "." + json64(map[string]any{"iss": "https://appleid.apple.com", "aud": audience, "sub": "test-user", "iat": now, "exp": now + 120, "nonce": hex.EncodeToString(n[:])})
		hash := sha256.Sum256([]byte(raw))
		sig, e := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, hash[:])
		if e != nil {
			t.Fatal(e)
		}
		return map[string]string{"nonce": nonce, "identityToken": raw + "." + encode.EncodeToString(sig)}
	}
	challenge := func() string {
		raw := mailRequest(t, fixture.public, "POST", "/v1/apple/challenge", nil, 200)
		var c map[string]string
		if json.Unmarshal([]byte(raw), &c) != nil || c["nonce"] == "" {
			t.Fatal("missing challenge")
		}
		return c["nonce"]
	}
	finish := func(v map[string]string, status int) string {
		return mailRequest(t, fixture.public, "POST", "/v1/apple/finish", v, status)
	}
	session := func(v map[string]string) string {
		var res map[string]string
		if json.Unmarshal([]byte(finish(v, 200)), &res) != nil || res["username"] == "" || res["token"] == "" {
			t.Fatal("missing account or session")
		}
		return res["username"]
	}
	first := issue(challenge(), aud)
	who := session(first)
	finish(first, 401)
	if again := session(issue(challenge(), aud)); who != again {
		t.Fatal("identity changed on second login")
	}
	finish(issue(challenge(), "wrong.client"), 401)
	wrong := issue("different challenge", aud)
	wrong["nonce"] = challenge()
	finish(wrong, 401)
}
