package peer

import (
	"encoding/json"
	"errors"
	"strings"
)

type inputLink interface {
	InputReady() bool
	SendInput([]byte) error
	ReadInput(int) ([]byte, error)
}

type receipt struct{ id, frame string }
type inputLane struct {
	link    inputLink
	pending []receipt
}

// Only the input worker owns this ordered queue. Keep at most three continuous
// gestures outstanding, matching iOS. Discrete events still await their own ack.
func (l *inputLane) confirm() (receipt, string, error) {
	want := l.pending[0]
	buf, err := l.link.ReadInput(3500)
	if err != nil {
		return want, "", err
	}
	var ack struct{ ID, Reason string }
	if json.Unmarshal(buf, &ack) != nil || !strings.EqualFold(ack.ID, want.id) {
		return want, "", errors.New("电脑未确认操作结果")
	}
	l.pending = l.pending[1:]
	return want, ack.Reason, nil
}
func (l *inputLane) send(b json.RawMessage) (any, error) {
	p := l.link
	if !p.InputReady() || len(b) > 16384 {
		return false, nil
	}
	var action struct {
		ID, Frame string
		Gesture   map[string]json.RawMessage
	}
	if err := json.Unmarshal(b, &action); err != nil {
		return nil, err
	}
	if _, ok := action.Gesture["type"]; ok {
		return false, nil
	}
	var rel struct {
		Phase string `json:"_0"`
	}
	_ = json.Unmarshal(action.Gesture["padRelative"], &rel)
	continuous := action.Gesture["scrollPixels"] != nil || action.Gesture["padWheel"] != nil || rel.Phase == "wheel" || rel.Phase == "dragMove"
	if continuous && len(l.pending) >= 3 {
		prior, reason, err := l.confirm()
		if err != nil {
			return nil, err
		}
		if reason != "" && prior.frame == action.Frame {
			return map[string]string{"reason": reason}, nil
		}
	}
	if err := p.SendInput(b); err != nil {
		return nil, err
	}
	if action.Gesture["pointerMove"] != nil || rel.Phase == "move" {
		return true, nil
	}
	l.pending = append(l.pending, receipt{action.ID, action.Frame})
	if continuous {
		return true, nil
	}
	for len(l.pending) > 0 {
		_, reason, err := l.confirm()
		if err != nil {
			return nil, err
		}
		if len(l.pending) == 0 && reason != "" {
			return map[string]string{"reason": reason}, nil
		}
	}
	return true, nil
}
