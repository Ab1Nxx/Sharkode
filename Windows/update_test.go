package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func signedFixture(t *testing.T) ([]byte, ed25519.PublicKey, updateIndex) {
	t.Helper()
	key, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	var buffer bytes.Buffer
	w := zip.NewWriter(&buffer)
	for _, name := range []string{executableName(), "WebView2Loader.dll", "media/sharkode-video.exe"} {
		data := make([]byte, 32000)
		rand.Read(data)
		out, e := w.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = out.Write(data); e != nil {
			t.Fatal(e)
		}
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	data := buffer.Bytes()
	r, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		t.Fatal(e)
	}
	idx := updateIndex{Format: 1, Arch: winArch(), Release: "1.0.13-300"}
	for _, item := range r.File {
		off, _ := item.DataOffset()
		in, _ := item.Open()
		b, _ := io.ReadAll(in)
		in.Close()
		idx.Files = append(idx.Files, updateFile{item.Name, fmt.Sprintf("%x", sha256.Sum256(b)), off, int64(item.CompressedSize64), int64(len(b))})
	}
	raw, _ := json.Marshal(idx)
	comment := append([]byte("Sharkode1:"+hex.EncodeToString(ed25519.Sign(priv, raw))+":"), raw...)
	data[len(data)-2] = byte(len(comment))
	data[len(data)-1] = byte(len(comment) >> 8)
	return append(data, comment...), key, idx
}
func TestSignedUpdate(t *testing.T) {
	zipData, key, idx := signedFixture(t)
	for _, mode := range []string{"ranges", "full", "tamper", "signature", "rollback"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			stage := t.TempDir()
			data := bytes.Clone(zipData)
			for _, f := range idx.Files[1:] {
				if e := unpackFile(dir, f, data[f.Offset:f.Offset+f.Packed]); e != nil {
					t.Fatal(e)
				}
			}
			exe := filepath.Join(dir, executableName())
			os.WriteFile(exe, []byte("old"), 0600)
			if mode == "tamper" {
				data[idx.Files[0].Offset+25] ^= 1
			}
			if mode == "signature" {
				data[len(data)-10] ^= 1
			}
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if mode == "full" {
					w.Write(data)
					return
				}
				http.ServeContent(w, r, "test.zip", time.Time{}, bytes.NewReader(data))
			}))
			defer server.Close()
			comment, e := prepareUpdate(context.Background(), dir, stage, server.URL, idx.Release, key, func(int) {})
			if mode == "tamper" || mode == "signature" {
				if e == nil {
					t.Fatal("accepted tampering")
				}
				if b, _ := os.ReadFile(exe); string(b) != "old" {
					t.Fatal("old executable changed")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if mode == "full" && calls.Load() != 1 || mode != "full" && calls.Load() != 2 {
				t.Fatal("unexpected download count", calls.Load())
			}
			if _, e = parseIndex(comment, "other-build", key); e == nil {
				t.Fatal("accepted mismatched build")
			}
			e = installUpdate(dir, stage, idx, func() error {
				if mode == "rollback" {
					return errors.New("launch failed")
				}
				return nil
			})
			if mode == "rollback" {
				if b, _ := os.ReadFile(exe); e == nil || string(b) != "old" {
					t.Fatal("did not roll back")
				}
			} else if e != nil || !matches(exe, idx.Files[0]) {
				t.Fatal("incorrect install", e)
			}
		})
	}
}
func TestRejectUntrustedUpdateOrigin(t *testing.T) {
	for _, origin := range []string{"", "https://gateway.example.invalid", "http://localhost:8000"} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:8000/install-release", nil)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		installRelease(w, r, r.Host, func() { t.Fatal("stopped running client") })
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
}
func TestPublishedZipUpgrade(t *testing.T) {
	root := os.Getenv("SHARKODE_UPDATE_FIXTURE")
	if root == "" {
		t.Skip("local package integration")
	}
	dir := t.TempDir()
	stage := t.TempDir()
	old, e := zip.OpenReader(filepath.Join(root, "from252", winArch()+".zip"))
	if e != nil {
		t.Fatal(e)
	}
	defer old.Close()
	for _, f := range old.File {
		if !filepath.IsLocal(f.Name) {
			t.Fatal(f.Name)
		}
		dest := filepath.Join(dir, f.Name)
		os.MkdirAll(filepath.Dir(dest), 0700)
		in, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		out, e := os.Create(dest)
		if e != nil {
			t.Fatal(e)
		}
		_, e = io.Copy(out, in)
		in.Close()
		out.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	file := filepath.Join(root, "ship", "Sharkode-Windows-"+winArch()+".zip")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, file) }))
	defer srv.Close()
	comment, e := prepareUpdate(context.Background(), dir, stage, srv.URL, "1.0.12-253", updateKey(), func(int) {})
	if e != nil {
		t.Fatal(e)
	}
	idx, e := parseIndex(comment, "1.0.12-253", updateKey())
	if e != nil {
		t.Fatal(e)
	}
	size := int64(tailSize)
	for _, f := range idx.Files {
		if !matches(filepath.Join(dir, f.Name), f) {
			size += f.Packed
			t.Log(f.Name)
		}
	}
	t.Log("bytes downloaded", size)
	if e = installUpdate(dir, stage, idx, func() error { return nil }); e != nil {
		t.Fatal(e)
	}
	for _, f := range idx.Files {
		if !matches(filepath.Join(dir, f.Name), f) {
			t.Fatal(f.Name)
		}
	}
}
