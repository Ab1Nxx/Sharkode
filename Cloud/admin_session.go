package main

import (
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"time"
)

//go:embed admin_login.html
var adminLoginPage []byte

type adminCredential struct {
	Username string
	credential
}

// Sessions expire at a fixed time and become invalid when the service restarts.
func (g *gateway) adminSession(auth adminCredential) http.Handler {
	pages := g.adminHandler()
	type session struct {
		Until time.Time
		Actor operator
	}
	sessions := make(map[[32]byte]session)
	var mu sync.Mutex
	const cookieName = "sharkode_console"
	cookie := func(value string, age int) *http.Cookie {
		return &http.Cookie{Name: cookieName, Value: value, Path: "/manage/", MaxAge: age,
			Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || (host != "127.0.0.1" && host != "localhost") {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.Method == http.MethodPost && (r.Header.Get("X-Sharkode-Admin") != "1" || r.Header.Get("Sec-Fetch-Site") == "cross-site") {
			w.WriteHeader(403)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/session" {
			if auth.Username == "" {
				http.Error(w, "尚未配置管理员", 503)
				return
			}
			if !g.publicBudget(r, "admin-login", 10, 10*time.Minute) {
				http.Error(w, "尝试次数过多，请稍后再试", 429)
				return
			}
			var form struct{ Username, Password string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&form) != nil {
				w.WriteHeader(400)
				return
			}
			actor := operator{Name: auth.Username, Role: "owner"}
			check := auth.credential
			allowed := form.Username == auth.Username
			if !allowed {
				staff, err := g.staff(form.Username)
				if err != nil {
					w.WriteHeader(500)
					return
				}
				if staff.Version > 0 && !staff.Disabled {
					actor = staff.operator
					check = staff.Password
					allowed = true
				}
			}
			digest := derive(form.Password, check.Salt)
			if subtle.ConstantTimeCompare(digest, check.Hash) != 1 || !allowed {
				http.Error(w, "账号或密码不正确", 401)
				return
			}
			token := encode.EncodeToString(random(32))
			now := time.Now()
			mu.Lock()
			for k, until := range sessions {
				if !until.Until.After(now) {
					delete(sessions, k)
				}
			}
			if len(sessions) >= 256 {
				mu.Unlock()
				w.WriteHeader(429)
				return
			}
			sessions[sha256.Sum256([]byte(token))] = session{now.Add(8 * time.Hour), actor}
			mu.Unlock()
			http.SetCookie(w, cookie(token, 28800))
			w.WriteHeader(204)
			return
		}
		c, err := r.Cookie(cookieName)
		valid := false
		var actor operator
		if err == nil {
			id := sha256.Sum256([]byte(c.Value))
			mu.Lock()
			entry := sessions[id]
			valid = entry.Until.After(time.Now())
			actor = entry.Actor
			if !valid || (r.URL.Path == "/logout" && r.Method == http.MethodPost) {
				delete(sessions, id)
			}
			mu.Unlock()
		}
		if r.URL.Path == "/logout" && r.Method == http.MethodPost {
			http.SetCookie(w, cookie("", -1))
			w.WriteHeader(204)
			return
		}
		if valid && actor.Role != "owner" {
			staff, err := g.staff(actor.Name)
			if err != nil {
				w.WriteHeader(500)
				return
			}
			valid = !staff.Disabled && staff.operator == actor
		}
		if !valid {
			if r.URL.Path == "/" && r.Method == http.MethodGet {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Write(adminLoginPage)
				return
			}
			w.WriteHeader(401)
			return
		}
		if !permits(actor, r) {
			w.WriteHeader(403)
			return
		}
		pages.ServeHTTP(w, withOperator(r, actor))
	})
}
