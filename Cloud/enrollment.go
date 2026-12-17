package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	bolt "go.etcd.io/bbolt"
	"net"
	"net/http"
	"os"

	"strings"
	"time"
)

type invitation struct {
	Device       string
	Claim, Poll  [32]byte
	Expires      time.Time
	Owner, Token string
}

func requestAddress(r *http.Request) string {
	addr, _, _ := net.SplitHostPort(r.RemoteAddr)
	if (addr == "127.0.0.1" || addr == "::1") && net.ParseIP(r.Header.Get("X-Real-IP")) != nil {
		addr = r.Header.Get("X-Real-IP")
	}
	return addr
}
func (g *gateway) publicBudget(r *http.Request, category string, limit int, period time.Duration) bool {
	addr := requestAddress(r)
	key := category + "/" + addr
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.public == nil {
		g.public = map[string][]time.Time{}
	}
	if len(g.public) > 2048 {
		for k, ts := range g.public {
			if len(ts) == 0 || now.Sub(ts[len(ts)-1]) > 24*time.Hour {
				delete(g.public, k)
			}
		}
		if len(g.public) > 2048 && g.public[key] == nil {
			return false
		}
	}
	recent := g.public[key][:0]
	for _, t := range g.public[key] {
		if now.Sub(t) < period {
			recent = append(recent, t)
		}
	}
	if len(recent) >= limit {
		return false
	}
	g.public[key] = append(recent, now)
	return true
}
func (g *gateway) signup(w http.ResponseWriter, r *http.Request) {
	if !g.publicBudget(r, "signup", 10, time.Hour) {
		w.WriteHeader(429)
		return
	}
	var b struct{ Username, Password string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&b) != nil || strings.Contains(b.Username, "@") || strings.HasPrefix(strings.ToLower(b.Username), "apple-") || !nameOK.MatchString(b.Username) || len(b.Username) < 3 || len(b.Username) > 48 || len(b.Password) < 8 || len(b.Password) > 256 {
		w.WriteHeader(400)
		return
	}
	select {
	case g.auth <- struct{}{}:
		defer func() { <-g.auth }()
	default:
		w.WriteHeader(429)
		return
	}
	salt := random(16)
	c := credential{Salt: salt, Hash: derive(b.Password, salt)}
	if e := publishCredential(g.dir, b.Username, c, false); e != nil {
		if os.IsExist(e) {
			w.WriteHeader(409)
		} else {
			w.WriteHeader(500)
		}
		return
	}
	respond(w, map[string]string{"token": g.issue(b.Username, c, encode.EncodeToString(random(16)), 90*24*time.Hour)})
}
func (g *gateway) begin(w http.ResponseWriter, r *http.Request) {
	if !g.publicBudget(r, "bind", 30, 10*time.Minute) {
		w.WriteHeader(429)
		return
	}
	var b struct{ Device string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&b) != nil || !deviceOK.MatchString(b.Device) {
		w.WriteHeader(400)
		return
	}
	claim, poll := encode.EncodeToString(random(32)), encode.EncodeToString(random(32))
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.grants == nil {
		g.grants = map[[32]byte]*invitation{}
	}
	for k, v := range g.grants {
		if time.Now().After(v.Expires) {
			delete(g.grants, k)
		}
	}
	if len(g.grants) > 512 {
		w.WriteHeader(429)
		return
	}
	v := &invitation{Device: strings.ToLower(b.Device), Claim: sha256.Sum256([]byte(claim)), Poll: sha256.Sum256([]byte(poll)), Expires: time.Now().Add(5 * time.Minute)}
	g.grants[v.Claim] = v
	g.grants[v.Poll] = v
	respond(w, map[string]string{"claim": claim, "poll": poll})
}
func (g *gateway) complete(w http.ResponseWriter, r *http.Request) {
	var b struct{ Secret, Device string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&b) != nil {
		w.WriteHeader(400)
		return
	}
	isClaim := r.URL.Path == "/v1/enroll/claim"
	owner := ""
	if isClaim {
		owner = g.principal(r)
		if owner == "" || deviceScope(r) != "" {
			w.WriteHeader(401)
			return
		}
	}
	key := sha256.Sum256([]byte(b.Secret))
	g.mu.Lock()
	defer g.mu.Unlock()
	if isClaim && g.principal(r) != owner {
		w.WriteHeader(401)
		return
	}
	v := g.grants[key]
	if v == nil || time.Now().After(v.Expires) || v.Device != strings.ToLower(b.Device) {
		w.WriteHeader(410)
		return
	}
	// A QR can outlive its device binding within the invitation's five-minute lifetime.
	if v.Owner != "" && g.biz != nil {
		var d deviceBinding
		err := g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "devices", v.Owner+"/"+v.Device, &d) })
		if err != nil {
			w.WriteHeader(500)
			return
		}
		if d.Revoked || d.Fingerprint != fingerprint(v.Token) {
			w.WriteHeader(410)
			return
		}
	}
	if isClaim {
		if key != v.Claim {
			w.WriteHeader(403)
			return
		}
		if v.Owner != "" && v.Owner != owner {
			w.WriteHeader(409)
			return
		}
		if v.Owner == "" {
			c, e := g.user(owner)
			if e != nil {
				w.WriteHeader(401)
				return
			}
			token := g.issue(owner, c, "dev."+v.Device+"."+encode.EncodeToString(random(16)), 5*365*24*time.Hour)
			if g.biz != nil {
				if e := g.biz.db.Update(func(t *bolt.Tx) error { return bindDevice(t, owner, v.Device, token) }); e != nil {
					if errors.Is(e, errLimit) {
						http.Error(w, "device_limit", 402)
					} else if errors.Is(e, errDenied) {
						w.WriteHeader(403)
					} else {
						w.WriteHeader(500)
					}
					return
				}
			}
			v.Owner = owner
			v.Token = token
		}
		w.WriteHeader(204)
		return
	}
	if key != v.Poll {
		w.WriteHeader(403)
		return
	}
	if v.Owner == "" {
		w.WriteHeader(204)
		return
	}
	respond(w, map[string]string{"username": v.Owner, "token": v.Token})
}
func deviceScope(r *http.Request) string {
	parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ":")
	if len(parts) != 4 {
		return ""
	}
	kind := strings.Split(parts[2], ".")
	if len(kind) == 3 && kind[0] == "dev" {
		return kind[1]
	}
	return ""
}
