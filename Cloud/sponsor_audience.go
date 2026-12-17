package main

import (
	"crypto/hmac"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

const audienceTable = "sponsor-audience"
const maxVisibleMS = 1800000

var automatedAgent = regexp.MustCompile("(?i)bot\\b|bot/|crawler|spider|headlesschrome|lighthouse|curl/|wget/|python-requests|preview/|facebookexternalhit|bingpreview|slurp|monitoring")
var mobileAgent = regexp.MustCompile("(?i)android|iphone|ipad|mobile|ipod")

// Use separate, domain-separated keyed digests for visitors and network addresses.
func (g *gateway) audienceSource(r *http.Request) (string, byte) {
	ip := ""
	if a := net.ParseIP(requestAddress(r)); a != nil {
		ip = g.sponsorProof("network", a.String())
	}
	device := byte('d')
	if mobileAgent.MatchString(r.UserAgent()) || r.Header.Get("Sec-CH-UA-Mobile") == "?1" {
		device = 'm'
	}
	if r.UserAgent() == "" {
		device = '?'
	}
	return ip, device
}

func audienceDay(tx *bolt.Tx, now time.Time) (*bolt.Bucket, error) {
	root := bucket(tx, audienceTable)
	date := now.UTC().Add(8 * time.Hour)
	key := []byte(date.Format(time.DateOnly))
	if day := root.Bucket(key); day != nil {
		return day, nil
	}
	cutoff := date.AddDate(0, 0, -89).Format(time.DateOnly)
	for k, _ := root.Cursor().First(); k != nil && string(k) < cutoff; k, _ = root.Cursor().First() {
		if err := root.DeleteBucket(k); err != nil {
			return nil, err
		}
	}
	if bucket(tx, "settings").Get([]byte("audience-start")) == nil {
		if err := save(tx, "settings", "audience-start", now.Unix()); err != nil {
			return nil, err
		}
	}
	return root.CreateBucket(key)
}

func recordAudience(tx *bolt.Tx, now time.Time, hit sponsorHit, viewer, ip string, device byte) error {
	day, err := audienceDay(tx, now)
	if err != nil {
		return err
	}
	if hit.ID != "" {
		key := []byte(hit.ID + "/" + hit.Page)
		// Ignore updates from a different browser and late timers after midnight.
		pages := bucket(tx, "sponsor-pages").Bucket([]byte(now.UTC().Add(8 * time.Hour).Format(time.DateOnly)))
		if pages == nil {
			return nil
		}
		row := pages.Get(key)
		if len(row) != 30 || string(row[8:]) != viewer {
			return nil
		}
		meta := []byte("a/" + string(key))
		old := day.Get(meta)
		if len(old) > 0 {
			if hit.VisibleMS <= int(binary.BigEndian.Uint32(old)) {
				return nil
			}
			value := append([]byte(nil), old...)
			binary.BigEndian.PutUint32(value, uint32(hit.VisibleMS))
			return day.Put(meta, value)
		}
		if hit.Timer {
			return nil
		}
		value := append(binary.BigEndian.AppendUint32(nil, uint32(hit.VisibleMS)), device)
		if err = day.Put(meta, append(value, ip...)); err != nil {
			return err
		}
	}
	if ip != "" {
		if err = day.Put([]byte("i/"+ip), []byte{1}); err != nil {
			return err
		}
	}
	k := []byte("v/" + viewer)
	if old := day.Get(k); len(old) > 0 && (old[0] == 1 || !hit.Home && hit.ID == "") {
		return nil
	}
	home := byte(0)
	if hit.Home || hit.ID != "" {
		home = 1
	}
	return day.Put(k, []byte{home})
}

type audienceStats struct {
	IPs, Mobile, Desktop, Unknown, Timed, Reached int
	VisibleMS                                     int64
}
type audienceCount struct {
	audienceStats
	networks, visitors map[string]bool
}

func (a *audienceCount) add(viewer string, value []byte) {
	if len(value) < 5 {
		return
	}
	if a.networks == nil {
		a.networks = map[string]bool{}
		a.visitors = map[string]bool{}
	}
	if len(value) > 5 {
		a.networks[string(value[5:])] = true
	}
	a.visitors[viewer] = true
	switch value[4] {
	case 'm':
		a.Mobile++
	case 'd':
		a.Desktop++
	default:
		a.Unknown++
	}
	a.VisibleMS += int64(binary.BigEndian.Uint32(value))
	a.Timed++
	a.IPs = len(a.networks)
	a.Reached = len(a.visitors)
}

type adGrant struct {
	Digest string
	Until  int64
}

func (g *gateway) sponsorAccess(w http.ResponseWriter, r *http.Request) {
	if who(r).Role != "owner" {
		w.WriteHeader(403)
		return
	}
	var in struct {
		ID, Action string
		Previous   int64
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil || !resourceID.MatchString(in.ID) || (in.Action != "issue" && in.Action != "revoke") {
		w.WriteHeader(400)
		return
	}
	var grant adGrant
	var token string
	if in.Action == "issue" {
		token = in.ID + "." + encode.EncodeToString(random(32))
		grant = adGrant{g.sponsorProof("report", token), time.Now().Add(30 * 24 * time.Hour).UnixMilli()}
	}
	err := g.biz.db.Update(func(tx *bolt.Tx) error {
		if bucket(tx, "sponsors").Get([]byte(in.ID)) == nil {
			return errConflict
		}
		key := "ad-grant/" + in.ID
		var old adGrant
		if err := load(tx, "settings", key, &old); err != nil {
			return err
		}
		if old.Until != in.Previous {
			return errConflict
		}
		if err := save(tx, "settings", key, grant); err != nil {
			return err
		}
		return writeAudit(tx, who(r).Name, "广告看板 "+in.Action, in.ID)
	})
	w.Header().Set("Cache-Control", "no-store")
	if err == errConflict {
		http.Error(w, "授权已变化，请刷新重试", 409)
		return
	}
	if err != nil {
		w.WriteHeader(500)
		return
	}
	respond(w, map[string]any{"token": token, "until": grant.Until})
}

func (g *gateway) sharedSponsor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	id, secret, _ := strings.Cut(token, ".")
	if !ok || !resourceID.MatchString(id) || len(secret) != 43 {
		w.WriteHeader(403)
		return
	}
	if !g.reportTraffic.allow(r, time.Now()) {
		w.WriteHeader(429)
		return
	}
	g.readSponsors(w, r, id, token)
}
func (g *gateway) validGrant(tx *bolt.Tx, id, token string) bool {
	var grant adGrant
	return load(tx, "settings", "ad-grant/"+id, &grant) == nil && grant.Until > time.Now().UnixMilli() && hmac.Equal([]byte(grant.Digest), []byte(g.sponsorProof("report", token)))
}
