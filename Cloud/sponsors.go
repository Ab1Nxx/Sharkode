package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	bolt "go.etcd.io/bbolt"
)

//go:embed sponsor_seed.json
var sponsorSeed []byte

type sponsorText struct{ Intro, Offer string }
type sponsor struct {
	ID, Name, URL, Logo string
	Copy                map[string]sponsorText
	Rank, Version       int
	Start, End          int64
	Enabled, Archived   bool
}

var sponsorLang = map[string]bool{"zh-CN": true, "zh-TW": true, "en": true, "es": true, "ja": true, "ko": true}

func seedSponsors(tx *bolt.Tx) error {
	var a sponsor
	if err := json.Unmarshal(sponsorSeed, &a); err != nil {
		return err
	}
	if bucket(tx, "sponsors").Get([]byte(a.ID)) != nil {
		return nil
	}
	return save(tx, "sponsors", a.ID, a)
}
func (a sponsor) active(now int64) bool {
	return a.Enabled && !a.Archived && now >= a.Start && (a.End == 0 || now < a.End)
}
func (a sponsor) text(lang string) sponsorText {
	for _, key := range []string{lang, "zh-CN", "en"} {
		if v := a.Copy[key]; v.Intro != "" {
			return v
		}
	}
	return sponsorText{}
}
func sponsors(tx *bolt.Tx) ([]sponsor, error) {
	list := []sponsor{}
	err := bucket(tx, "sponsors").ForEach(func(_, raw []byte) error {
		var a sponsor
		if err := json.Unmarshal(raw, &a); err != nil {
			return err
		}
		list = append(list, a)
		return nil
	})
	sort.SliceStable(list, func(i, j int) bool { return list[i].Rank < list[j].Rank })
	return list, err
}

func (g *gateway) listSponsors(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		w.WriteHeader(403)
		return
	}
	lang := r.URL.Query().Get("lang")
	now := time.Now().Unix()
	type card struct {
		ID, Name, URL, Logo string
		sponsorText
		End int64
	}
	page := fmt.Sprintf("%d.%s", now, encode.EncodeToString(random(16)))
	if r.URL.Query().Get("visit") == "1" {
		respond(w, map[string]any{"page": page, "siteProof": g.sponsorProof(page, ""), "now": now})
		return
	}
	cards := []card{}

	err := g.biz.db.View(func(tx *bolt.Tx) error {
		list, e := sponsors(tx)
		if e != nil {
			return e
		}
		for _, a := range list {
			if a.active(now) {
				cards = append(cards, card{a.ID, a.Name, a.URL, a.Logo, a.text(lang), a.End})
			}
		}
		return nil
	})
	if err != nil {
		w.WriteHeader(500)
		return
	}

	proofs := map[string]string{}
	for _, a := range cards {
		proofs[a.ID] = g.sponsorProof(page, a.ID)
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, map[string]any{"siteProof": g.sponsorProof(page, ""), "cards": cards, "page": page, "proofs": proofs, "now": now})
}

