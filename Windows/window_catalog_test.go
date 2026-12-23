package main

import "testing"

func TestWindowSelection(t *testing.T) {
	for _, tc := range []struct {
		name string
		w    catalogWindow
		want bool
	}{
		{"open", catalogWindow{visible: true, bounds: true, title: "Document"}, true},
		{"minimized", catalogWindow{visible: true, minimized: true, title: "Document"}, true},
		{"titled desktop", catalogWindow{visible: true, bounds: true, title: "Program Manager", class: "Progman"}, false},
		{"titled taskbar", catalogWindow{visible: true, bounds: true, title: "Taskbar", class: "Shell_TrayWnd"}, false},
		{"titled tool", catalogWindow{visible: true, bounds: true, title: "StatusBarWnd", extended: 0x80}, false},
		{"titled overlay", catalogWindow{visible: true, bounds: true, title: "Input", extended: 0x08000000}, false},
		{"titled child", catalogWindow{visible: true, bounds: true, title: "Pane", style: 0x40000000}, false},
		{"explorer folder", catalogWindow{visible: true, bounds: true, title: "Program Manager", class: "CabinetWClass"}, true},
		{"ownerless helper dialog", catalogWindow{visible: true, bounds: true, title: "Helper", class: "#32770", style: 0x94cc004c, extended: 0x10180}, false},
		{"notepad save as", catalogWindow{visible: true, bounds: true, title: "Save as", class: "#32770", owned: true, style: 0x96cc02c4, extended: 0x10101}, true},
		{"standalone standard dialog", catalogWindow{visible: true, bounds: true, title: "Login", class: "#32770"}, true},
		{"tool dialog owner unknown", catalogWindow{visible: true, bounds: true, title: "Confirm", class: "#32770", ownerUnknown: true, extended: 0x80}, true},
		{"owned dialog", catalogWindow{visible: true, bounds: true, title: "Save as", class: "#32770", owned: true, extended: 0x80}, true},
		{"owned popup", catalogWindow{visible: true, bounds: true, title: "Sign in", owned: true}, true},
		{"cloaked host", catalogWindow{visible: true, bounds: true, title: "Settings", cloaked: true}, false},
		{"cloaked untitled", catalogWindow{visible: true, bounds: true, style: 0xc00000, cloaked: true}, false},
		{"nonactivating dialog", catalogWindow{visible: true, bounds: true, title: "Hint", class: "#32770", extended: 0x08000080}, false},
		{"hidden tray", catalogWindow{title: "Tray"}, false},
		{"untitled resizable", catalogWindow{visible: true, bounds: true, style: 0x40000}, true},
		{"untitled app", catalogWindow{visible: true, bounds: true, extended: 0x40000}, true},
		{"untitled borderless", catalogWindow{visible: true, bounds: true, large: true, style: 0x80000000}, true},
		{"toolbar", catalogWindow{visible: true, bounds: true, style: 0xc00000, extended: 0x80}, false},
		{"shell", catalogWindow{visible: true, bounds: true, style: 0xc00000, class: "WorkerW"}, false},
		{"empty bounds", catalogWindow{visible: true, title: "empty"}, false},
		{"overlay", catalogWindow{visible: true, bounds: true, large: true, style: 0x80000000, extended: 0x08000000}, false},
	} {
		if tc.w.selectable() != tc.want {
			t.Error(tc.name)
		}
	}
}
