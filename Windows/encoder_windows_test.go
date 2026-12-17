package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Only exercise the hash-pinned helper beside this test executable. The
// source is a generated test pattern. Never fall back to the user's screen.
func TestMediaFoundationRecovery(t *testing.T) {
	if os.Getenv("SHARKODE_MF_PROBE") != "1" {
		t.Skip("explicit Windows encoder acceptance run only")
	}
	if !(&winDesktop{}).videoReady() {
		t.Fatal("missing or unverified packaged helper")
	}
	for _, tc := range []struct {
		name     string
		fps, gop int
		fast     bool
	}{{"default", 60, 15, false}, {"fast", 60, 12, true}, {"compat", 30, 8, false}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", fmt.Sprintf("testsrc2=size=960x540:rate=%d,format=nv12", tc.fps), "-frames:v", fmt.Sprint(tc.fps * 2)}
			args = append(args, videoEncoderArgs(false, tc.fps == 30, tc.fast, "2200k")...)
			var errout bytes.Buffer
			cmd := exec.CommandContext(ctx, videoHelper(), args...)
			cmd.Stderr = &errout
			out, e := cmd.Output()
			if e != nil {
				t.Fatalf("helper %v: %.300s", e, errout.String())
			}
			var frames, keys, last, gap int
			e = decodeFLV(bytes.NewReader(out), func(frame []byte, sets [][]byte) error {
				idr := false
				for b := frame; len(b) > 0; {
					n := int(binary.BigEndian.Uint32(b))
					if b[4]&31 == 5 {
						idr = true
					}
					b = b[n+4:]
				}
				if idr != (len(sets) > 0) {
					return fmt.Errorf("FLV indicator and NAL mismatch at %d", frames)
				}
				if frames == 0 && !idr {
					return fmt.Errorf("first picture cannot start decoding")
				}
				if idr {
					keys++
					last = frames
				}
				gap = max(gap, frames-last+1)
				frames++
				return nil
			})
			t.Logf("frames=%d IDRs=%d largest GOP=%d", frames, keys, gap)
			if e != io.EOF || frames != tc.fps*2 || keys < 2 || gap > tc.gop {
				t.Fatalf("recovery budget missed: %v", e)
			}
		})
	}
}
