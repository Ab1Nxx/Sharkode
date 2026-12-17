package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestPilotSpeechAdmission(t *testing.T) {
	g := &gateway{dir: t.TempDir(), requests: make(chan struct{}, 2)}
	t.Setenv("DASHSCOPE_API_KEY", "synthetic")
	t.Setenv("PULSE_DASHSCOPE_WORKSPACE", "ws-test")
	t.Setenv("PULSE_SPEECH_MONTHLY_LIMIT", "0") // never connect to a provider
	h := g.pilotHandler()
	const route = "/v1/pilot/speech/live"
	for _, tc := range []struct {
		path, header string
		want         int
	}{
		{"/v1/speech/live", "", 401}, {route, "", 400}, {route, "Authorization", 403}, {route, "Cookie", 403}, {route, "Origin", 403},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		if tc.header != "" {
			r.Header.Set(tc.header, "synthetic")
		}
		w := httptest.NewRecorder()
		if tc.path == "/v1/speech/live" {
			g.handler().ServeHTTP(w, r)
		} else {
			h.ServeHTTP(w, r)
		}
		if w.Code != tc.want {
			t.Fatalf("%v: %d", tc, w.Code)
		}
	}
	s := httptest.NewServer(h)
	defer s.Close()
	check := func(limit, expect string) {
		t.Helper()
		t.Setenv("PULSE_PILOT_SPEECH_DAILY_LIMIT", limit)
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(s.URL, "http")+route, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetReadDeadline(time.Now().Add(3 * time.Second))
		var reply struct {
			Done  bool
			Error string
		}
		if err := c.ReadJSON(&reply); err != nil || !reply.Done || !strings.Contains(reply.Error, expect) {
			t.Fatalf("limit=%s got %+v err=%v", limit, reply, err)
		}
	}
	check("", "暂未开放")
	check("unlimited", "暂未开放")
	check("1", "本月")
	check("1", "今日")
}
func TestPilotSpeechRateLimit(t *testing.T) {
	t.Setenv("DASHSCOPE_API_KEY", "")
	g := &gateway{}
	for i := 0; i < 22; i++ {
		r := httptest.NewRequest(http.MethodGet, "/v1/pilot/speech/live", nil)
		r.RemoteAddr = "127.0.0.1:4321"
		r.Header.Set("X-Real-IP", "192.0.2.1")
		if i == 21 {
			r.Header.Set("X-Real-IP", "192.0.2.2")
		}
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set("Connection", "upgrade")
		w := httptest.NewRecorder()
		g.pilotSpeech(w, r)
		expected := 503
		if i == 20 {
			expected = 429
		}
		if w.Code != expected {
			t.Fatalf("request %d: status=%d", i, w.Code)
		}
	}
}

func TestPilotSpeechBinding(t *testing.T) {
	const id = "01234567-89ab-cdef-0123-456789abcdef"
	const auth = "Bearer test:9999999999:dev." + id + ".nonce:signature"
	for _, state := range []string{"active", "revoked", "unknown"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != auth || r.Method != "POST" || r.Header.Get("Cookie") != "" {
				t.Error("invalid binding request")
			}
			raw, _ := io.ReadAll(r.Body)
			if string(raw) != "{\"device\":\""+id+"\"}" {
				t.Error("wrong device")
			}
			io.WriteString(w, "{\"state\":\""+state+"\"}")
		}))
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Authorization", auth)
		if pilotBinding(r, s.URL) != (state == "active") {
			t.Error(state)
		}
		s.Close()
	}
}

func TestPilotGuestExhaustionDoesNotBlockBound(t *testing.T) {
	t.Setenv("DASHSCOPE_API_KEY", "synthetic")
	t.Setenv("PULSE_DASHSCOPE_WORKSPACE", "ws-test")
	t.Setenv("PULSE_SPEECH_MONTHLY_LIMIT", "0") // stop before contacting provider
	t.Setenv("PULSE_PILOT_SPEECH_DAILY_LIMIT", "1")
	g := &gateway{dir: t.TempDir(), requests: make(chan struct{}, 2)}
	binding := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.Header.Get("Authorization"), ":active") {
			io.WriteString(w, `{"state":"active"}`)
		} else {
			io.WriteString(w, `{"state":"revoked"}`)
		}
	}))
	defer binding.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { g.acceptPilotSpeech(w, r, binding.URL) }))
	defer srv.Close()
	for _, tc := range []struct{ token, expect string }{{"", "本月"}, {"", "访客"}, {"active", "本月"}, {"revoked", "403"}, {"", "访客"}} {
		h := http.Header{}
		if tc.token != "" {
			h.Set("Authorization", "Bearer test:9999999999:dev.01234567-89ab-cdef-0123-456789abcdef.nonce:"+tc.token)
		}
		c, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/pilot/speech/live", h)
		if tc.expect == "403" && err != nil && resp != nil && resp.StatusCode == 403 {
			resp.Body.Close()
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var reply struct{ Error string }
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		err = c.ReadJSON(&reply)
		c.Close()
		if err != nil || !strings.Contains(reply.Error, tc.expect) {
			t.Fatalf("expected %s, got %q %v", tc.expect, reply.Error, err)
		}
	}
}
