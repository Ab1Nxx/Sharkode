package main

import (
	"context"
	"testing"
)

func TestRelayWindow(t *testing.T) {
	var w relayWindow
	for i := 1; i <= 200; i++ {
		if !w.allow(float64(i), i%30 == 0) {
			t.Fatal("legacy")
		}
	}
	w.ack(210)
	w.ack(199.1)
	if w.seen != 0 || len(w.pending) > 128 {
		t.Fatal("invalid feedback")
	}
	w.ack(200)
	for i := 201; i <= 216; i++ {
		if !w.allow(float64(i), false) {
			t.Fatal(i)
		}
	}
	if w.allow(217, false) {
		t.Fatal("unbounded")
	}
	w.ack(216)
	w.ack(202)
	if w.allow(218, false) || !w.allow(219, true) || !w.allow(220, false) {
		t.Fatal("reference chain")
	}
}
func TestAdaptiveVideoContext(t *testing.T) {
	for _, q := range []string{"auto", "", "hd", "original", "smooth"} {
		ctx := (mediaRequest{Quality: q, CompactVideo: true, PaceVideo: true}).videoContext(context.Background())
		auto := q == "auto" || q == ""
		if (ctx.Value(pacedVideoKey{}) == true) != auto {
			t.Fatal(q)
		}
		if auto {
			q = "smooth"
		}
		if ctx.Value(qualityKey{}) != q {
			t.Fatal(q)
		}
	}
}
