package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSpeechBudget(t *testing.T) {
	t.Setenv("PULSE_SPEECH_MONTHLY_LIMIT", "")
	g := gateway{dir: t.TempDir()}
	at := time.Date(2026, 12, 3, 0, 0, 30, 0, time.UTC)
	path := filepath.Join(g.dir, "qwen-asr-2026-12")
	if err := os.WriteFile(path, []byte("999"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := g.reserveSpeech(at); err != nil {
		t.Fatal(err)
	}
	fresh := gateway{dir: g.dir}
	if fresh.reserveSpeech(at) == nil {
		t.Fatal("budget survived exhaustion")
	}
	t.Setenv("PULSE_SPEECH_MONTHLY_LIMIT", "1001")
	if err := fresh.reserveSpeech(at); err != nil {
		t.Fatal(err)
	}
	if err := fresh.reserveSpeech(at); err != errSpeechMonthlyLimit {
		t.Fatal("expected configured limit", err)
	}
	t.Setenv("PULSE_SPEECH_MONTHLY_LIMIT", "unlimited")
	if err := fresh.reserveSpeech(at); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "1002" {
		t.Fatal("counter not preserved")
	}
	t.Setenv("PULSE_SPEECH_MONTHLY_LIMIT", "1001")
	if fresh.reserveSpeech(time.Date(2026, 12, 31, 15, 59, 45, 0, time.UTC)) == nil {
		t.Fatal("rollover allowed")
	}
	if err := fresh.reserveSpeech(at.AddDate(0, 1, 0)); err != nil {
		t.Fatal(err)
	}
}
func TestQwenSpeechRequest(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		for _, value := range []string{"qwen-audio-3.1-asr-flash", "data:audio/wav;base64,UklGR", "input_audio", `"format":"wav"`, `"sample_rate":16000`, `"Sharkode":4`} {
			if !strings.Contains(string(data), value) {
				t.Errorf("missing %s", value)
			}
		}
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("missing authentication")
		}
		io.WriteString(w, `{"output":{"text":"中文转写"}}`)
	}))
	defer backend.Close()
	text, err := recognize(context.Background(), backend.URL, "test", make([]byte, 32000))
	if err != nil || text != "中文转写" {
		t.Fatal(text, err)
	}
}
