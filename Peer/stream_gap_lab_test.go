//go:build natlab

package peer

import (
	"bytes"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The reader blocks as it does on the phones. Stream generation is independent
// of its 600 ms timeout. Use the same pair of links before, during and after loss.
func TestMotionPathRecovery(t *testing.T) {
	for _, frames := range []int{12, 22, 32} {
		for _, hint := range []bool{false, true} {
			name := fmt.Sprintf("frames-%d/hint-%t", frames, hint)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				measureMotion(t, frames, hint, "down")
			})
		}
	}
}

func TestMotionFalseAlarms(t *testing.T) {
	for _, problem := range []string{"quiet", "one-miss", "short-loss", "long-rtt", "legacy", "no-backup", "stale-backup"} {
		t.Run(problem, func(t *testing.T) {
			t.Parallel()
			measureMotion(t, 16, false, problem)
		})
	}
}

// Pion vnet assigns MAC addresses from a process-wide unsynchronised
// counter. Serialise setup only, never the measurement intervals.
var motionSetup sync.Mutex

func openMotionLab(t *testing.T, main, other int64, legacy bool, phone, host *probeStats) (*Link, *Link, *[2]atomic.Int64) {
	motionSetup.Lock()
	defer motionSetup.Unlock()
	return startLab(t, "native", main, other, legacy, phone, host)
}

func measureMotion(t *testing.T, count int, hint bool, problem string) {
	main, other := int64(3), int64(20)
	if problem == "long-rtt" {
		main = 95
	}
	if problem == "no-backup" {
		other = -1
	}
	phone, host := new(probeStats), new(probeStats)
	a, b, paths := openMotionLab(t, main, other, problem == "legacy", phone, host)
	// Allow successful consent responses to register on both paths.
	time.Sleep(2300 * time.Millisecond)
	if selected(a) != "100.80.0.1" || selected(b) != "100.80.0.2" {
		t.Fatal("wrong initial route")
	}
	if err := a.Send([]byte("before")); err != nil {
		t.Fatal(err)
	}
	if msg, e := b.Read(1500); e != nil || string(msg) != "before" {
		t.Fatal("first control", e)
	}
	activity := func() int32 { return phone.requests[0].Load() + phone.requests[1].Load() }
	var sent atomic.Int32
	stop, finished := make(chan struct{}), make(chan struct{})
	defer func() { close(stop); <-finished }()
	go func() {
		defer close(finished)
		tick := time.NewTicker(time.Second / 30)
		defer tick.Stop()
		for seq := 1; seq < 220; seq++ {
			select {
			case <-stop:
				return
			case <-tick.C:
			}
			if seq > count && problem != "down" && problem != "short-loss" {
				return
			}
			id := byte(seq)
			if e := b.WriteVideo([]byte{id}, []byte{0, 0, 0, 3, 0x65, id, 0x80}, int64(seq)*3000); e != nil {
				return
			}
			sent.Store(int32(seq))
		}
	}()
	read := func(wait int) int {
		t.Helper()
		p, e := a.ReadVideo(wait)
		if e != nil {
			t.Fatal("video read", e)
		}
		if bytes.Equal(p, []byte{0}) {
			return 0
		}
		if len(p) != 12 || !bytes.Equal(p, []byte{0, 0, 0, 1, p[4], 0, 0, 0, 3, 0x65, p[4], 0x80}) {
			t.Fatal("bad identity")
		}
		return int(p[4])
	}
	for i := 1; i <= count; i++ {
		if n := read(1200); n != i {
			t.Fatalf("pre-loss got %d want %d", n, i)
		}
	}
	start := time.Now()
	checks := activity()
	switch problem {
	case "down", "short-loss":
		paths[0].Store(-1)
		if hint {
			a.NetworkChanged()
		}
		if problem == "short-loss" {
			time.AfterFunc(200*time.Millisecond, func() { paths[0].Store(main) })
		}
	case "stale-backup":
		paths[1].Store(-1)
		paths[0].Store(-1)
	case "one-miss", "long-rtt":
		host.dropSuccess.Store(true)
	}
	if problem == "down" {
		for time.Since(start) < 4*time.Second {
			n := read(600)
			if n == 0 {
				continue
			}
			gap := time.Since(start)
			if n <= count {
				t.Fatal("replayed picture")
			}
			// A media packet may beat the nomination reply to the viewer.
			deadline := time.Now().Add(300 * time.Millisecond)
			for selected(a) != "100.80.0.101" && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if selected(a) != "100.80.0.101" || selected(b) != "100.80.0.102" {
				t.Fatal("not on verified backup")
			}
			if err := a.Send([]byte("after")); err != nil {
				t.Fatal(err)
			}
			if msg, e := b.Read(1200); e != nil || string(msg) != "after" {
				t.Fatal("lost or duplicate control", e)
			}
			t.Logf("motion frames=%d hint=%t gapUs=%d first=%d checks=%d", count, hint, gap.Microseconds(), n, activity()-checks)
			return
		}
		t.Fatalf("no new frame, sent %d", sent.Load())
	}
	saw := false
	for time.Since(start) < 1450*time.Millisecond {
		if n := read(600); n > count {
			saw = true
		}
	}
	if (problem == "short-loss") != saw {
		t.Fatal("unexpected stream state", saw)
	}
	if host.dropSuccess.Load() {
		t.Fatal("loss injection missed")
	}
	if selected(a) != "100.80.0.1" || selected(b) != "100.80.0.2" || a.TakeVideoRefresh() || b.TakeVideoRefresh() {
		t.Fatal("spurious handover")
	}
	if n := activity() - checks; n > 7 {
		t.Fatal("excess probes", n)
	}
	t.Logf("control case=%s checks=%d switches=0", problem, activity()-checks)
}
