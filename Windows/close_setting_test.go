package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeepRunningOnClose(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	config, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(config) {
		t.Fatal("missing test config")
	}
	if rel, err := filepath.Rel(dir, config); err != nil || !filepath.IsLocal(rel) {
		t.Skip("config outside test directory")
	}
	if keep, err := keepRunningSetting(nil); err != nil || !keep {
		t.Fatal("should default to tray")
	}
	for _, enabled := range []bool{false, true} {
		if _, err := keepRunningSetting(&enabled); err != nil {
			t.Fatal(err)
		}
		if keep, err := keepRunningSetting(nil); err != nil || keep != enabled {
			t.Fatal("not persisted")
		}
		if animate, err := sharkAnimationSetting(nil); err != nil || !animate {
			t.Fatal("changed animation preference")
		}
	}
}
