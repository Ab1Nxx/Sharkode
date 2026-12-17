package main

import "errors"

type voiceFocus int

const (
	keepFocus voiceFocus = iota
	focusGeneric
	focusAgent
)

// A verified click identifies the window, but an Electron renderer can keep
// its HWND while replacing the editor or moving focus to a search field.
func planVoiceFocus(ctx screenContext, app string, automatic bool, tappedTitle string) (voiceFocus, error) {
	if ctx.pinned != "" && agentName(app) == "Antigravity" {
		if !automatic && tappedTitle != ctx.title {
			return keepFocus, errors.New("Antigravity 对话已变化，请重新点选消息框。")
		}
		return focusAgent, nil
	}
	if automatic {
		return focusGeneric, nil
	}
	return keepFocus, nil
}
