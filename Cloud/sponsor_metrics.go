package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/bits"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Sponsor traffic must not take slots from login or verification limits.
type sponsorBudget struct {
	sync.Mutex
	minute   int64
	requests map[string]int
}

func (b *sponsorBudget) allow(r *http.Request, now time.Time) bool {
	addr := requestAddress(r)
	b.Lock()
	defer b.Unlock()
	if b.minute != now.Unix()/60 || b.requests == nil {
		b.minute = now.Unix() / 60
		b.requests = map[string]int{}
	}
	if b.requests[addr] >= 240 || len(b.requests) >= 10000 && b.requests[addr] == 0 {
		return false
	}
	b.requests[addr]++
	return true
}

func (g *gateway) sponsorProof(page, id string) string {
	m := hmac.New(sha256.New, g.signing)
	m.Write([]byte("homepage/" + page + "/" + id))
	return encode.EncodeToString(m.Sum(nil)[:16])
}

type sponsorHit struct {
	ID, Page, Proof, Visitor string
	Home, Timer, Sampled     bool
	VisibleMS                int
	Click                    int // zero for the impression, otherwise a 1-based click number on this page
}

func (g *gateway) sponsorEvent(w http.ResponseWriter, r *http.Request) {
	var hit sponsorHit
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		w.WriteHeader(403)
		return
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&hit) != nil ||
		(hit.ID != "" && !resourceID.MatchString(hit.ID)) || hit.VisibleMS < 0 || hit.VisibleMS > maxVisibleMS || (hit.Timer && (hit.Click != 0 || hit.ID == "")) || (hit.ID == "" && (hit.Click != 0 || hit.VisibleMS != 0)) || len(hit.Visitor) != 32 || !resourceID.MatchString(hit.Visitor) || hit.Click < 0 || hit.Click > 64 {
		w.WriteHeader(400)
		return
	}
	stamp, nonce, _ := strings.Cut(hit.Page, ".")
	issued, err := strconv.ParseInt(stamp, 10, 64)
	now := time.Now()
	if err != nil || len(nonce) != 22 || !resourceID.MatchString(nonce) || issued > now.Unix() || issued < now.Unix()-86400 ||
		!hmac.Equal([]byte(hit.Proof), []byte(g.sponsorProof(hit.Page, hit.ID))) {
		w.WriteHeader(403)
		return
	}
	if r.Header.Get("DNT") == "1" || r.Header.Get("Sec-GPC") == "1" || automatedAgent.MatchString(r.UserAgent()) || r.Header.Get("Sec-Purpose") == "prefetch" {
		w.WriteHeader(204)
		return
	}
	if hit.VisibleMS > int((now.Unix()-issued+1)*1000) {
		w.WriteHeader(400)
		return
	}
	ip, device := g.audienceSource(r)
	if !g.sponsorTraffic.allow(r, now) {
		w.WriteHeader(429)
		return
	}
	viewer := g.sponsorProof("visitor", hit.Visitor)
	err = g.biz.db.Update(func(tx *bolt.Tx) error {
		if hit.ID == "" {
			return recordAudience(tx, now, hit, viewer, ip, device)
		}
		var a sponsor
		if err := load(tx, "sponsors", hit.ID, &a); err != nil {
			return err
		}
		if !a.active(now.Unix()) {
			return nil
		}
		if !hit.Timer {
			if e := recordSponsorHit(tx, now, hit, viewer); e != nil {
				return e
			}
		}
		if !hit.Sampled {
			return nil
		}
		return recordAudience(tx, now, hit, viewer, ip, device)
	})
	if err != nil {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(204)
}

// One record per placement, page and Beijing date. An early click proves visibility.
// A bit per click makes delivery idempotent even when fetch requests arrive out of order.
func recordSponsorHit(tx *bolt.Tx, now time.Time, hit sponsorHit, viewer string) error {
	today := now.UTC().Add(8 * time.Hour)
	pages := bucket(tx, "sponsor-pages")
	d := []byte(today.Format(time.DateOnly))
	day := pages.Bucket(d)
	if day == nil {
		cutoff := today.AddDate(0, 0, -89).Format(time.DateOnly)
		for k, _ := pages.Cursor().First(); k != nil && string(k) < cutoff; k, _ = pages.Cursor().First() {
			if e := pages.DeleteBucket(k); e != nil {
				return e
			}
		}
		var err error
		if day, err = pages.CreateBucket(d); err != nil {
			return err
		}
	}
	key := []byte(hit.ID + "/" + hit.Page)
	old := day.Get(key)
	var mask uint64
	if len(old) > 0 {
		if len(old) != 30 {
			return errors.New("invalid sponsor record")
		}
		if hit.Click == 0 || string(old[8:]) != viewer {
			return nil
		}
		mask = binary.BigEndian.Uint64(old)
	}
	if hit.Click > 0 {
		mask |= uint64(1) << (hit.Click - 1)
	}
	return day.Put(key, append(binary.BigEndian.AppendUint64(nil, mask), viewer...))
}

