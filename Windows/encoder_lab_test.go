//go:build encoderlab

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"testing"
	"time"
)

// Feed the real FFmpeg scheduler and FLV parser using a software stand-in
// for the Windows-only encoder. No display or user content is captured.
func TestEncoderLab(t *testing.T) {
	for _, scenario := range []struct {
		fps          int
		compat, fast bool
	}{{60, false, false}, {60, false, true}, {30, true, false}, {24, false, false}, {12, false, false}} {
		fps := scenario.fps
		run := func(old bool) (int, int) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			args := videoEncoderArgs(false, scenario.compat, scenario.fast, "2200k")
			if old {
				args[1] = "0,0.2,0.4"
			}
			for i, arg := range args {
				if arg == "h264_mf" {
					args[i] = "libx264"
				}
			}
			input := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", fmt.Sprintf("testsrc2=size=640x360:rate=%d", fps), "-frames:v", fmt.Sprint(4 * fps), "-preset", "ultrafast", "-tune", "zerolatency", "-sc_threshold", "0"}
			out, e := exec.CommandContext(ctx, "ffmpeg", append(input, args...)...).Output()
			if e != nil {
				t.Fatal(e)
			}
			frames, keys, last, worst := 0, 0, -1, 0
			err := decodeFLV(bytes.NewReader(out), func(frame []byte, sets [][]byte) error {
				if len(sets) > 0 {
					last = frames
					keys++
				}
				if last < 0 {
					return invalidVideo
				}
				worst = max(worst, frames-last+1)
				frames++
				return nil
			})
			if err != io.EOF || frames != 4*fps || keys < 3 {
				t.Fatal(err, frames, keys)
			}
			return worst, keys
		}
		before, oldKeys := run(true)
		after, newKeys := run(false)
		t.Logf("fps=%d fast=%t recovery ceiling %d -> %d ms, IDRs %d -> %d", fps, scenario.fast, 1000*before/fps, 1000*after/fps, oldKeys, newKeys)
		if after > before || after*1000 > fps*280 || fps >= 30 && newKeys > oldKeys+1 {
			t.Fatal("GOP schedule regression")
		}
	}
}
