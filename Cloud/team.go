package main

import (
	"context"
	"encoding/json"
	"errors"
	bolt "go.etcd.io/bbolt"
	"net/http"
	"regexp"
	"strings"
)

type operator struct {
	Name, Role string
	Version    int
}
type staffRecord struct {
	operator
	Disabled bool
	Password credential
}
type staffView struct {
	operator
	Disabled bool
}
type identityKey struct{}

func who(r *http.Request) operator { a, _ := r.Context().Value(identityKey{}).(operator); return a }
func withOperator(r *http.Request, a operator) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), identityKey{}, a))
}

var staffName = regexp.MustCompile("^[a-z][a-z0-9._-]{2,39}$")

func staffRole(role string) bool { return role == "support" || role == "editor" || role == "reviewer" }
func (g *gateway) staff(name string) (s staffRecord, err error) {
	if g.biz == nil {
		return
	}
	err = g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "staff", name, &s) })
	return
}
func permits(a operator, r *http.Request) bool {
	if a.Role == "owner" {
		return true
	}
	path := r.URL.Path
	if a.Role == "support" && path == "/api/support/image" {
		return r.Method == "GET"
	}
	if a.Role == "support" && path == "/api/support" {
		return r.Method == "GET" || r.Method == "POST"
	}
	if r.Method == "GET" {
		if path == "/" {
			return r.URL.Query().Get("view") == ""
		}
		if path == "/api/me" || path == "/console.js" || path == "/workbench.js" {
			return true
		}
		if (a.Role == "editor" || a.Role == "reviewer") && strings.HasPrefix(path, "/assets/") {
			return true
		}
		if a.Role == "support" {
			return path == "/api/accounts" || strings.HasPrefix(path, "/api/accounts/") || path == "/api/records/devices"
		}
	}
	return (a.Role == "editor" || a.Role == "reviewer") && path == "/api/editorial" && (r.Method == "GET" || r.Method == "POST")
}
func (g *gateway) team(w http.ResponseWriter, r *http.Request) {
	actor := who(r)
	if r.Method == "GET" {
		rows := []staffView{{operator: actor}}
		err := g.biz.db.View(func(tx *bolt.Tx) error {
			return bucket(tx, "staff").ForEach(func(_, v []byte) error {
				var s staffRecord
				if err := json.Unmarshal(v, &s); err != nil {
					return err
				}
				rows = append(rows, staffView{s.operator, s.Disabled})
				return nil
			})
		})
		if err != nil {
			w.WriteHeader(500)
			return
		}
		respond(w, rows)
		return
	}
	var in struct {
		Name, Role, Password string
		Disabled             bool
		Version              int
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || !staffName.MatchString(in.Name) || strings.EqualFold(in.Name, actor.Name) || !staffRole(in.Role) || in.Version < 0 || ((in.Version == 0 || in.Password != "") && (len(in.Password) < 14 || len(in.Password) > 128)) {
		http.Error(w, "检查成员名、角色和密码（14 至 128 字节）", 400)
		return
	}
	var updated credential
	if in.Password != "" {
		updated.Salt = random(16)
		updated.Hash = derive(in.Password, updated.Salt)
	}
	err := g.biz.db.Update(func(tx *bolt.Tx) error {
		var s staffRecord
		if err := load(tx, "staff", in.Name, &s); err != nil {
			return err
		}
		if s.Version != in.Version {
			return errConflict
		}
		if s.Version == 0 && bucket(tx, "staff").Stats().KeyN >= 250 {
			return errLimit
		}
		s.operator = operator{in.Name, in.Role, in.Version + 1}
		s.Disabled = in.Disabled
		if updated.Salt != nil {
			s.Password = updated
		}
		if err := save(tx, "staff", in.Name, s); err != nil {
			return err
		}
		action := "设置成员角色 " + in.Role
		if in.Disabled {
			action = "停用成员"
		}
		return writeAudit(tx, actor.Name, action, in.Name)
	})
	teamResult(w, err)
}
func teamResult(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		w.WriteHeader(204)
	case errors.Is(err, errConflict):
		http.Error(w, "记录已更新，请刷新后再试", 409)
	case errors.Is(err, errDenied):
		http.Error(w, "无权执行此操作", 403)
	case errors.Is(err, errLimit):
		http.Error(w, "超过记录上限", 422)
	default:
		http.Error(w, "保存失败", 500)
	}
}
