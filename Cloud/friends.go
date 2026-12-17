package main

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"errors"
	bolt "go.etcd.io/bbolt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

const friends = "friends"
const daySeconds int64 = 86400

type friendRules struct {
	Testers                            []string `json:",omitempty"`
	Enabled                            bool
	Revision                           int
	Hours, Guest, Host, Bonus, Minutes int
}

func (p friendRules) allows(u string) bool {
	return p.Enabled && (len(p.Testers) == 0 || slices.Contains(p.Testers, u))
}
func inviteRules(t *bolt.Tx) (friendRules, error) {
	p := friendRules{Hours: 72, Guest: 3, Host: 3, Bonus: 7, Minutes: 10}
	e := load(t, friends, "rules", &p)
	return p, e
}

type friendInvite struct {
	From, To, Phone, Computer, State, Reason, Payment string
	At, Last, Seconds, Granted                        int64
	Terms                                             friendRules
	Confirmed                                         bool
	Earned, Extra                                     int
}
type friendLine struct {
	At    int64
	State string
	Days  int
}
type friendPage struct {
	Rules                  friendRules
	Now, Deadline, Seconds int64
	Code, State, Message   string
	Total, Count           int
	History                []friendLine
}

func codeFor(t *bolt.Tx, u string) (string, error) {
	var code string
	if e := load(t, friends, "user/"+u, &code); e != nil || code != "" {
		return code, e
	}
	for {
		code = base32.StdEncoding.EncodeToString(random(5))
		if bucket(t, friends).Get([]byte("code/"+code)) == nil {
			break
		}
	}
	if e := save(t, friends, "code/"+code, u); e != nil {
		return "", e
	}
	return code, save(t, friends, "user/"+u, code)
}
func walkFriends(t *bolt.Tx, prefix string, visit func(friendInvite) error) error {
	cur := bucket(t, friends).Cursor()
	for k, v := cur.Seek([]byte(prefix)); bytes.HasPrefix(k, []byte(prefix)); k, v = cur.Next() {
		var x friendInvite
		if e := json.Unmarshal(v, &x); e != nil {
			return e
		}
		if e := visit(x); e != nil {
			return e
		}
	}
	return nil
}
func saveInvite(t *bolt.Tx, x friendInvite) error {
	if e := save(t, friends, "in/"+x.To, x); e != nil {
		return e
	}
	return save(t, friends, "out/"+x.From+"/"+x.To, x)
}
func removeFriends(t *bolt.Tx, u string) error {
	b := bucket(t, friends)
	rules, e := inviteRules(t)
	if e != nil {
		return e
	}
	if slices.Contains(rules.Testers, u) {
		rules.Testers = slices.DeleteFunc(rules.Testers, func(name string) bool { return name == u })
		if len(rules.Testers) == 0 {
			rules.Enabled = false
		}
		rules.Revision++
		if e = save(t, friends, "rules", rules); e != nil {
			return e
		}
	}
	var code string
	if e := load(t, friends, "user/"+u, &code); e != nil {
		return e
	}
	keys := []string{"user/" + u, "code/" + code, "in/" + u, "phone/" + u}
	var own friendInvite
	if e := load(t, friends, "in/"+u, &own); e != nil {
		return e
	}
	if own.From != "" {
		keys = append(keys, "out/"+own.From+"/"+u)
	}
	if e := walkFriends(t, "out/"+u+"/", func(x friendInvite) error {
		keys = append(keys, "in/"+x.To, "out/"+u+"/"+x.To)
		return nil
	}); e != nil {
		return e
	}
	for _, k := range keys {
		if e := b.Delete([]byte(k)); e != nil {
			return e
		}
	}
	return nil
}