type sponsorStats struct{ Views, Clicks, Viewers, Clickers int }
type sponsorRow struct {
	Audience    audienceStats
	SharedUntil int64
	Ad          sponsor
	Total       sponsorStats
	Days        map[string]sponsorStats
}
type sponsorCounter struct {
	stats    sponsorStats
	visitors map[string]bool
}

func (c *sponsorCounter) add(id string, n int) {
	if c.visitors == nil {
		c.visitors = make(map[string]bool)
	}
	clicked, seen := c.visitors[id]
	if !seen {
		c.stats.Viewers++
	}
	if !clicked && n > 0 {
		c.stats.Clickers++
	}
	c.visitors[id] = clicked || n > 0
	c.stats.Views++
	c.stats.Clicks += n
}
func (g *gateway) sponsorReport(w http.ResponseWriter, r *http.Request) {
	if who(r).Role != "owner" {
		w.WriteHeader(403)
		return
	}
	g.readSponsors(w, r, "", "")
}
func (g *gateway) readSponsors(w http.ResponseWriter, r *http.Request, only, token string) {
	span, end, ok := reportWindow(w, r)
	if !ok {
		return
	}
	start := end.AddDate(0, 0, 1-span)
	today, _ := time.Parse(time.DateOnly, routeDay())
	if start.Before(today.AddDate(0, 0, -89)) {
		http.Error(w, "广告数据可查询最近 90 天", 400)
		return
	}
	rows := []sponsorRow{}
	days := []string{}
	var all sponsorCounter
	var audience audienceCount
	var since int64
	site, home, ips := map[string]bool{}, map[string]bool{}, map[string]bool{}
	err := g.biz.db.View(func(tx *bolt.Tx) error {
		if only != "" && !g.validGrant(tx, only, token) {
			return errConflict
		}
		if e := load(tx, "settings", "audience-start", &since); e != nil {
			return e
		}
		list, err := sponsors(tx)
		if err != nil {
			return err
		}
		index := map[string]int{}
		counts := make([]audienceCount, len(list))
		totals := make([]sponsorCounter, len(list))
		for _, a := range list {
			if only != "" && only != a.ID {
				continue
			}
			index[a.ID] = len(rows)
			var grant adGrant
			if err := load(tx, "settings", "ad-grant/"+a.ID, &grant); err != nil {
				return err
			}
			rows = append(rows, sponsorRow{Ad: a, SharedUntil: grant.Until, Days: map[string]sponsorStats{}})
		}
		for i := 0; i < span; i++ {
			date := start.AddDate(0, 0, i).Format(time.DateOnly)
			days = append(days, date)
			meta := bucket(tx, audienceTable).Bucket([]byte(date))
			if meta != nil && only == "" {
				if e := meta.ForEach(func(k, v []byte) error {
					if len(k) > 2 && len(v) > 0 {
						switch k[0] {
						case 'v':
							site[string(k)] = true
							if v[0] == 1 {
								home[string(k)] = true
							}
						case 'i':
							ips[string(k)] = true
						}
					}
					return nil
				}); e != nil {
					return e
				}
			}
			b := bucket(tx, "sponsor-pages").Bucket([]byte(date))
			if b == nil {
				continue
			}
			daily := make([]sponsorCounter, len(rows))
			if err := b.ForEach(func(k, v []byte) error {
				id, _, _ := strings.Cut(string(k), "/")
				if only != "" && id != only {
					return nil
				}
				idx, known := index[id]
				if !known || len(v) != 30 {
					return errors.New("invalid sponsor record")
				}
				viewer := string(v[8:])
				n := bits.OnesCount64(binary.BigEndian.Uint64(v))
				if meta != nil {
					value := meta.Get(append([]byte("a/"), k...))
					counts[idx].add(viewer, value)
					audience.add(viewer, value)
				}
				daily[idx].add(viewer, n)
				totals[idx].add(viewer, n)
				all.add(viewer, n)
				return nil
			}); err != nil {
				return err
			}
			for j, d := range daily {
				if d.stats.Views > 0 {
					rows[j].Days[date] = d.stats
				}
			}
		}
		for i := range rows {
			rows[i].Total = totals[i].stats
			rows[i].Audience = counts[i].audienceStats
		}
		return nil
	})
	if err == errConflict {
		w.WriteHeader(403)
		return
	}
	if err != nil {
		http.Error(w, "统计读取失败", 500)
		return
	}
	if only != "" {
		if len(rows) != 1 {
			w.WriteHeader(403)
			return
		}
		row := rows[0]
		respond(w, map[string]any{"name": row.Ad.Name, "days": days, "daily": row.Days, "total": row.Total, "audience": row.Audience, "since": since, "until": row.SharedUntil})
		return
	}
	respond(w, map[string]any{"site": len(site), "home": len(home), "siteIPs": len(ips), "since": since, "audience": audience.audienceStats, "rows": rows, "days": days, "total": all.stats, "now": time.Now().Unix()})
}
