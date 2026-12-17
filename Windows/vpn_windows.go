package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func physicalAdapters(ctx context.Context) []net.Interface {
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", "Get-NetAdapter -Physical | Where-Object Status -eq 'Up' | Select-Object -ExpandProperty ifIndex")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	var result []net.Interface
	for _, field := range strings.Fields(string(raw)) {
		if id, e := strconv.Atoi(field); e == nil {
			if iface, e := net.InterfaceByIndex(id); e == nil {
				result = append(result, *iface)
			}
		}
	}
	return result
}
