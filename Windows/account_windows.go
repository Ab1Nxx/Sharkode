package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

type blob struct {
	Size uint32
	Data *byte
}

func protect(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("账号文件为空")
	}
	in := blob{uint32(len(data)), &data[0]}
	var out blob
	name := "CryptUnprotectData"
	if encrypt {
		name = "CryptProtectData"
	}
	ok, _, e := syscall.NewLazyDLL("crypt32.dll").NewProc(name).Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(data)
	if ok == 0 {
		return nil, e
	}
	defer syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree").Call(uintptr(unsafe.Pointer(out.Data)))
	return append([]byte{}, unsafe.Slice(out.Data, out.Size)...), nil
}
func accountFile() (string, error) {
	dir, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(dir, "PulseLink", "account.dpapi"), nil
}
func readProfile() (*profile, error) {
	file, e := accountFile()
	if e != nil {
		return nil, e
	}
	b, e := os.ReadFile(file)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	b, e = protect(b, false)
	if e != nil {
		return nil, e
	}
	var p profile
	e = json.Unmarshal(b, &p)
	return &p, e
}
func deleteProfile() error {
	p, e := accountFile()
	if e != nil {
		return e
	}
	e = os.Remove(p)
	if os.IsNotExist(e) {
		return nil
	}
	return e
}
func saveProfile(p profile) error {
	path, e := accountFile()
	if e != nil {
		return e
	}
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	b, e = protect(b, true)
	if e != nil {
		return e
	}
	dir := filepath.Dir(path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, "account-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
