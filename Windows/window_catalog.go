package main

import "strings"

// Discovery can include minimized windows. Capture and input still require
// a fresh, visible, non-minimized windowGeometry for the same PID and HWND.
type catalogWindow struct {
	visible, minimized, bounds, owned, large, cloaked bool
	ownerUnknown                                      bool
	style, extended                                   uint32
	title, class                                      string
}

func (w catalogWindow) selectable() bool {
	if !w.visible || w.cloaked || (!w.minimized && !w.bounds) {
		return false
	}
	const (
		tool       = 0x80
		noActivate = 0x08000000
		appWindow  = 0x40000
		child      = 0x40000000
		caption    = 0x00c00000
		thickFrame = 0x40000
	)
	if w.extended&noActivate != 0 || w.style&child != 0 {
		return false
	}
	switch w.class {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "#32768", "tooltips_class32":
		return false
	}
	titled := strings.TrimSpace(w.title) != ""
	// Keep owned tool dialogs, including modal prompts. Err on the side of
	// keeping a dialog if Windows could not determine its owner.
	if w.extended&tool != 0 {
		return titled && w.class == "#32770" && (w.owned || w.ownerUnknown)
	}
	if titled {
		return true
	}
	// Untitled top-level apps may draw their own frame.
	return w.extended&appWindow != 0 || !w.owned && (w.style&caption == caption || w.style&thickFrame != 0 || w.large && w.style&0x80000000 != 0)
}
