package main

import (
	"encoding/json"
	"fmt"
	bolt "go.etcd.io/bbolt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type updateNotice struct {
	Version      string `json:"version"`
	Build        int    `json:"build"`
	Notes        string `json:"notes"`
	Active       bool   `json:"active"`
	MinimumBuild int    `json:"minimumBuild"`
	StartsAt     int64  `json:"startsAt"`
	DownloadURL  string `json:"downloadURL"`
	Revision     uint64 `json:"revision"`
}

var releaseVersion = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,4}){1,2}$`)

func (g *gateway) updateNotice(w http.ResponseWriter, r *http.Request) {
	p := r.PathValue("platform")
	if p != "ios" && p != "macos" && p != "windows" && p != "android" {
		http.NotFound(w, r)
		return
	}
	k := "release-notice-" + p
	var n updateNotice
	var err error
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "POST" {
		var in updateNotice
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || !releaseVersion.MatchString(in.Version) || in.Build < 1 || in.Build > 99999999 || len(in.Notes) > 4000 {
			http.Error(w, "请检查版本号、构建号和更新说明", 400)
			return
		}
		if !in.Active {
			in.MinimumBuild = 0
			in.StartsAt = 0
		}
		if in.MinimumBuild < 0 || in.MinimumBuild > in.Build || in.StartsAt < 0 || in.StartsAt > 253402300799 ||
			(p == "android" && in.Active && !officialAPK.MatchString(in.DownloadURL)) || (p != "android" && in.DownloadURL != "") {
			http.Error(w, "请检查最低构建号、生效时间及安卓官网 APK 地址", 400)
			return
		}
		err = g.biz.db.Update(func(tx *bolt.Tx) error {
			if e := load(tx, "settings", k, &n); e != nil {
				return e
			}
			if n.Revision != in.Revision {
				return errConflict
			}
			n = in
			n.Revision++
			if e := save(tx, "settings", k, n); e != nil {
				return e
			}
			action := "撤回更新提醒"
			if n.Active {
				action = "发布更新提醒"
			}
			return writeAudit(tx, who(r).Name, action, fmt.Sprintf("%s %s build=%d minimum=%d starts=%d", p, n.Version, n.Build, n.MinimumBuild, n.StartsAt))
		})
	} else {
		err = g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "settings", k, &n) })
	}
	if err != nil {
		teamResult(w, err)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/v1/") && !n.live(time.Now().Unix()) {
		w.WriteHeader(204)
		return
	}
	respond(w, n)
}

var officialAPK = regexp.MustCompile(`^https://(download\.)?gateway\.example\.invalid/downloads/([a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-][a-zA-Z0-9._-]*\.apk$`)

func (n updateNotice) live(now int64) bool {
	return n.Active && n.StartsAt <= now
}

// Compatibility check, never an authentication mechanism. Unknown legacy builds pass.
func (g *gateway) requiresUpgrade(r *http.Request, host bool) bool {
	if g.biz == nil {
		return false
	}
	var platform, raw string
	if a := clientBuild.FindStringSubmatch(r.Header.Get("X-Sharkode-Client")); a != nil {
		if host != (a[1] == "macOS" || a[1] == "Windows") {
			return false
		}
		platform, raw = strings.ToLower(a[1]), a[3]
	} else if a := appleBuild.FindStringSubmatch(r.UserAgent()); a != nil {
		platform, raw = "ios", a[1]
		if host {
			platform = "macos"
		}
	}
	build, err := strconv.Atoi(raw)
	if err != nil || build <= 0 {
		return false
	}
	var n updateNotice
	err = g.biz.db.View(func(tx *bolt.Tx) error { return load(tx, "settings", "release-notice-"+platform, &n) })
	return err == nil && n.live(time.Now().Unix()) && build < n.MinimumBuild
}
