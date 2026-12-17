package main

import (
	bolt "go.etcd.io/bbolt"
	"strings"
)

// Use the reservation's Beijing reporting day consistently for historical and new activity.
func indexActive(t *bolt.Tx, day string) error {
	u, d, ok := strings.Cut(day, "/day/")
	if !ok || u == "" || d == "" {
		return nil
	}
	return save(t, "counts", u+"/active/"+d, 1)
}
func activeBetween(t *bolt.Tx, u, start, end string) bool {
	prefix := u + "/active/"
	key, _ := bucket(t, "counts").Cursor().Seek([]byte(prefix + start))
	return strings.HasPrefix(string(key), prefix) && string(key) <= prefix+end
}
