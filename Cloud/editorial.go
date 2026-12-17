package main

import (
	_ "embed"
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed launch_posts.json
var launchPosts []byte

type post struct {
	ID, Channel, Title, Copy, Asset, Stage, Author, Reviewer, Feedback, URL, Planned string
	Version                                                                          int
	Updated                                                                          int64
	Views, Saves, Replies, Visits                                                    int
}

func postLink(channel, raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || len(u.Path) < 2 {
		return false
	}
	allowed := map[string][]string{"抖音": {"douyin.com", "iesdouyin.com"}, "小红书": {"xiaohongshu.com", "xhslink.com"}, "X": {"x.com", "twitter.com"}}
	for _, host := range allowed[channel] {
		if u.Hostname() == host || strings.HasSuffix(u.Hostname(), "."+host) {
			return true
		}
	}
	return false
}
func (g *gateway) editorial(w http.ResponseWriter, r *http.Request) {
	seeds := []post{}
	if err := json.Unmarshal(launchPosts, &seeds); err != nil {
		w.WriteHeader(500)
		return
	}
	if r.Method == "GET" {
		rows := []post{}
		seen := map[string]bool{}
		err := g.biz.db.View(func(tx *bolt.Tx) error {
			return bucket(tx, "editorial").ForEach(func(_, v []byte) error {
				var p post
				if err := json.Unmarshal(v, &p); err != nil {
					return err
				}
				if p.Stage != "deleted" {
					rows = append(rows, p)
				}
				seen[p.ID] = true
				return nil
			})
		})
		if err != nil {
			w.WriteHeader(500)
			return
		}
		for _, p := range seeds {
			if !seen[p.ID] {
				p.Stage = "draft"
				rows = append(rows, p)
			}
		}
		respond(w, rows)
		return
	}
	var in struct {
		ID, Action, Channel, Title, Copy, Feedback, URL, Planned string
		Version, Views, Saves, Replies, Visits                   int
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16000)).Decode(&in) != nil || len(in.ID) > 40 || (!staffName.MatchString(in.ID) && !deviceOK.MatchString(in.ID)) || len(in.Title) > 350 || len(in.Copy) > 10000 || len(in.Feedback) > 1000 || len(in.URL) > 1500 {
		w.WriteHeader(400)
		return
	}
	if in.Planned != "" {
		if _, err := time.Parse("2006-01-02", in.Planned); err != nil {
			http.Error(w, "排期日期无效", 400)
			return
		}
	}
	actor := who(r)
	err := g.biz.db.Update(func(tx *bolt.Tx) error {
		p := post{ID: in.ID, Stage: "draft"}
		for _, seed := range seeds {
			if seed.ID == in.ID {
				p = seed
				p.Stage = "draft"
				break
			}
		}
		if err := load(tx, "editorial", in.ID, &p); err != nil {
			return err
		}
		if p.Version != in.Version {
			return errConflict
		}
		switch in.Action {
		case "archive", "restore", "delete":
			if actor.Role != "owner" && actor.Role != "editor" {
				return errDenied
			}
			if p.Title == "" {
				return errConflict
			}
			switch in.Action {
			case "archive":
				if p.Stage != "draft" {
					return errConflict
				}
				p.Stage = "archived"
			case "restore":
				if p.Stage != "archived" {
					return errConflict
				}
				p.Stage = "draft"
			case "delete":
				if actor.Role != "owner" {
					return errDenied
				}
				if p.Stage != "archived" {
					return errConflict
				}
				// Keep only a tombstone so a bundled launch draft cannot reappear.
				p = post{ID: p.ID, Version: p.Version, Stage: "deleted"}
			}
		case "save", "submit":
			if actor.Role == "reviewer" || p.Stage != "draft" {
				return errDenied
			}
			if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Copy) == "" || (in.Channel != "X" && in.Channel != "抖音" && in.Channel != "小红书") {
				return errConflict
			}
			if p.Version == 0 && bucket(tx, "editorial").Stats().KeyN >= 2000 {
				return errLimit
			}
			p.Planned = in.Planned
			p.Author, p.Title, p.Copy, p.Channel = actor.Name, in.Title, in.Copy, in.Channel
			if in.Action == "submit" {
				p.Stage = "review"
			}
		case "approve", "return":
			if actor.Role == "editor" || p.Stage != "review" || p.Author == actor.Name {
				return errDenied
			}
			p.Reviewer, p.Feedback = actor.Name, strings.TrimSpace(in.Feedback)
			if in.Action == "return" {
				if p.Feedback == "" {
					return errConflict
				}
				p.Stage = "draft"
			} else {
				p.Stage = "ready"
			}
		case "published":
			if p.Stage != "ready" || !postLink(p.Channel, in.URL) {
				return errConflict
			}
			p.Stage, p.URL = "published", in.URL
		case "measure":
			if p.Stage != "published" {
				return errConflict
			}
			for _, v := range []int{in.Views, in.Saves, in.Replies, in.Visits} {
				if v < 0 || v > 1000000000 {
					return errConflict
				}
			}
			p.Views, p.Saves, p.Replies, p.Visits = in.Views, in.Saves, in.Replies, in.Visits
		default:
			return errDenied
		}
		p.Version++
		p.Updated = time.Now().Unix()
		if err := save(tx, "editorial", p.ID, p); err != nil {
			return err
		}
		return writeAudit(tx, actor.Name, "内容 "+in.Action+" · "+p.Title, p.ID)
	})
	teamResult(w, err)
}

var assetName = regexp.MustCompile(`^(dy-[0-9]{2}(-cover[.]jpg|[.]mp4)|red-[0-9]{2}-[1-3][.]jpg|x-[0-9]{2}[.]jpg)$`)

func (g *gateway) socialAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !assetName.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(g.dir, "social-assets", name))
}
