//go:build natlab

package peer

import (
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	w "github.com/pion/webrtc/v4"
)

// Passive listener is loopback-only and exists only in this experiment.
// A passing test says nothing about reachability through a public firewall.
func TestLoopbackICETCP(t *testing.T) {
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	mux := ice.NewTCPMuxDefault(ice.TCPMuxParams{Listener: listener, ReadBufferSize: 16384, WriteBufferSize: 256 << 10})
	defer mux.Close()
	makePC := func(passive bool) *w.PeerConnection {
		var s w.SettingEngine
		s.SetNetworkTypes([]w.NetworkType{w.NetworkTypeTCP4})
		s.SetIncludeLoopbackCandidate(true)
		s.SetIPFilter(func(ip net.IP) bool { return ip.IsLoopback() })
		if passive {
			s.SetICETCPMux(mux)
		}
		p, err := w.NewAPI(w.WithSettingEngine(s)).NewPeerConnection(w.Configuration{})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	phone, desktop := makePC(false), makePC(true)
	defer phone.Close()
	defer desktop.Close()
	viewer := &Link{pc: phone, done: make(chan struct{}), planner: newPathPlanner()}
	viewer.vid.packets = make(chan receivedVideo, videoQueueSize)
	viewer.wire.origin = time.Now()
	defer close(viewer.done)
	phone.OnTrack(viewer.receiveVideo)
	if err := viewer.EnableVideoReceiver(); err != nil {
		t.Fatal(err)
	}
	source := &Link{pc: desktop}
	got := make(chan string, 1)
	desktop.OnDataChannel(func(d *w.DataChannel) { d.OnMessage(func(m w.DataChannelMessage) { got <- string(m.Data) }) })
	d, err := phone.CreateDataChannel(label, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.OnOpen(func() { _ = d.SendText("test") })
	exchange := func(src, dst *w.PeerConnection, desc w.SessionDescription, err error) {
		if err != nil {
			t.Fatal(err)
		}
		ready := w.GatheringCompletePromise(src)
		if err = src.SetLocalDescription(desc); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ready:
		case <-time.After(2 * time.Second):
			t.Fatal("gather timeout")
		}
		if strings.Contains(strings.ToLower(src.LocalDescription().SDP), " udp ") {
			t.Fatal("unexpected UDP candidate")
		}
		if err = dst.SetRemoteDescription(*src.LocalDescription()); err != nil {
			t.Fatal(err)
		}
	}
	o, e := phone.CreateOffer(nil)
	exchange(phone, desktop, o, e)
	if err := source.enableSender(); err != nil {
		t.Fatal(err)
	}
	a, e := desktop.CreateAnswer(nil)
	exchange(desktop, phone, a, e)
	select {
	case s := <-got:
		if s != "test" {
			t.Fatal("unexpected payload")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no inbound TCP path")
	}

	for seq := byte(1); seq <= 3; seq++ {
		data := []byte{0, 0, 0, 3, 0x65, seq, 0x80}
		if e = source.WriteVideo([]byte{seq}, data, int64(seq)*3000); e != nil {
			t.Fatal(e)
		}
		frame, err := viewer.ReadVideo(1000)
		if err != nil || !slices.Equal(frame, append([]byte{0, 0, 0, 1, seq}, data...)) {
			t.Fatalf("ICE-TCP video mismatch %x %v", frame, err)
		}
	}
}
