package peer

import (
	"errors"
	w "github.com/pion/webrtc/v4"
	"time"
)

const micLabel = "sharkode-mic-pcm16-v1"

// Ordered with bounded retransmission lifetime. Never block clicks on audio.
func (p *Link) OpenMic() error {
	life := uint16(90)
	d, e := p.pc.CreateDataChannel(micLabel, &w.DataChannelInit{MaxPacketLifeTime: &life})
	if e == nil {
		p.attach(d)
	}
	return e
}
func (p *Link) MicReady() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mic != nil && p.mic.ReadyState() == w.DataChannelStateOpen
}
func (p *Link) SendMic(b []byte) error {
	p.mu.Lock()
	d := p.mic
	p.mu.Unlock()
	if len(b) == 0 || len(b) > 700 || d == nil || d.BufferedAmount() > 3200 {
		return errors.New("microphone unavailable")
	}
	return d.Send(b)
}
func (p *Link) ReadMic(ms int) ([]byte, error) {
	select {
	case b := <-p.micQ:
		return b, nil
	case <-p.done:
		return nil, errors.New("closed")
	case <-time.After(time.Duration(ms) * time.Millisecond):
		return []byte{0}, nil
	}
}
