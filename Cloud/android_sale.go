package main

import (
	"encoding/json"
	bolt "go.etcd.io/bbolt"
	"net/http"
)

// A missing record preserves the existing merchant configuration.
type androidSale struct {
	Hidden   bool
	Revision uint64
}

const androidSaleKey = "android.lifetime.sale"

func (g *gateway) lifetimeSaleAdmin(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Hidden   *bool
		Revision *uint64
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q) != nil || q.Hidden == nil || q.Revision == nil {
		w.WriteHeader(400)
		return
	}
	err := g.biz.db.Update(func(t *bolt.Tx) error {
		if r.URL.Path == "/api/apple-lifetime" {
			return setAppleSale(t, *q.Hidden, *q.Revision, who(r).Name)
		}
		var s androidSale
		if err := load(t, "settings", androidSaleKey, &s); err != nil {
			return err
		}
		if s.Revision != *q.Revision {
			return errConflict
		}
		s.Hidden = *q.Hidden
		s.Revision++
		if err := save(t, "settings", androidSaleKey, s); err != nil {
			return err
		}
		action := "上架安卓永久 Pro"
		if s.Hidden {
			action = "下架安卓永久 Pro"
		}
		return writeAudit(t, who(r).Name, action, "")
	})
	if err == errConflict {
		http.Error(w, "配置已变更，请刷新后重试", 409)
		return
	}
	if err != nil {
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(204)
}
