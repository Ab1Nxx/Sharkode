package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

func moveUpdateFile(from, to string) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}

// The new executable runs from the staging directory, so copy (never move) it.
// Keep backups until the replacement process has started successfully.
func installUpdate(dir, stage string, idx updateIndex, start func() error) (err error) {
	var rollback []func() error
	defer func() {
		if err != nil {
			for i := len(rollback) - 1; i >= 0; i-- {
				err = errors.Join(err, rollback[i]())
			}
		}
	}()
	for _, f := range idx.Files {
		target := filepath.Join(dir, f.Name)
		parent := filepath.Dir(target)
		if parent != dir {
			if e := os.Mkdir(parent, 0700); e != nil && !os.IsExist(e) {
				return e
			}
			info, e := os.Lstat(parent)
			if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return badUpdate
			}
		}
		if matches(target, f) {
			continue
		}
		from := filepath.Join(stage, f.Name)
		if !matches(from, f) {
			return badUpdate
		}
		if f.Name == executableName() {
			dst, e := os.CreateTemp(stage, "install-")
			if e != nil {
				return e
			}
			src, e := os.Open(from)
			if e != nil {
				dst.Close()
				return e
			}
			_, e = io.Copy(dst, src)
			src.Close()
			if e == nil {
				e = dst.Sync()
			}
			closeErr := dst.Close()
			from = dst.Name()
			if e != nil || closeErr != nil || !matches(from, f) {
				return badUpdate
			}
		}
		if stat, e := os.Lstat(target); e == nil {
			if !stat.Mode().IsRegular() {
				return badUpdate
			}
			backup := filepath.Join(stage, "previous", f.Name)
			if e = os.MkdirAll(filepath.Dir(backup), 0700); e != nil {
				return e
			}
			if e = moveUpdateFile(target, backup); e != nil {
				return e
			}
			rollback = append(rollback, func() error { return moveUpdateFile(backup, target) })
		} else if !os.IsNotExist(e) {
			return e
		}
		if e := moveUpdateFile(from, target); e != nil {
			return e
		}
		rollback = append(rollback, func() error { return os.Remove(target) })
	}
	return start()
}
