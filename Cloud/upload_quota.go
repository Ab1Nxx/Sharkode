package main

import (
	bolt "go.etcd.io/bbolt"
	"strings"
)

// Zero is the legacy default. The existing Pro-only switch still takes precedence.
func (p policy) uploadLimit() int {
	if p.FileUploadProOnly {
		return 0
	}
	if p.FileUploadDaily > 0 {
		return p.FileUploadDaily
	}
	return -1
}

// Only a bound computer can debit a file. The ID comes from its temporary
// transfer entry, not the phone, and stays stable through finish retries.
func (b *business) uploadDebit(u, device, id, phase string) error {
	if phase != "save" && phase != "refund" {
		return errDenied
	}
	return b.db.Update(func(t *bolt.Tx) error {
		c, e := person(t, u)
		if e != nil {
			return e
		}
		if c.Disabled {
			return errDenied
		}
		p, e := settings(t)
		if e != nil {
			return e
		}
		key := strings.ToLower(device + "/" + id)
		const bucket = "upload"
		d, e := watchCount(t, u, bucket)
		if e != nil {
			return e
		}
		if phase == "refund" {
			if !d.Seen[key] {
				return nil
			}
			delete(d.Seen, key)
			d.Used--
		} else {
			_, until := effective(c, p)
			limit := p.uploadLimit()
			if until > 0 || limit < 0 {
				return nil
			}
			if limit == 0 {
				return errLimit
			}
			if d.Seen[key] {
				return nil
			}
			if d.Used >= limit {
				return errLimit
			}
			d.Seen[key] = true
			d.Used++
		}
		return save(t, "counts", u+"/watch/"+bucket, d)
	})
}

func (b *business) needsUploadMeter(u string) (bool, error) {
	var required bool
	err := b.db.View(func(t *bolt.Tx) error {
		p, e := settings(t)
		if e != nil {
			return e
		}
		c, e := person(t, u)
		if e != nil {
			return e
		}
		_, until := effective(c, p)
		required = until == 0 && p.uploadLimit() > 0
		return nil
	})
	return required, err
}
