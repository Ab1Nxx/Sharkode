package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Only the embedded browser uses these directories. Keep account storage independent.
func desktopCache(local, roaming string) (string, error) {
	var candidates []string
	if filepath.IsAbs(local) {
		candidates = append(candidates, filepath.Join(local, "Sharkode", "WebView2"), filepath.Join(local, "Sharkode.WebView2"))
	}
	if filepath.IsAbs(roaming) {
		candidates = append(candidates, filepath.Join(roaming, "PulseLink", "WebView2"))
	}
	var failures []error
	for _, dir := range candidates {
		if err := os.MkdirAll(dir, 0700); err != nil {
			failures = append(failures, err)
			continue
		}
		probe, err := os.CreateTemp(dir, ".write-check-*")
		if err == nil {
			closeErr := probe.Close()
			err = errors.Join(closeErr, os.Remove(probe.Name()))
		}
		if err == nil {
			return dir, nil
		}
		failures = append(failures, err)
	}
	if len(failures) == 0 {
		return "", errors.New("无法定位当前 Windows 用户的 AppData 目录。")
	}
	return "", fmt.Errorf("当前 Windows 用户无法写入界面缓存。请检查 AppData 目录的写入权限或联系电脑管理员。\n%w", errors.Join(failures...))
}
