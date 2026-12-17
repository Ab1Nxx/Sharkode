package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDirectMailIsolationAndBudget(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	g.mailer = nil
	t.Setenv("SHARKODE_OTP_TRANSPORT", "aliyun")
	t.Setenv("SHARKODE_MAIL_READY", "0")
	path := filepath.Join(t.TempDir(), "smtp")
	t.Setenv("SHARKODE_OTP_PASSWORD_FILE", path)
	t.Setenv("SHARKODE_OTP_MONTHLY_LIMIT", "2")
	if g.codeMailReady() {
		t.Fatal("ready without credential")
	}
	if err := os.WriteFile(path, []byte("test-only"), 0600); err != nil {
		t.Fatal(err)
	}
	if !g.codeMailReady() || g.mailReady() {
		t.Fatal("transactional and campaign switches must be separate")
	}
	now := time.Date(2026, 12, 31, 15, 59, 0, 0, time.UTC)
	var ok atomic.Int32
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if g.reserveCodeMail(now, 2) == nil {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 2 || g.reserveCodeMail(now.Add(time.Minute), 2) != nil {
		t.Fatal("bad quota")
	}
	t.Setenv("SHARKODE_OTP_MONTHLY_LIMIT", "unlimited")
	if _, n, err := dmSettings(); err != nil || n != 0 {
		t.Fatal("unlimited setting rejected")
	}
	t.Setenv("SHARKODE_OTP_MONTHLY_LIMIT", "0")
	if _, _, err := dmSettings(); err == nil {
		t.Fatal("ambiguous quota")
	}
	m := letter{To: "user@example.org", Code: "123456"}
	raw, e := m.messageFrom(dmSender, dmReply, "legacy.example.invalid")
	if e != nil || !strings.Contains(string(raw), "From: Sharkode <"+dmSender+">") || !strings.Contains(string(raw), "Reply-To: "+dmReply) {
		t.Fatal("bad message")
	}
	if e = g.sendDirectCode(letter{To: m.To, Unsubscribe: "https://example.org"}); e == nil {
		t.Fatal("campaign accepted")
	}
}
