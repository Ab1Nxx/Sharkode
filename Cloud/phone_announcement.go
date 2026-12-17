package main

import (
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"net/http"
	"strings"
	"unicode/utf8"
)

type phoneAnnouncement struct {
	Frequency string `json:"frequency,omitempty"`
	Markdown  string `json:"markdown,omitempty"`
	Category  string `json:"category,omitempty"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Active    bool   `json:"active"`
	Revision  uint64 `json:"revision"`
}

func (g *gateway) phoneAnnouncement(w http.ResponseWriter, r *http.Request) {
	const key = "phone-announcement"
	var n phoneAnnouncement
	var err error
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "POST" {
		var in struct {
			phoneAnnouncement
			Push bool `json:"push"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil {
			http.Error(w, "invalid announcement", 400)
			return
		}
		if (in.Frequency != "" && in.Frequency != "once" && in.Frequency != "launch") || utf8.RuneCountInString(in.Markdown) > 1200 || (in.Push && !in.Active) {
			http.Error(w, "无效的公告设置", 400)
			return
		}
		switch in.Category {
		case "", "maintenance", "release", "service":
		default:
			http.Error(w, "无效的系统通知类别", 400)
			return
		}
		in.Title = strings.TrimSpace(in.Title)
		in.Body = strings.TrimSpace(in.Body)
		if (in.Active && (in.Title == "" || in.Body == "")) || utf8.RuneCountInString(in.Title) > 60 || utf8.RuneCountInString(in.Body) > 1200 {
			http.Error(w, "发布需填写标题和正文，最多分别为 60 和 1200 字", 400)
			return
		}
		err = g.biz.db.Update(func(tx *bolt.Tx) error {
			if e := load(tx, "settings", key, &n); e != nil {
				return e
			}
			if in.Revision != n.Revision {
				return errConflict
			}
			if in.phoneAnnouncement == n {
				if in.Push {
					return enqueueAnnouncement(tx, n)
				}
				return nil
			}
			wasActive := n.Active
			n = in.phoneAnnouncement
			n.Revision++
			if e := save(tx, "settings", key, n); e != nil {
				return e
			}
			if in.Push {
				if e := enqueueAnnouncement(tx, n); e != nil {
					return e
				}
			}
			action := "保存系统通知草稿"
			if n.Active {
				action = "发布系统通知"
			} else if wasActive {
				action = "撤下系统通知"
			}
			return writeAudit(tx, who(r).Name, action, n.Title)
		})
	} else {
		err = g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "settings", key, &n) })
	}
	if err != nil {
		teamResult(w, err)
		return
	}
	if !n.Active && strings.HasPrefix(r.URL.Path, "/v1/") {
		w.WriteHeader(204)
		return
	}
	respond(w, n)
}
