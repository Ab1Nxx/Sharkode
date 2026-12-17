package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestVoiceFocusRouting(t *testing.T) {
	for _, tc := range []struct {
		app, window, previous string
		auto                  bool
		want                  voiceFocus
		reject                bool
	}{
		{"Antigravity", "42/a1", "", true, focusAgent, false},
		{"GOOGLE ANTIGRAVITY", "42/a1", "Chat", false, focusAgent, false},
		{"Antigravity IDE", "42/a1", "Previous chat", false, keepFocus, true},
		{"Antigravity", "", "", false, keepFocus, false},
		{"Antigravity Helper", "42/a1", "", true, focusGeneric, false},
		{"Code", "42/a1", "Chat", false, keepFocus, false},
		{"Cursor", "42/a1", "", true, focusGeneric, false},
	} {
		got, err := planVoiceFocus(screenContext{pinned: tc.window, title: "Chat"}, tc.app, tc.auto, tc.previous)
		if got != tc.want || (err != nil) != tc.reject {
			t.Errorf("%+v: mode %d error %v", tc, got, err)
		}
	}
}

func TestExpiredVoiceTapDoesNotRequestAutomaticFocus(t *testing.T) {
	d := &testDesktop{}
	h := newHost(d)
	id := uuid()
	h.frames[id] = screenContext{pinned: "42/a1", title: "Chat", at: time.Now()}
	h.focusID, h.focusWindow = uuid(), "42/a1"
	for _, focus := range []string{uuid(), h.focusID} {
		if focus == h.focusID {
			h.focusWindow = "42/a2"
		}
		req, err := json.Marshal(object{"_0": object{
			"id": uuid(), "instance": h.instance, "frame": id, "focus": focus,
			"gesture": object{"type": object{"_0": "test", "_1": true}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if got := h.handle(map[string]json.RawMessage{"control": req}); got["rejected"] == nil || d.calls != 0 {
			t.Fatalf("stale focus reached desktop: %v", got)
		}
	}
}
