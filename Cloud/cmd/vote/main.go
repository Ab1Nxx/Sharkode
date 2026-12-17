// Standalone campaign service. Only per-option totals and keyed address digests persist.
package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"time"

	bolt "go.etcd.io/bbolt"
)

var choices = [...]int{4, 4, 2, 2, 2}

type totals struct {
	Count uint64                  `json:"count"`
	Votes [len(choices)][4]uint64 `json:"votes"`
}
type result struct {
	totals
	Voted bool `json:"voted"`
}
type poll struct {
	db     *bolt.DB
	secret []byte
}

var meta = []byte("free-v1")
var voters = []byte("free-v1-voters")
var stats = []byte("stats")

func open(file string) (*poll, error) {
	db, e := bolt.Open(file, 0600, &bolt.Options{Timeout: time.Second})
	if e != nil {
		return nil, e
	}
	p := &poll{db: db}
	e = db.Update(func(t *bolt.Tx) error {
		b, err := t.CreateBucketIfNotExists(meta)
		if err != nil {
			return err
		}
		key := []byte("salt")
		if b.Get(key) == nil {
			secret := make([]byte, 32)
			if _, err = rand.Read(secret); err != nil {
				return err
			}
			if err = b.Put(key, secret); err != nil {
				return err
			}
		}
		p.secret = append([]byte(nil), b.Get(key)...)
		_, err = t.CreateBucketIfNotExists(voters)
		return err
	})
	if e != nil {
		db.Close()
		return nil, e
	}
	return p, nil
}

func (p *poll) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.URL.Path != "/vote/api" {
		w.WriteHeader(404)
		return
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	addr, err := netip.ParseAddr(host)
	if err == nil && addr.IsLoopback() {
		addr, err = netip.ParseAddr(r.Header.Get("X-Real-IP"))
	}
	if err != nil || addr.Zone() != "" {
		w.WriteHeader(400)
		return
	}
	h := hmac.New(sha256.New, p.secret)
	h.Write(addr.Unmap().AsSlice())
	key := h.Sum(nil)
	var ballot []*int
	run := p.db.View
	switch r.Method {
	case "GET":
	case "POST":
		if origin := r.Header.Get("Origin"); origin != "" && origin != "https://gateway.example.invalid" {
			w.WriteHeader(403)
			return
		}
		ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if ct != "application/json" {
			w.WriteHeader(415)
			return
		}
		data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 256))
		if e != nil || json.Unmarshal(data, &ballot) != nil || len(ballot) != len(choices) {
			w.WriteHeader(400)
			return
		}
		for i, v := range ballot {
			if v == nil || *v < 0 || *v >= choices[i] {
				w.WriteHeader(400)
				return
			}
		}
		run = p.db.Update
	default:
		w.Header().Set("Allow", "GET, POST")
		w.WriteHeader(405)
		return
	}
	var res result
	code := 200
	err = run(func(tx *bolt.Tx) error {
		b := tx.Bucket(meta)
		seen := tx.Bucket(voters)
		if raw := b.Get(stats); raw != nil {
			if err := json.Unmarshal(raw, &res.totals); err != nil {
				return err
			}
		}
		res.Voted = seen.Get(key) != nil
		if ballot == nil {
			return nil
		}
		if res.Voted {
			code = 409
			return nil
		}
		res.Voted = true
		res.Count++
		for i, v := range ballot {
			res.Votes[i][*v]++
		}
		buf, e := json.Marshal(res.totals)
		if e != nil {
			return e
		}
		if e = b.Put(stats, buf); e != nil {
			return e
		}
		return seen.Put(key, []byte{1})
	})
	if err != nil {
		w.WriteHeader(503)
		return
	}
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(res)
}

func main() {
	path := os.Getenv("VOTE_DB")
	if path == "" {
		log.Fatal("VOTE_DB is required")
	}
	p, e := open(path)
	if e != nil {
		log.Fatal(e)
	}
	defer p.db.Close()
	srv := http.Server{Addr: "127.0.0.1:48708", Handler: p, ReadTimeout: 5 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	if e = srv.ListenAndServe(); !errors.Is(e, http.ErrServerClosed) {
		log.Fatal(e)
	}
}
