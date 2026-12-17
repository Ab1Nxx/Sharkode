package main

import (
	"encoding/json"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSpeechLiveBridge(t *testing.T) {
	up := websocket.Upgrader{}
	auth := http.Header{}
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, e := up.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer s.Close()
		var start struct {
			Header struct {
				ID string `json:"task_id"`
			}
			Payload struct{ Model string }
		}
		if s.ReadJSON(&start) != nil || start.Payload.Model != "qwen-audio-3.1-asr-flash-streaming" {
			t.Error("bad model")
			return
		}
		event := func(name, text string, end bool) {
			s.WriteJSON(map[string]any{"header": map[string]string{"task_id": start.Header.ID, "event": name}, "payload": map[string]any{"output": map[string]any{"sentence": map[string]any{"text": text, "sentence_end": end}}}})
		}
		event("task-started", "", false)
		if k, b, e := s.ReadMessage(); e != nil || k != 2 || len(b) != 3200 {
			return
		}
		event("result-generated", "回", false)
		event("result-generated", "回滚", true)
		event("result-generated", "完成", true)
		var finish map[string]any
		if s.ReadJSON(&finish) != nil {
			return
		}
		event("task-finished", "", false)
	}))
	defer fixture.Close()
	endpoint := "ws" + strings.TrimPrefix(fixture.URL, "http")
	pcm := make([]byte, 3200)
	live := os.Getenv("SHARK_SYNTHETIC_PCM")
	if live != "" {
		var e error
		pcm, e = os.ReadFile(live)
		if e != nil {
			t.Fatal(e)
		}
		endpoint = "wss://" + os.Getenv("PULSE_DASHSCOPE_WORKSPACE") + ".cn-beijing.maas.aliyuncs.com/api-ws/v1/inference"
		auth.Set("Authorization", "Bearer "+os.Getenv("DASHSCOPE_API_KEY"))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, e := up.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer c.Close()
		u, resp, e := websocket.DefaultDialer.Dial(endpoint, auth)
		if e != nil {
			t.Errorf("upstream handshake: %v", e)
			_ = resp
			return
		}
		defer u.Close()
		bridgeSpeech(c, u, true)
	}))
	defer server.Close()
	c, _, e := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	go func() {
		for len(pcm) > 0 {
			n := min(3200, len(pcm))
			if c.WriteMessage(2, pcm[:n]) != nil {
				return
			}
			pcm = pcm[n:]
			if live != "" {
				time.Sleep(100 * time.Millisecond)
			}
		}
		c.WriteMessage(1, []byte("finish"))
	}()
	c.SetReadDeadline(time.Now().Add(20 * time.Second))
	parts := 0
	var confirmed []string
	for {
		_, b, e := c.ReadMessage()
		if e != nil {
			t.Fatal(e)
		}
		var m struct {
			Text        string
			Done        bool
			SentenceEnd bool
		}
		if json.Unmarshal(b, &m) != nil {
			t.Fatal("bad packet")
		}
		if m.SentenceEnd {
			confirmed = append(confirmed, m.Text)
		}
		if m.Done {
			if live == "" && (len(confirmed) != 2 || confirmed[0] != "回滚" || confirmed[1] != "回滚完成" || m.SentenceEnd) {
				t.Fatal("missing or replayed sentence boundary", confirmed)
			}
			if m.Text == "" || live == "" && m.Text != "回滚完成" {
				t.Fatal("bad final")
			}
			t.Logf("partials=%d final=%s", parts, m.Text)
			break
		}
		parts++
	}
}
