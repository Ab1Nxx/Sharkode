package main

import (
	bolt "go.etcd.io/bbolt"
	"testing"
	"time"
)

func TestRelayByteAccounting(t *testing.T) {
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	g := gateway{biz: b}
	for _, n := range []int{12, 60, 24} {
		g.addRoute("day/ws", n)
	}
	g.flushRoute()
	g.flushRoute()
	if e = b.db.View(func(tx *bolt.Tx) error {
		n, e := counter(tx, "/transport/day/ws")
		if n != 96 {
			t.Fatalf("forwarded %d", n)
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}

func TestRouteWritesDoNotBlockForwardingAndRetry(t *testing.T) {
	b, e := openBusiness(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer b.db.Close()
	g := gateway{biz: b}
	tx, e := b.db.Begin(true)
	if e != nil {
		t.Fatal(e)
	}
	// Corrupt only the test counter so the first batch rolls back.
	if e = bucket(tx, "counts").Put([]byte("/transport/day/ws"), []byte("invalid")); e != nil {
		t.Fatal(e)
	}
	g.addRoute("day/ws", 10)
	flushed := make(chan struct{})
	go func() { g.flushRoute(); close(flushed) }()
	deadline := time.Now().Add(time.Second)
	for {
		g.routes.Lock()
		detached := g.routes.pending == nil
		g.routes.Unlock()
		if detached {
			break
		}
		if time.Now().After(deadline) {
			tx.Rollback()
			t.Fatal("batch not detached")
		}
		time.Sleep(time.Millisecond)
	}
	added := make(chan struct{})
	go func() { g.addRoute("day/ws", 7); close(added) }()
	select {
	case <-added:
	case <-time.After(time.Second):
		tx.Rollback()
		t.Fatal("forwarder blocked on database")
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	<-flushed
	if e = b.db.Update(func(tx *bolt.Tx) error { return save(tx, "counts", "/transport/day/ws", 0) }); e != nil {
		t.Fatal(e)
	}
	g.flushRoute()
	if e = b.db.View(func(tx *bolt.Tx) error {
		n, e := counter(tx, "/transport/day/ws")
		if n != 17 {
			t.Errorf("lost or duplicated bytes: %d", n)
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
}
