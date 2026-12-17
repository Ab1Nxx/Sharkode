package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

type emailForm struct{ Email, Purpose, Language, Code, Password string }
type emailProof struct {
	Revision      uint64
	Digest        []byte
	Until, Issued int64
	Attempts      int
}

func normalizedEmail(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 240 || !nameOK.MatchString(s) {
		return ""
	}
	_, domain, ok := strings.Cut(s, "@")
	if !ok || !strings.Contains(domain, ".") {
		return ""
	}
	return s
}
func (g *gateway) mailMAC(purpose, value string) []byte {
	m := hmac.New(sha256.New, g.signing)
	fmt.Fprintf(m, "mail/v1/%s/%s", purpose, value)
	return m.Sum(nil)
}
func (g *gateway) emailAccount(w http.ResponseWriter, r *http.Request) {
	var f emailForm
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&f) != nil {
		w.WriteHeader(400)
		return
	}
	f.Email = normalizedEmail(f.Email)
	if f.Email == "" || (f.Purpose != "register" && f.Purpose != "reset" && f.Purpose != "login") {
		w.WriteHeader(400)
		return
	}
	if f.Purpose != "reset" && !g.emailAvailable(w) {
		return
	}
	if !g.codeMailReady() {
		http.Error(w, "mail_unavailable", 503)
		return
	}
	key := f.Purpose + "/" + f.Email
	if r.PathValue("step") == "code" {
		if !g.publicBudget(r, "email-code", 12, time.Hour) {
			w.WriteHeader(429)
			return
		}
		now := time.Now()
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			w.WriteHeader(500)
			return
		}
		code := fmt.Sprintf("%06d", n)
		proof := emailProof{Digest: g.mailMAC(key, code), Until: now.Add(10 * time.Minute).Unix(), Issued: now.Unix()}
		throttled := false
		err = g.biz.db.Update(func(tx *bolt.Tx) error {
			if f.Purpose != "reset" {
				p, e := readEmailAccess(tx)
				if e != nil {
					return e
				}
				if !p.Enabled {
					return errEmailClosed
				}
				proof.Revision = p.Revision
			}
			var old emailProof
			if err := load(tx, "email-proofs", key, &old); err != nil {
				return err
			}
			if proof.Revision == old.Revision && now.Unix()-old.Issued < 60 {
				throttled = true
				return nil
			}
			return save(tx, "email-proofs", key, proof)
		})
		if err != nil {
			emailAccessError(w, err)
			return
		}
		if throttled {
			w.WriteHeader(429)
			return
		}
		cred, lookup := g.user(f.Email)
		eligible := f.Purpose == "register" && os.IsNotExist(lookup) || f.Purpose == "reset" && lookup == nil && cred.VerifiedEmail == f.Email
		if f.Purpose == "login" {
			eligible = !g.biz.blocked(f.Email) && (os.IsNotExist(lookup) || lookup == nil && cred.VerifiedEmail == f.Email)
		}
		if eligible {
			title := bilingual(f.Language, "验证你的邮箱", "Verify your email")
			if f.Purpose == "reset" {
				title = bilingual(f.Language, "重设 Sharkode 密码", "Reset your Sharkode password")
			}
			m := letter{To: f.Email, Lang: mailLang(f.Language), Title: title, Code: code, Body: bilingual(f.Language, "在 Sharkode 中输入以下验证码。", "Enter this code in Sharkode."), Foot: bilingual(f.Language, "验证码 10 分钟内有效。如果这不是你的操作，可以忽略这封邮件。", "This code expires in 10 minutes. If you didn’t request it, ignore this email.")}
			if err := g.deliver(m); err != nil {
				http.Error(w, "mail_unavailable", 503)
				return
			}
		}
		w.WriteHeader(202)
		return
	}
	if r.PathValue("step") != "finish" {
		w.WriteHeader(404)
		return
	}
	if len(f.Code) != 6 || f.Purpose != "login" && (len(f.Password) < 8 || len(f.Password) > 256) {
		w.WriteHeader(400)
		return
	}
	if !g.publicBudget(r, "email-finish", 30, time.Hour) {
		w.WriteHeader(429)
		return
	}
	select {
	case g.auth <- struct{}{}:
		defer func() { <-g.auth }()
	default:
		w.WriteHeader(429)
		return
	}
	valid := false
	err := g.biz.db.Update(func(tx *bolt.Tx) error {
		var p emailProof
		if err := load(tx, "email-proofs", key, &p); err != nil {
			return err
		}
		if f.Purpose != "reset" {
			policy, e := readEmailAccess(tx)
			if e != nil {
				return e
			}
			if !policy.Enabled {
				return errEmailClosed
			}
			if policy.Revision != p.Revision {
				return nil
			}
		}
		if p.Until <= time.Now().Unix() || p.Attempts >= 5 {
			return nil
		}
		if !hmac.Equal(p.Digest, g.mailMAC(key, f.Code)) {
			p.Attempts++
			return save(tx, "email-proofs", key, p)
		}
		valid = true
		return bucket(tx, "email-proofs").Delete([]byte(key))
	})
	if err != nil {
		emailAccessError(w, err)
		return
	}
	if !valid {
		http.Error(w, "invalid_code", 422)
		return
	}
	cred, err := g.user(f.Email)
	if f.Purpose == "login" {
		if g.biz.blocked(f.Email) {
			w.WriteHeader(403)
			return
		}
		if os.IsNotExist(err) {
			cred = credential{Salt: random(16), Hash: random(32), VerifiedEmail: f.Email, OTPOnly: true}
			err = publishCredential(g.dir, f.Email, cred, false)
			if errors.Is(err, os.ErrExist) {
				cred, err = g.user(f.Email)
			}
		}
		if err != nil || cred.VerifiedEmail != f.Email {
			w.WriteHeader(422)
			return
		}
		respond(w, map[string]string{"username": f.Email, "token": g.issue(f.Email, cred, encode.EncodeToString(random(16)), 90*24*time.Hour)})
		return
	}
	if f.Purpose == "reset" && (err != nil || cred.VerifiedEmail != f.Email) {
		w.WriteHeader(422)
		return
	}
	if f.Purpose == "register" && !os.IsNotExist(err) {
		w.WriteHeader(409)
		return
	}
	salt := random(16)
	c := credential{Salt: salt, Hash: derive(f.Password, salt), VerifiedEmail: f.Email}
	if f.Purpose == "reset" {
		c.RegisteredAt = cred.RegisteredAt
		// Serialize credential replacement with QR claims, including the slot cleanup.
		g.mu.Lock()
		defer g.mu.Unlock()
		err = g.biz.db.Update(func(tx *bolt.Tx) error {
			prefix := f.Email + "/"
			cursor := bucket(tx, "devices").Cursor()
			var keys []string
			for k, _ := cursor.Seek([]byte(prefix)); k != nil && strings.HasPrefix(string(k), prefix); k, _ = cursor.Next() {
				keys = append(keys, string(k))
			}
			for _, k := range keys {
				var d deviceBinding
				if e := load(tx, "devices", k, &d); e != nil {
					return e
				}
				d.Revoked = true
				if e := save(tx, "devices", k, d); e != nil {
					return e
				}
			}
			return publishCredential(g.dir, f.Email, c, true)
		})
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
		return
	}
	if err = publishCredential(g.dir, f.Email, c, false); err != nil {
		if errors.Is(err, os.ErrExist) {
			w.WriteHeader(409)
		} else {
			w.WriteHeader(500)
		}
		return
	}
	respond(w, map[string]string{"token": g.issue(f.Email, c, encode.EncodeToString(random(16)), 90*24*time.Hour), "username": f.Email})
}

// A complete record is published atomically. Registering never replaces an existing account.
func publishCredential(dir, name string, c credential, replace bool) error {
	if erasing(dir, name) {
		return errDenied
	}
	if !replace {
		c.RegisteredAt = time.Now().Unix()
	}
	tmp, err := os.CreateTemp(dir, ".credential-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(c)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	dest := filepath.Join(dir, "user-"+name)
	if replace {
		return os.Rename(tmp.Name(), dest)
	}
	return os.Link(tmp.Name(), dest)
}
func mailLang(lang string) string {
	if strings.HasPrefix(strings.ToLower(lang), "zh") || lang == "" {
		return "zh-CN"
	}
	return "en"
}