// Keep unused reward seconds behind the paid/granted period on every renewal.
func (c *customer) shiftBonus(old, now int64) {
	left := max(int64(0), c.FriendUntil-max(old, now))
	if left > 0 {
		c.FriendUntil = max(c.SubscriptionUntil, c.GrantUntil, c.NowUntil, now) + left
	}
}
func (c *customer) reward(n int, now int64) {
	if n > 0 && !c.permanent() {
		c.FriendUntil = max(c.expiry(), now) + int64(n)*daySeconds
	}
}
func friendCredit(t *bolt.Tx, x *friendInvite, now int64, extra bool) error {
	var h customer
	if e := load(t, "accounts", x.From, &h); e != nil {
		return e
	}
	if h.Token == "" || h.Disabled || h.BenefitsPaused {
		return nil
	}
	p := x.Terms
	n := p.Bonus
	if !extra {
		var guest customer
		if e := load(t, "accounts", x.To, &guest); e != nil {
			return e
		}
		if guest.Disabled || guest.BenefitsPaused || guest.Token == "" {
			return nil
		}
		guest.reward(p.Guest, now)
		if e := save(t, "accounts", x.To, guest); e != nil {
			return e
		}
		x.State = "已生效"
		x.Granted = now
		n = p.Host
	}
	if h.permanent() {
		n = 0
	}
	if extra {
		x.Extra = n
	} else {
		x.Earned = n
	}
	h.reward(n, now)
	return save(t, "accounts", x.From, h)
}
func settleFriend(t *bolt.Tx, x *friendInvite, now int64) error {
	if x.State == "待验证" && x.Confirmed && x.Seconds >= int64(x.Terms.Minutes*60) {
		if e := friendCredit(t, x, now, false); e != nil {
			return e
		}
	}
	if x.State == "已生效" && x.Payment != "" && x.Payment != "refunded" && x.Extra == 0 && x.Reason == "" {
		if e := friendCredit(t, x, now, true); e != nil {
			return e
		}
	}
	return saveInvite(t, *x)
}

// Only a production, verified purchase can supply the first-payment bonus.
func friendPurchase(t *bolt.Tx, id string, s sale, now int64) error {
	var x friendInvite
	if e := load(t, friends, "in/"+s.Owner, &x); e != nil || x.To == "" || x.State == "已拒绝" {
		return e
	}
	if s.Revoked && id == x.Payment {
		var h customer
		if e := load(t, "accounts", x.From, &h); e != nil {
			return e
		}
		if x.Extra > 0 && h.Token != "" {
			h.FriendUntil = max(int64(0), h.FriendUntil-int64(x.Extra)*daySeconds)
			if e := save(t, "accounts", x.From, h); e != nil {
				return e
			}
		}
		x.Extra = 0
		x.Payment = "refunded"
		return saveInvite(t, x)
	}
	p, err := inviteRules(t)
	if err != nil || !p.allows(s.Owner) || !p.allows(x.From) {
		return err
	}
	if x.Payment != "" || s.Revoked || s.Price == nil || *s.Price <= 0 || s.Purchased < x.At*1000 || s.Reason == "RENEWAL" {
		return nil
	}
	prior := false
	if e := bucket(t, "transactions").ForEach(func(k, v []byte) error {
		var a sale
		if e := json.Unmarshal(v, &a); e != nil {
			return e
		}
		if string(k) != id && a.Owner == s.Owner && a.Price != nil && *a.Price > 0 && a.Purchased <= s.Purchased {
			prior = true
		}
		return nil
	}); e != nil || prior {
		return e
	}
	x.Payment = id
	return settleFriend(t, &x, now)
}
func inviteUsage(t *bolt.Tx, u, device string, now int64, confirm bool) error {
	var x friendInvite
	if e := load(t, friends, "in/"+u, &x); e != nil || x.State != "待验证" {
		return e
	}
	p, e := inviteRules(t)
	if e != nil || !p.allows(u) || !p.allows(x.From) {
		return e
	}
	device = strings.ToLower(device)
	var binding deviceBinding
	if e = load(t, "devices", u+"/"+device, &binding); e != nil || binding.Revoked || binding.Fingerprint == "" {
		return e
	}
	key := "used-pc/" + fingerprint(device)
	if x.Computer != "" && x.Computer != key {
		return nil
	}
	if confirm {
		if x.Computer == "" {
			x.Computer = key
			if bucket(t, friends).Get([]byte(key)) != nil || bucket(t, "devices").Get([]byte(x.From+"/"+device)) != nil {
				x.State = "待复核"
				x.Reason = "电脑重复参与或双方共用电脑"
			}
			if e = save(t, friends, key, true); e != nil {
				return e
			}
		}
		if !x.Confirmed && x.State == "待验证" {
			x.Last = now
		}
		x.Confirmed = true
	} else {
		if !x.Confirmed {
			return nil
		}
		if delta := now - x.Last; x.Last > 0 && delta > 0 && delta <= 45 {
			x.Seconds += delta
		}
		x.Last = now
	}
	return settleFriend(t, &x, now)
}

