package main

import (
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Only keep normalized product identifiers. Never persist raw user agents, IPs or credentials.
type relayClient struct {
	phone, computer, capability, encoder string
	seen                                 time.Time
}

var clientBuild = regexp.MustCompile(`^(iOS|macOS|Windows|Android)/([0-9.]{1,16})/([0-9]{1,9})$`)
var appleBuild = regexp.MustCompile(`(?i)^(?:sharkode|pulselink)(?:%20host|[+ ]host)?/([0-9.]{1,16}) CFNetwork/`)

func clientInfo(r *http.Request, host bool) string {
	if a := clientBuild.FindStringSubmatch(r.Header.Get("X-Sharkode-Client")); a != nil && host == (a[1] == "Windows" || a[1] == "macOS") {
		return a[1] + " " + a[2] + " (" + a[3] + ")"
	}
	ua := r.UserAgent()
	if a := appleBuild.FindStringSubmatch(ua); a != nil {
		if host {
			return "Mac · " + a[1]
		}
		return "iOS · " + a[1]
	}
	if host && ua == "Go-http-client/1.1" {
		return "疑似 Windows"
	}
	if !host && strings.Contains(ua, "Android ") {
		return "Android"
	}
	return ""
}
func (m *liveRoutes) client(user, device string, r *http.Request, host bool) {
	label := clientInfo(r, host)
	cap := r.Header.Get("X-Sharkode-Peer")
	if !host || (cap != "yes" && cap != "no") {
		cap = ""
	}
	if label == "" && cap == "" {
		return
	}
	k := user + "/" + device
	m.Lock()
	defer m.Unlock()
	if m.clients == nil {
		m.clients = make(map[string]relayClient)
	}
	c, ok := m.clients[k]
	if !ok && len(m.clients) >= 10000 {
		return
	}
	if host {
		c.computer = label
		c.capability = cap
		switch value := r.Header.Get("X-Sharkode-Encoder"); value {
		case "ready", "cooldown", "helper":
			c.encoder = value
		default:
			c.encoder = ""
		}
	} else {
		c.phone = label
	}
	c.seen = time.Now()
	m.clients[k] = c
}
func relayTier(c customer, now int64) string {
	switch {
	case c.Disabled:
		return "已停用"
	case c.BenefitsPaused:
		return "权益暂停"
	case c.permanent():
		return "永久 Pro"
	case c.expiry() > now:
		return "Pro"
	default:
		return "免费版"
	}
}
func paidRelay(s sale) string {
	if s.Revoked || s.Offer == 3 || !storeProduct(s.SKU) {
		return ""
	}
	if s.Price == nil || *s.Price < 0 {
		return "金额待核实"
	}
	if *s.Price > 0 {
		return "有实付"
	}
	return ""
}

// Called only on the owner route-detail page. One pass over receipts for all visible rows.
func enrichRelays(tx *bolt.Tx, rows []relayRow) error {
	if len(rows) == 0 {
		return nil
	}
	payments := map[string]string{}
	now := time.Now().Unix()
	for i := range rows {
		r := &rows[i]
		var c customer
		if e := load(tx, "accounts", r.user, &c); e != nil {
			return e
		}
		r.Account = r.user
		r.Tier = relayTier(c, now)
		payments[r.user] = "无实付记录"
		if c.AndroidOrder != "" {
			var o appOrder
			if e := load(tx, payTable, c.AndroidOrder, &o); e != nil {
				return e
			}
			if o.State == "paid" && o.Token == c.Token && o.Trade != "" {
				payments[r.user] = "有实付"
			}
		}
	}
	if e := bucket(tx, "transactions").ForEach(func(_, v []byte) error {
		var s sale
		if e := json.Unmarshal(v, &s); e != nil {
			return e
		}
		if state, ok := payments[s.Owner]; ok && state != "有实付" {
			if p := paidRelay(s); p != "" {
				payments[s.Owner] = p
			}
		}
		return nil
	}); e != nil {
		return e
	}
	for i := range rows {
		rows[i].Payment = payments[rows[i].user]
	}
	return nil
}
