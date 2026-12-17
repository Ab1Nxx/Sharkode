package peer

import (
	"errors"
	"fmt"
	"testing"
)

type fakeInput struct {
	sent int
	acks []string
}

func (p *fakeInput) InputReady() bool       { return true }
func (p *fakeInput) SendInput([]byte) error { p.sent++; return nil }
func (p *fakeInput) ReadInput(int) ([]byte, error) {
	if len(p.acks) == 0 {
		return nil, errors.New("premature wait")
	}
	a := p.acks[0]
	p.acks = p.acks[1:]
	return []byte(a), nil
}
func TestBoundedGestures(t *testing.T) {
	p := &fakeInput{}
	lane := inputLane{link: p}
	send := func(i int, gesture string) any {
		v, e := lane.send([]byte(fmt.Sprintf(`{"id":"%d","frame":"f","gesture":{%s}}`, i, gesture)))
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	send(1, `"scrollPixels":{}`)
	send(2, `"padRelative":{"_0":"wheel"}`)
	send(3, `"padRelative":{"_0":"dragMove"}`)
	if p.sent != 3 || len(lane.pending) != 3 {
		t.Fatal(lane)
	}
	p.acks = []string{`{"id":"1"}`, `{"id":"2"}`, `{"id":"3"}`, `{"id":"4"}`, `{"id":"6","reason":"blocked"}`}
	send(4, `"scrollPixels":{}`)
	send(5, `"padRelative":{"_0":"move"}`)
	if len(lane.pending) != 3 || len(p.acks) != 4 {
		t.Fatal(lane)
	}
	if send(6, `"click":{}`).(map[string]string)["reason"] != "blocked" || len(lane.pending) != 0 {
		t.Fatal(lane)
	}
	p.acks = []string{`{"id":"99"}`}
	if _, err := lane.send([]byte(`{"id":"7","gesture":{"manualKey":{}}}`)); err == nil {
		t.Fatal("wrong ack accepted")
	}
}