type friendRequest struct{ Code, Phone, Device string }

func (g *gateway) friendsAPI(w http.ResponseWriter, r *http.Request, u string) {
	var a friendRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&a) != nil || len(a.Code) > 32 || len(a.Phone) > 128 {
		w.WriteHeader(400)
		return
	}
	now := time.Now().Unix()
	if a.Device != "" {
		if !deviceOK.MatchString(a.Device) {
			w.WriteHeader(400)
			return
		}
		var x friendInvite
		if e := g.biz.db.Update(func(t *bolt.Tx) error {
			if e := inviteUsage(t, u, a.Device, now, false); e != nil {
				return e
			}
			return load(t, friends, "in/"+u, &x)
		}); e != nil {
			w.WriteHeader(500)
			return
		}
		respond(w, map[string]bool{"Pending": x.State == "待验证"})
		return
	}
	cred, e := g.user(u)
	if e != nil {
		w.WriteHeader(401)
		return
	}
	out := friendPage{Now: now, History: []friendLine{}}
	e = g.biz.db.Update(func(t *bolt.Tx) error {
		p, e := inviteRules(t)
		if e != nil {
			return e
		}
		out.Rules = p
		out.Rules.Testers = nil
		out.Rules.Enabled = p.allows(u)
		if !out.Rules.Enabled {
			out.Message = "邀请活动暂未开放"
			return nil
		}
		c, e := person(t, u)
		if e != nil {
			return e
		}
		if c.Disabled || c.BenefitsPaused {
			out.Message = "当前账号权益已暂停"
			out.Rules.Enabled = false
			return nil
		}
		if cred.RegisteredAt > 0 && (cred.VerifiedEmail == u || strings.HasPrefix(u, "apple-")) {
			out.Deadline = cred.RegisteredAt + int64(p.Hours)*3600
		}
		out.Code, e = codeFor(t, u)
		if e != nil {
			return e
		}
		var x friendInvite
		if e = load(t, friends, "in/"+u, &x); e != nil {
			return e
		}
		used := "used-account/" + fingerprint(strings.ToLower(u))
		if bucket(t, friends).Get([]byte(used)) != nil {
			out.Deadline = 0
		}
		phone := "used-phone/" + fingerprint(a.Phone)
		if len(a.Phone) >= 16 && bucket(t, friends).Get([]byte("phone/"+u)) == nil {
			if e = save(t, friends, "phone/"+u, phone); e != nil {
				return e
			}
		}
		if a.Code != "" {
			code := strings.ToUpper(strings.TrimSpace(a.Code))
			var parent, other string
			if e = load(t, friends, "code/"+code, &parent); e != nil {
				return e
			}
			if e = load(t, friends, "phone/"+parent, &other); e != nil {
				return e
			}
			var h customer
			if e = load(t, "accounts", parent, &h); e != nil {
				return e
			}
			seen := map[string]bool{u: true}
			cycle := false
			for cursor := parent; cursor != ""; {
				if seen[cursor] {
					cycle = true
					break
				}
				seen[cursor] = true
				var prior friendInvite
				if e = load(t, friends, "in/"+cursor, &prior); e != nil {
					return e
				}
				cursor = prior.From
			}
			attempt := u + "/invite/attempt/" + time.Unix(now, 0).UTC().Format("2006010215")
			tries, e := counter(t, attempt)
			if e != nil {
				return e
			}
			if tries < 10 {
				if e = bump(t, attempt, 1); e != nil {
					return e
				}
			}
			switch {
			case x.To != "":
				out.Message = "此账号已填写过邀请码"
			case now >= out.Deadline:
				out.Message = "填写期限已结束"
			case tries >= 10:
				out.Message = "尝试次数过多，请稍后再试"
			case len(a.Phone) < 16:
				out.Message = "请在手机上完成验证"
			case cycle:
				out.Message = "不能邀请自己或互相邀请"
			case parent == "" || !p.allows(parent) || h.Disabled || h.BenefitsPaused || h.Token == "":
				out.Message = "邀请码无效"
			case other == phone || bucket(t, friends).Get([]byte(phone)) != nil:
				out.Message = "这台手机已参与过邀请"
			default:
				x = friendInvite{From: parent, To: u, Phone: phone, At: now, State: "待验证", Terms: out.Rules}
				for _, k := range []string{phone, used} {
					if e = save(t, friends, k, true); e != nil {
						return e
					}
				}
				if e = saveInvite(t, x); e != nil {
					return e
				}
				out.Message = "已接受邀请，请绑定电脑并发送一次指令"
			}
		}
		out.State = x.State
		out.Seconds = x.Seconds
		if x.To != "" {
			out.Deadline = 0
			out.Rules.Minutes = x.Terms.Minutes
			out.Rules.Guest = x.Terms.Guest
		}
		return walkFriends(t, "out/"+u+"/", func(x friendInvite) error {
			if x.Granted > 0 {
				out.Count++
			}
			out.Total += x.Earned + x.Extra
			out.History = append(out.History, friendLine{x.At, x.State, x.Earned + x.Extra})
			return nil
		})
	})
	if e != nil {
		w.WriteHeader(500)
		return
	}
	sort.Slice(out.History, func(i, j int) bool { return out.History[i].At > out.History[j].At })
	respond(w, out)
}