func (g *gateway) sponsorLogo(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if len(key) != 43 || !resourceID.MatchString(key) {
		w.WriteHeader(404)
		return
	}
	var data []byte
	err := g.biz.db.View(func(tx *bolt.Tx) error {
		data = bytes.Clone(bucket(tx, "sponsor-images").Get([]byte(key)))
		return nil
	})
	if err != nil || len(data) == 0 {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	w.Write(data)
}

func (a *sponsor) validate() error {
	a.Name = strings.TrimSpace(a.Name)
	a.URL = strings.TrimSpace(a.URL)
	u, e := url.Parse(a.URL)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(a.URL) > 1800 || strings.ContainsAny(a.URL, "\\ \t\r\n") {
		return errors.New("请填写有效的 HTTPS 落地页")
	}
	if a.Name == "" || utf8.RuneCountInString(a.Name) > 60 || a.Rank < 0 || a.Rank > 9999 {
		return errors.New("名称或排序超出范围")
	}
	if a.Start < 0 || a.End < 0 || a.Start > 253402300799 || a.End > 253402300799 || a.End != 0 && a.Start >= a.End {
		return errors.New("结束时间须晚于开始时间")
	}
	for lang, v := range a.Copy {
		v.Intro = strings.TrimSpace(v.Intro)
		v.Offer = strings.TrimSpace(v.Offer)
		if !sponsorLang[lang] || v.Intro == "" || utf8.RuneCountInString(v.Intro) > 250 || utf8.RuneCountInString(v.Offer) > 180 {
			return errors.New("请检查各语言的广告文案")
		}
		a.Copy[lang] = v
	}
	if a.Copy["zh-CN"].Intro == "" {
		return errors.New("需填写简体中文介绍")
	}
	return nil
}

// Accept only small, rasterised uploads. Never fetch arbitrary URLs from the server.
func readSponsorImage(s string) ([]byte, error) {
	invalid := errors.New("请使用 512 KB 以内的 PNG 标识")
	raw, e := base64.StdEncoding.DecodeString(s)
	if e != nil || len(raw) > 512*1024 {
		return nil, invalid
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(raw))
	if e != nil || cfg.Width > 1600 || cfg.Height > 800 {
		return nil, invalid
	}
	if _, e = png.Decode(bytes.NewReader(raw)); e != nil {
		return nil, invalid
	}
	return raw, nil
}

func (g *gateway) changeSponsor(w http.ResponseWriter, r *http.Request) {
	if who(r).Role != "owner" {
		w.WriteHeader(403)
		return
	}
	var in struct {
		Ad            sponsor
		Action, Image string
		ClearLogo     bool
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 800000)).Decode(&in) != nil {
		http.Error(w, "广告资料无效或标识过大", 400)
		return
	}
	a := in.Ad
	actions := map[string]string{"save": "保存", "pause": "暂停", "enable": "启用", "archive": "归档", "restore": "恢复"}
	if actions[in.Action] == "" || a.ID != "" && !resourceID.MatchString(a.ID) {
		w.WriteHeader(400)
		return
	}
	var image []byte
	if in.Action == "save" {
		if err := a.validate(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if in.Image != "" {
			var err error
			if image, err = readSponsorImage(in.Image); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
		}
	}
	conflict := errors.New("广告状态已变化，请刷新后重试")
	err := g.biz.db.Update(func(tx *bolt.Tx) error {
		var old sponsor
		if a.ID == "" {
			if in.Action != "save" || a.Version != 0 {
				return conflict
			}
			a.ID = encode.EncodeToString(random(12))
		} else {
			if err := load(tx, "sponsors", a.ID, &old); err != nil {
				return err
			}
			if old.ID == "" || old.Version != a.Version || old.Archived != (in.Action == "restore") {
				return conflict
			}
		}
		if in.Action != "save" {
			a = old
		}
		switch in.Action {
		case "save":
			a.Archived = false
			a.Logo = old.Logo
			if in.ClearLogo {
				a.Logo = ""
			}
			if image != nil {
				sum := sha256.Sum256(image)
				key := encode.EncodeToString(sum[:])
				if err := bucket(tx, "sponsor-images").Put([]byte(key), image); err != nil {
					return err
				}
				a.Logo = "/v1/sponsors/logo/" + key
			}
		case "pause":
			a.Enabled = false
		case "enable":
			a.Enabled = true
		case "archive":
			a.Archived = true
			a.Enabled = false
		case "restore":
			a.Archived = false
			a.Enabled = false
		}
		a.Version++
		if err := save(tx, "sponsors", a.ID, a); err != nil {
			return err
		}
		if old.Logo != a.Logo && strings.HasPrefix(old.Logo, "/v1/sponsors/logo/") {
			list, err := sponsors(tx)
			if err != nil {
				return err
			}
			used := false
			for _, other := range list {
				if other.Logo == old.Logo {
					used = true
					break
				}
			}
			if !used {
				if err := bucket(tx, "sponsor-images").Delete([]byte(strings.TrimPrefix(old.Logo, "/v1/sponsors/logo/"))); err != nil {
					return err
				}
			}
		}
		return writeAudit(tx, who(r).Name, actions[in.Action]+"官网广告 · "+a.Name, a.ID)
	})
	if err == conflict {
		http.Error(w, err.Error(), 409)
		return
	}
	if err != nil {
		http.Error(w, "保存失败", 500)
		return
	}
	respond(w, a)
}
