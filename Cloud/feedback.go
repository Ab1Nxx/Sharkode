package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	bolt "go.etcd.io/bbolt"
	"image"
	_ "image/jpeg"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const imageCap = 10 << 20

func imageID(id string, n int) string { return fmt.Sprintf("%s/%d", id, n) }
func clearImages(t *bolt.Tx, item supportTicket) {
	b := bucket(t, "feedback-images")
	for i := 0; i < item.Images; i++ {
		b.Delete([]byte(imageID(item.ID, i)))
	}
}
func (g *gateway) feedbackImage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	key := r.URL.Query().Get("key")
	if !regexp.MustCompile("^[0-9a-f]{16}/[0-2]$").MatchString(key) {
		w.WriteHeader(400)
		return
	}
	var data []byte
	g.biz.db.View(func(t *bolt.Tx) error { data = bytes.Clone(bucket(t, "feedback-images").Get([]byte(key))); return nil })
	if data == nil {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Write(data)
}
func (g *gateway) feedback(w http.ResponseWriter, r *http.Request) {
	u := g.principal(r)
	if u == "" || deviceScope(r) != "" {
		w.WriteHeader(401)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if strings.HasSuffix(r.URL.Path, "/history") {
		rows := []supportTicket{}
		e := g.biz.db.View(func(t *bolt.Tx) error {
			c := bucket(t, "support").Cursor()
			for k, v := c.Last(); k != nil && len(rows) < 50; k, v = c.Prev() {
				var x supportTicket
				if e := json.Unmarshal(v, &x); e != nil {
					return e
				}
				if x.Owner == u {
					rows = append(rows, x)
				}
			}
			return nil
		})
		if e != nil {
			w.WriteHeader(500)
			return
		}
		respond(w, rows)
		return
	}
	if !g.publicBudget(r, "phone-feedback", 5, time.Hour) {
		w.WriteHeader(429)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 3*imageCap+65536)
	mr, e := r.MultipartReader()
	if e != nil {
		w.WriteHeader(400)
		return
	}
	var msg, contact string
	var images [][]byte
	for {
		p, e := mr.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil {
			w.WriteHeader(400)
			return
		}
		limit := 8192
		if p.FormName() == "image" {
			limit = imageCap
			if len(images) >= 3 {
				w.WriteHeader(400)
				return
			}
		}
		b, e := io.ReadAll(io.LimitReader(p, int64(limit+1)))
		if e != nil || len(b) > limit {
			w.WriteHeader(413)
			return
		}
		switch p.FormName() {
		case "message":
			msg = strings.TrimSpace(string(b))
		case "contact":
			contact = strings.TrimSpace(string(b))
		case "image":
			c, f, e := image.DecodeConfig(bytes.NewReader(b))
			if e != nil || f != "jpeg" || int64(c.Width)*int64(c.Height) > 32000000 {
				w.WriteHeader(400)
				return
			}
			images = append(images, b)
		default:
			w.WriteHeader(400)
			return
		}
	}
	if msg == "" || !utf8.ValidString(msg) || utf8.RuneCountInString(msg) > 2000 || len(contact) > 254 || (contact != "" && normalizedEmail(contact) == "" && !regexp.MustCompile(`^\+?[0-9][0-9 ()-]{4,25}[0-9]$`).MatchString(contact)) {
		w.WriteHeader(400)
		return
	}
	e = g.biz.db.Update(func(t *bolt.Tx) error {
		b := bucket(t, "support")
		ib := bucket(t, "feedback-images")
		if b.Stats().KeyN >= 10000 || ib.Stats().LeafAlloc > 512<<20 {
			return errInboxFull
		}
		n, e := b.NextSequence()
		if e != nil {
			return e
		}
		id := fmt.Sprintf("%016x", n)
		for i, img := range images {
			if e := ib.Put([]byte(imageID(id, i)), img); e != nil {
				return e
			}
		}
		return save(t, "support", id, supportTicket{ID: id, Owner: u, Message: msg, Email: contact, At: time.Now().Unix(), Images: len(images)})
	})
	if errors.Is(e, errInboxFull) {
		w.WriteHeader(503)
		return
	}
	if e != nil {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(204)
}