func (g *gateway) friendAdmin(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		var p friendRules
		list := []friendInvite{}
		e := g.biz.db.View(func(t *bolt.Tx) error {
			var e error
			p, e = inviteRules(t)
			if e != nil {
				return e
			}
			return walkFriends(t, "in/", func(x friendInvite) error {
				x.Phone = ""
				x.Computer = ""
				x.Payment = ""
				list = append(list, x)
				return nil
			})
		})
		if e != nil {
			w.WriteHeader(500)
			return
		}
		respond(w, map[string]any{"rules": p, "list": list})
		return
	}
	var a struct {
		Rules          friendRules
		User, Decision string
		At             int64
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&a) != nil {
		w.WriteHeader(400)
		return
	}
	e := g.biz.db.Update(func(t *bolt.Tx) error {
		p, e := inviteRules(t)
		if e != nil {
			return e
		}
		if a.Decision != "" {
			var x friendInvite
			if e = load(t, friends, "in/"+a.User, &x); e != nil {
				return e
			}
			if x.State != "待复核" || x.At != a.At {
				return errConflict
			}
			switch a.Decision {
			case "approve":
				x.State = "待验证"
				x.Reason = ""
				x.Last = 0
			case "reject":
				x.State = "已拒绝"
			default:
				return errLimit
			}
			if e = saveInvite(t, x); e != nil {
				return e
			}
			return writeAudit(t, who(r).Name, "好友邀请复核 · "+x.State, a.User)
		}
		q := a.Rules
		if q.Revision != p.Revision {
			return errConflict
		}
		if q.Hours < 1 || q.Hours > 720 || q.Minutes < 1 || q.Minutes > 1440 || min(q.Host, q.Guest, q.Bonus) < 0 || max(q.Host, q.Guest, q.Bonus) > 365 {
			return errLimit
		}
		for _, u := range q.Testers {
			if !nameOK.MatchString(u) {
				return errLimit
			}
		}
		q.Revision++
		if e = save(t, friends, "rules", q); e != nil {
			return e
		}
		return writeAudit(t, who(r).Name, "更新好友邀请规则", "")
	})
	if errors.Is(e, errConflict) {
		http.Error(w, "记录已变更，请刷新后再试", 409)
		return
	}
	if e != nil {
		http.Error(w, "请检查奖励天数和验证规则", 400)
		return
	}
	w.WriteHeader(204)
}
