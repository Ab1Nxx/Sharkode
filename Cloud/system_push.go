package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	bolt "go.etcd.io/bbolt"
	"net/http"
	"strings"
	"time"
)

type noticeSub struct{ Owner, Token, Environment string }
type noticeJob struct {
	Revision                                  uint64
	Total, Claimed, Accepted, Failed, Skipped int
}

func (g *gateway) noticeSubscription(w http.ResponseWriter, r *http.Request) {
	u := g.principal(r)
	if u == "" || deviceScope(r) != "" {
		w.WriteHeader(401)
		return
	}
	var f struct{ Install, Token, Environment, Op string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&f) != nil || !watchID.MatchString(f.Install) {
		w.WriteHeader(400)
		return
	}
	if f.Op == "enable" && !g.publicBudget(r, "system-push-enroll", 20, time.Hour) {
		w.WriteHeader(429)
		return
	}
	enabled := false
	err := g.biz.db.Update(func(t *bolt.Tx) error {
		var old noticeSub
		if e := load(t, "notice-subs", f.Install, &old); e != nil {
			return e
		}
		switch f.Op {
		case "status":
			enabled = old.Owner == u
		case "disable":
			if old.Owner == u {
				return bucket(t, "notice-subs").Delete([]byte(f.Install))
			}
		case "enable":
			if !pushToken.MatchString(f.Token) || (f.Environment != "development" && f.Environment != "production") {
				return errConflict
			}
			var stale [][]byte
			owned := 0
			if e := bucket(t, "notice-subs").ForEach(func(k, v []byte) error {
				var x noticeSub
				if e := json.Unmarshal(v, &x); e != nil {
					return e
				}
				if string(k) != f.Install {
					if x.Token == f.Token && x.Environment == f.Environment {
						stale = append(stale, bytes.Clone(k))
					} else if x.Owner == u {
						owned++
					}
				}
				return nil
			}); e != nil {
				return e
			}
			if owned >= 32 {
				return errConflict
			}
			for _, k := range stale {
				if e := bucket(t, "notice-subs").Delete(k); e != nil {
					return e
				}
			}
			enabled = true
			return save(t, "notice-subs", f.Install, noticeSub{u, f.Token, f.Environment})
		default:
			return errConflict
		}
		return nil
	})
	if err != nil {
		teamResult(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, map[string]bool{"enabled": enabled})
}
func (g *gateway) noticeCampaign(w http.ResponseWriter, r *http.Request) {
	var f struct{ Revision uint64 }
	if r.Method == "POST" && json.NewDecoder(http.MaxBytesReader(w, r.Body, 256)).Decode(&f) != nil {
		w.WriteHeader(400)
		return
	}
	var j noticeJob
	count := 0
	err := g.biz.db.Update(func(t *bolt.Tx) error {
		var n phoneAnnouncement
		if e := load(t, "settings", "phone-announcement", &n); e != nil {
			return e
		}
		key := fmt.Sprint(n.Revision)
		if e := load(t, "notice-jobs", key, &j); e != nil {
			return e
		}
		count = bucket(t, "notice-subs").Stats().KeyN
		if r.Method == "GET" {
			return nil
		}
		if !n.Active || n.Revision != f.Revision || j.Revision != 0 || count == 0 {
			return errConflict
		}
		if e := enqueueAnnouncement(t, n); e != nil {
			return e
		}
		if e := load(t, "notice-jobs", key, &j); e != nil {
			return e
		}
		return writeAudit(t, who(r).Name, "排队发送系统通知", n.Title)
	})
	if err != nil {
		teamResult(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, map[string]any{"subscribed": count, "job": j})
}

func enqueueAnnouncement(t *bolt.Tx, n phoneAnnouncement) error {
	key := fmt.Sprint(n.Revision)
	var j noticeJob
	if e := load(t, "notice-jobs", key, &j); e != nil {
		return e
	}
	if j.Revision != 0 {
		return nil
	}
	j = noticeJob{Revision: n.Revision}
	if e := bucket(t, "notice-subs").ForEach(func(k, v []byte) error {
		var s noticeSub
		if e := json.Unmarshal(v, &s); e != nil {
			return e
		}
		j.Total++
		return save(t, "notice-queue", key+"/"+string(k), s.Owner)
	}); e != nil {
		return e
	}
	if e := save(t, "notice-jobs", key, j); e != nil {
		return e
	}
	return nil
}

// Claim once before network I/O. A crash may leave an unconfirmed claim, never a replay.
func (g *gateway) dispatchNotice() error {
	has := false
	if e := g.biz.db.View(func(t *bolt.Tx) error { k, _ := bucket(t, "notice-queue").Cursor().First(); has = k != nil; return nil }); e != nil || !has {
		return e
	}
	var n phoneAnnouncement
	var s noticeSub
	var key, install string
	e := g.biz.db.Update(func(t *bolt.Tx) error {
		b := bucket(t, "notice-queue")
		k, v := b.Cursor().First()
		if k == nil {
			return nil
		}
		parts := strings.SplitN(string(k), "/", 2)
		if len(parts) != 2 {
			return fmt.Errorf("bad notice key")
		}
		key, install = parts[0], parts[1]
		var owner string
		if e := json.Unmarshal(v, &owner); e != nil {
			return e
		}
		var j noticeJob
		if e := load(t, "notice-jobs", key, &j); e != nil {
			return e
		}
		if e := load(t, "settings", "phone-announcement", &n); e != nil {
			return e
		}
		if e := load(t, "notice-subs", install, &s); e != nil {
			return e
		}
		if !n.Active || n.Revision != j.Revision || owner != s.Owner {
			j.Skipped++
			s.Token = ""
		} else {
			j.Claimed++
		}
		if e := b.Delete(k); e != nil {
			return e
		}
		return save(t, "notice-jobs", key, j)
	})
	if e != nil || s.Token == "" {
		return e
	}
	deliver := g.deliverNotice
	if deliver == nil {
		deliver = sendNoticeAPNs
	}
	status := deliver(n, s, key)
	return g.biz.db.Update(func(t *bolt.Tx) error {
		var j noticeJob
		if e := load(t, "notice-jobs", key, &j); e != nil {
			return e
		}
		if status == 200 {
			j.Accepted++
		} else {
			j.Failed++
		}
		if status == 410 {
			var latest noticeSub
			if e := load(t, "notice-subs", install, &latest); e != nil {
				return e
			}
			if latest == s {
				if e := bucket(t, "notice-subs").Delete([]byte(install)); e != nil {
					return e
				}
			}
		}
		return save(t, "notice-jobs", key, j)
	})
}

func sendNoticeAPNs(n phoneAnnouncement, s noticeSub, key string) int {
	auth, e := pushAuth()
	status := 0
	if e == nil {
		origin := "https://api.push.apple.com"
		if s.Environment == "development" {
			origin = "https://api.sandbox.push.apple.com"
		}
		preview := []rune(n.Body)
		if len(preview) > 160 {
			preview = append(preview[:159], '…')
		}
		payload, _ := json.Marshal(map[string]any{"aps": map[string]any{"alert": map[string]string{"title": n.Title, "body": string(preview)}}, "systemNotice": n.Revision})
		req, _ := http.NewRequest("POST", origin+"/3/device/"+s.Token, bytes.NewReader(payload))
		req.Header.Set("authorization", "bearer "+auth)
		req.Header.Set("apns-topic", "org.example.community.mobile")
		req.Header.Set("apns-push-type", "alert")
		req.Header.Set("apns-collapse-id", "system-"+key)
		req.Header.Set("apns-expiration", "0")
		if res, er := (&http.Client{Timeout: 8 * time.Second}).Do(req); er == nil {
			status = res.StatusCode
			res.Body.Close()
		}
	}
	return status
}
