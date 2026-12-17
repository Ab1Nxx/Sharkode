package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type fileTestDesktop struct {
	testDesktop
	pasted int
}

func (d *fileTestDesktop) pasteAttachment(string, string, string, func() bool) string {
	d.pasted++
	return "inspect"
}
func (d *fileTestDesktop) attachmentDownloads() (string, error) {
	root, e := os.UserHomeDir()
	return filepath.Join(root, "Downloads"), e
}
func (d *fileTestDesktop) showAttachment(string) error                { return nil }
func (d *fileTestDesktop) attachmentChip(string, string, string) bool { return true }
func TestAttachmentLifecycle(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	d := &fileTestDesktop{}
	h := newHost(d)
	defer h.clearAttachments()
	p := attachmentPacket{ID: uuid(), Instance: h.instance, Window: "test", Name: "资料.zip", Size: 3}
	charges := 0
	check := func(op, want string) {
		t.Helper()
		p.Operation = op
		raw, _ := json.Marshal(object{"_0": p})
		r := h.receiveUpload(raw, func(id, phase string) error {
			if id == p.ID || phase != "save" {
				t.Fatal("meter", id, phase)
			}
			charges++
			return nil
		})
		if want == "" {
			if r["rejected"] == nil {
				t.Fatalf("%s was accepted", op)
			}
			return
		}
		if r["state"] == nil || r["state"].(object)["_0"].(object)["attachmentResult"] != want {
			t.Fatalf("%s: %v", op, r)
		}
	}
	check("begin", "ready")
	p.Bytes = []byte{0, 127}
	p.Offset = 1
	check("write", "")
	p.Offset = 0
	check("write", "written")
	check("finish", "")
	p.Window = "other"
	check("paste", "")
	p.Window = "test"
	p.Offset = 2
	p.Bytes = []byte{255}
	check("write", "written")
	check("finish", "saved")
	check("finish", "saved")
	if charges != 1 {
		t.Fatal("should charge once", charges)
	}
	bytes, err := os.ReadFile(filepath.Join(tmp, "Downloads", "Sharkode", p.ID, p.Name))
	if err != nil || string(bytes) != string([]byte{0, 127, 255}) {
		t.Fatalf("incorrect transfer: %v", err)
	}
	check("paste", "inspect")
	check("paste", "inspect")
	check("verify", "attached")
	if d.pasted != 1 {
		t.Fatal("duplicate paste")
	}
	h.setAllowed(false)
	check("show", "")
}
