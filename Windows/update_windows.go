package main

import (
	"bytes"
	"errors"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const stagingPrefix = ".sharkode-update-"

// No target path, URL or command line is supplied by the WebView.
// Both helper and cleanup derive their paths from the authenticated parent handle.
func updateParent() (windows.Handle, string, error) {
	h, e := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(os.Getppid()))
	if e != nil {
		return 0, "", e
	}
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if e = windows.QueryFullProcessImageName(h, 0, &buf[0], &n); e != nil {
		windows.CloseHandle(h)
		return 0, "", e
	}
	return h, windows.UTF16ToString(buf[:n]), nil
}
func startUpdate(stage string, comment []byte, release string) error {
	idx, err := parseIndex(comment, release, updateKey())
	if err != nil {
		return err
	}
	path := filepath.Join(stage, executableName())
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// Keep the verified helper locked against writes and renames through launch.
	lock, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(lock)
	for _, f := range idx.Files {
		if f.Name == executableName() && !matches(path, f) {
			return badUpdate
		}
	}
	cmd := exec.Command(path, "--apply-update")
	cmd.Dir = stage
	cmd.Stdin = bytes.NewReader(comment)
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	ready := make(chan bool, 1)
	go func() { var b [1]byte; _, e := io.ReadFull(pipe, b[:]); ready <- e == nil && b[0] == 1 }()
	select {
	case ok := <-ready:
		if ok {
			go cmd.Wait()
			return nil
		}
	case <-time.After(30 * time.Second):
	}
	cmd.Process.Kill()
	cmd.Wait()
	return badUpdate
}
func waitForUpdateParent(h windows.Handle) bool {
	result, e := windows.WaitForSingleObject(h, 30000)
	return e == nil && result == windows.WAIT_OBJECT_0
}
func applyStagedUpdate() error {
	self, e := os.Executable()
	if e != nil {
		return e
	}
	stage := filepath.Dir(self)
	dir := filepath.Dir(stage)
	old := filepath.Join(dir, executableName())
	if !strings.HasPrefix(filepath.Base(stage), stagingPrefix) || filepath.Base(self) != executableName() {
		return badUpdate
	}
	h, parent, e := updateParent()
	if e != nil {
		return e
	}
	defer windows.CloseHandle(h)
	if !strings.EqualFold(parent, old) {
		return badUpdate
	}
	raw, e := io.ReadAll(io.LimitReader(os.Stdin, tailSize+1))
	if e != nil || len(raw) > tailSize {
		return badUpdate
	}
	idx, e := parseIndex(raw, releaseVersion+"-"+releaseBuild, updateKey())
	if e != nil {
		return e
	}
	for _, f := range idx.Files {
		if f.Name == executableName() && !matches(self, f) {
			return badUpdate
		}
	}
	if _, e = os.Stdout.Write([]byte{1}); e != nil {
		return e
	}
	if !waitForUpdateParent(h) {
		return errors.New("旧版未退出，请关闭 Sharkode 后重试。")
	}
	confirmed := false
	launch := func() error {
		cmd := exec.Command(old, "--updated")
		cmd.Dir = dir
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err = cmd.Start(); err != nil {
			return err
		}
		ready := make(chan bool, 1)
		go func() {
			var b [1]byte
			_, err := io.ReadFull(pipe, b[:])
			if err == nil && b[0] == 1 {
				ready <- true
				return
			}
			cmd.Wait()
			ready <- false
		}()
		select {
		case confirmed = <-ready:
			if !confirmed {
				return badUpdate
			}
		case <-time.After(45 * time.Second):
			// Never replace files underneath a slow but still running client.
			// Leave the backup intact for manual recovery.
		}
		return nil
	}
	if err := installUpdate(dir, stage, idx, launch); err != nil {
		oldClient := exec.Command(old)
		oldClient.Dir = dir
		_ = oldClient.Start()
		return errors.New("更新未完成，已尝试恢复旧版。请检查目录写入权限或下载完整包。")
	}
	if !confirmed {
		return nil
	}
	// Only the running helper is still locked. The relaunched client removes it.
	os.RemoveAll(filepath.Join(stage, "previous"))
	for _, f := range idx.Files {
		if f.Name != executableName() {
			os.Remove(filepath.Join(stage, f.Name))
		}
	}
	os.Remove(filepath.Join(stage, "media"))
	os.Remove(filepath.Join(stage, "licenses"))
	return nil
}
func cleanupUpdate() {
	self, e := os.Executable()
	if e != nil {
		return
	}
	h, parent, e := updateParent()
	if e != nil {
		return
	}
	stage := filepath.Dir(parent)
	if !strings.EqualFold(filepath.Dir(stage), filepath.Dir(self)) || !strings.HasPrefix(filepath.Base(stage), stagingPrefix) || filepath.Base(parent) != executableName() {
		windows.CloseHandle(h)
		return
	}
	_, _ = os.Stdout.Write([]byte{1})
	go func() {
		defer windows.CloseHandle(h)
		if waitForUpdateParent(h) {
			os.Remove(parent)
			os.Remove(stage)
		}
	}()
}
