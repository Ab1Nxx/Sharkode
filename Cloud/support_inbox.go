package main

import (
	"encoding/json"
	"errors"
	"fmt"
	bolt "go.etcd.io/bbolt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type supportTicket struct {
	ID, Email, Message string
	At                 int64
	Owner, Reply       string
	Images             int
	Closed             bool
}

var errInboxFull = errors.New("support inbox at capacity")

func (g *gateway) submitSupport(w http.ResponseWriter, r *http.Request) {
	if g.biz == nil {
		w.WriteHeader(503)
		return
	}
	if !g.publicBudget(r, "support", 5, time.Hour) {
		w.WriteHeader(429)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if r.ParseForm() != nil {
		w.WriteHeader(400)
		return
	}
	email := normalizedEmail(r.PostForm.Get("email"))
	message := strings.TrimSpace(r.PostForm.Get("message"))
	if email == "" || utf8.RuneCountInString(message) < 3 || utf8.RuneCountInString(message) > 2000 || !utf8.ValidString(message) {
		w.WriteHeader(400)
		return
	}
	if r.PostForm.Get("website") != "" {
		w.WriteHeader(400)
		return
	}
	err := g.biz.db.Update(func(t *bolt.Tx) error {
		b := bucket(t, "support")
		if b.Stats().KeyN >= 10000 {
			return errInboxFull
		}
		n, e := b.NextSequence()
		if e != nil {
			return e
		}
		id := fmt.Sprintf("%016x", n)
		return save(t, "support", id, supportTicket{ID: id, Email: email, Message: message, At: time.Now().Unix()})
	})
	if err != nil {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/support/?sent=1#contact", 303)
}
func (g *gateway) supportInbox(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "POST" {
		var f struct{ ID, Reply string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&f) != nil || len(f.ID) != 16 {
			w.WriteHeader(400)
			return
		}
		if e := g.biz.db.Update(func(t *bolt.Tx) error {
			var item supportTicket
			if e := load(t, "support", f.ID, &item); e != nil {
				return e
			}
			if item.Owner != "" {
				if f.Reply != "" {
					item.Reply = strings.TrimSpace(f.Reply)
					if item.Reply == "" || utf8.RuneCountInString(item.Reply) > 2000 {
						return errors.New("invalid reply")
					}
				} else {
					item.Closed = true
					clearImages(t, item)
					item.Images = 0
				}
				if e := save(t, "support", f.ID, item); e != nil {
					return e
				}
				return writeAudit(t, who(r).Name, "处理手机反馈", f.ID)
			}
			if e := bucket(t, "support").Delete([]byte(f.ID)); e != nil {
				return e
			}
			return writeAudit(t, who(r).Name, "关闭支持请求", f.ID)
		}); e != nil {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
		return
	}
	list := []supportTicket{}
	e := g.biz.db.View(func(t *bolt.Tx) error {
		c := bucket(t, "support").Cursor()
		for k, v := c.First(); k != nil && len(list) < 100; k, v = c.Next() {
			var row supportTicket
			if e := json.Unmarshal(v, &row); e != nil {
				return e
			}
			if !row.Closed {
				list = append(list, row)
			}
		}
		return nil
	})
	if e != nil {
		w.WriteHeader(500)
		return
	}
	respond(w, list)
}
