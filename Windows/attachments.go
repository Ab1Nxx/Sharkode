package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

type attachmentPacket struct {
	ID, Instance, Window, WindowTitle, Name, Operation string
	Size, Offset                                       int64
	Bytes                                              []byte
}
type receivedAttachment struct {
	debitID                                        string
	saving                                         bool
	folder, completed, result, name, window, title string
	size                                           int64
	expiry                                         *time.Timer
}
type attachmentDesktop interface {
	pasteAttachment(string, string, string, func() bool) string
	attachmentDownloads() (string, error)
	showAttachment(string) error
	attachmentChip(string, string, string) bool
}

func (h *host) clearAttachments() {
	for _, e := range h.attachments {
		if e.expiry != nil {
			e.expiry.Stop()
		}
		os.RemoveAll(e.folder)
	}
	h.attachments = nil
}

type uploadMeter func(string, string) error

func (h *host) receiveUpload(raw json.RawMessage, meter uploadMeter) object {
	h.Lock()
	defer h.Unlock()
	if h.paused {
		return reject("远程连接已暂停。")
	}
	return h.attachment(raw, meter)
}
func (h *host) attachment(raw json.RawMessage, meter uploadMeter) object {
	var packet struct {
		P attachmentPacket `json:"_0"`
	}
	invalid := reject("附件无效或传输已中断，请重新选择。")
	if json.Unmarshal(raw, &packet) != nil {
		return invalid
	}
	p := packet.P
	d, ok := h.desktop.(attachmentDesktop)
	if !ok || !equalID(h.instance, p.Instance) || !deviceIDPattern(p.ID) {
		return invalid
	}
	result := func(value string) object {
		s := h.state(nil)
		s["state"].(object)["_0"].(object)["attachmentResult"] = value
		return s
	}
	if p.Operation == "begin" {
		if existing := h.attachments[p.ID]; existing != nil {
			if existing.name != p.Name || existing.window != p.Window || existing.size != p.Size {
				return invalid
			}
			return result("ready")
		}
		if !filepath.IsLocal(p.Name) || strings.ContainsAny(p.Name, `/\:*?"<>|`) || strings.IndexFunc(p.Name, unicode.IsControl) >= 0 || strings.TrimRight(p.Name, " .") != p.Name || len(p.Name) > 255 || p.Size < 0 {
			return invalid
		}
		downloads, err := d.attachmentDownloads()
		if err != nil {
			return invalid
		}
		parent := filepath.Join(downloads, "Sharkode")
		if err := os.MkdirAll(parent, 0700); err != nil {
			return invalid
		}
		folder, err := os.MkdirTemp(parent, ".receiving-")
		if err != nil {
			return invalid
		}
		if err = os.WriteFile(filepath.Join(folder, "part"), nil, 0600); err != nil {
			os.RemoveAll(folder)
			return invalid
		}
		if h.attachments == nil {
			h.attachments = map[string]*receivedAttachment{}
		}
		h.attachments[p.ID] = &receivedAttachment{debitID: uuid(), folder: folder, name: p.Name, size: p.Size, window: p.Window, title: p.WindowTitle}
		entry := h.attachments[p.ID]
		entry.expiry = time.AfterFunc(15*time.Minute, func() {
			h.Lock()
			defer h.Unlock()
			if h.attachments[p.ID] == entry {
				os.RemoveAll(entry.folder)
				delete(h.attachments, p.ID)
			}
		})
		return result("ready")
	}
	e := h.attachments[p.ID]
	if e == nil || e.name != p.Name || e.window != p.Window || e.title != p.WindowTitle || e.size != p.Size {
		return invalid
	}
	if e.saving {
		return reject("文件正在保存中。")
	}
	if e.completed == "" {
		e.expiry.Reset(15 * time.Minute)
	} else {
		e.expiry.Reset(24 * time.Hour)
	}
	partial := filepath.Join(e.folder, "part")
	switch p.Operation {
	case "cancel":
		e.expiry.Stop()
		os.RemoveAll(e.folder)
		delete(h.attachments, p.ID)
		return result("cancelled")
	case "write":
		if e.completed != "" || len(p.Bytes) == 0 || len(p.Bytes) > 262144 || p.Offset < 0 || p.Offset > p.Size-int64(len(p.Bytes)) {
			return invalid
		}
		f, err := os.OpenFile(partial, os.O_RDWR, 0600)
		if err != nil {
			return invalid
		}
		defer f.Close()
		off, err := f.Seek(0, 2)
		if err == nil && off == p.Offset+int64(len(p.Bytes)) {
			stored := make([]byte, len(p.Bytes))
			if _, err := f.ReadAt(stored, p.Offset); err != nil || !bytes.Equal(stored, p.Bytes) {
				return invalid
			}
			return result("written")
		}
		if err != nil || off != p.Offset {
			return invalid
		}
		if _, err = f.Write(p.Bytes); err != nil {
			return reject("电脑无法写入附件。")
		}
		return result("written")
	case "finish":
		if e.completed != "" {
			return result("saved")
		}
		info, err := os.Stat(partial)
		if err != nil || info.Size() != p.Size {
			return invalid
		}
		if meter != nil {
			e.saving = true
			h.Unlock()
			err = meter(e.debitID, "save")
			h.Lock()
			e.saving = false
			if err == accountStatusError(402) {
				return reject("今日免费文件上传次数已用完，明天再试或开通 Pro。")
			}
			defer func() {
				if e.completed == "" {
					go meter(e.debitID, "refund")
				}
			}()
			if err != nil {
				return reject("暂时无法核实文件上传额度，请重试。")
			}
			if h.paused || h.attachments[p.ID] != e || !equalID(h.instance, p.Instance) {
				return invalid
			}
		}
		dir := filepath.Join(filepath.Dir(e.folder), p.ID)
		if err = os.Mkdir(dir, 0700); err != nil {
			return invalid
		}
		dst := filepath.Join(dir, p.Name)
		if err = os.Rename(partial, dst); err != nil {
			os.Remove(dir)
			return reject("电脑无法保存附件。")
		}
		os.Remove(e.folder)
		e.completed = dst
		e.expiry.Reset(24 * time.Hour)
		e.result = "saved"
		return result(e.result)
	case "paste":
		if e.completed == "" {
			return invalid
		}
		if e.result == "saved" || e.result == "savedOnly" {
			e.result = "pastePending"
			h.Unlock()
			outcome := d.pasteAttachment(e.completed, p.Window, e.title, func() bool {
				h.Lock()
				defer h.Unlock()
				return !h.paused && equalID(h.instance, p.Instance) && h.attachments[p.ID] == e
			})
			h.Lock()
			if h.attachments[p.ID] != e {
				return invalid
			}
			e.result = outcome
		}
		return result(e.result)
	case "verify":
		if e.result == "inspect" {
			h.Unlock()
			found := d.attachmentChip(e.completed, p.Window, e.title)
			h.Lock()
			if h.attachments[p.ID] != e {
				return invalid
			}
			if found {
				e.result = "attached"
			}
		}
		return result(e.result)
	case "copyFile":
		clipboard, ok := d.(interface{ copyAttachment(string) bool })
		if !ok || e.completed == "" || !clipboard.copyAttachment(e.completed) {
			return invalid
		}
		return result("copied")
	case "detach":
		if e.result == "removed" {
			return result("removed")
		}
		ctl, ok := d.(interface {
			attachmentControl(string, string, string, bool) bool
		})
		if !ok || (e.result != "attached" && e.result != "inspect") {
			return result("manual")
		}
		if ctl.attachmentControl(e.completed, p.Window, e.title, true) {
			e.result = "removed"
			return result("removed")
		}
		return result("manual")
	case "show":
		if e.completed == "" {
			return invalid
		}
		if err := d.showAttachment(e.completed); err != nil {
			return reject("无法显示文件。")
		}
		return result("shown")
	}
	return invalid
}
func deviceIDPattern(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range strings.ToLower(s) {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
