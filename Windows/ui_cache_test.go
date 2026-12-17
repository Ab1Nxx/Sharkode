package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopCacheFallback(t *testing.T) {
	local, roaming := t.TempDir(), t.TempDir()
	check := func(want string) {
		t.Helper()
		got, err := desktopCache(local, roaming)
		if err != nil || got != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
		entries, err := os.ReadDir(got)
		if err != nil || len(entries) != 0 {
			t.Fatal("write probe left files", err)
		}
	}
	block := func(path string) {
		t.Helper()
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	check(filepath.Join(local, "Sharkode", "WebView2"))
	block(filepath.Join(local, "Sharkode"))
	check(filepath.Join(local, "Sharkode.WebView2"))
	block(filepath.Join(local, "Sharkode.WebView2"))
	check(filepath.Join(roaming, "PulseLink", "WebView2"))
	block(filepath.Join(roaming, "PulseLink"))
	if _, err := desktopCache(local, roaming); err == nil {
		t.Fatal("expected failure")
	}
	if _, err := desktopCache("", ""); err == nil {
		t.Fatal("empty roots accepted")
	}
}
