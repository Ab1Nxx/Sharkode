package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var errSpeechMonthlyLimit = errors.New("monthly speech limit reached")

// DashScope allows the gateway's IPv4 egress address.
func dialSpeech(ctx context.Context, _ string, address string) (net.Conn, error) {
	return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp4", address)
}

var speechTransport = &http.Transport{DialContext: dialSpeech, IdleConnTimeout: 90 * time.Second}

// At Beijing list prices, even 7,168 input and 1,024 output tokens cost
// less than one fen. Keep the full reservation even on timeout or restart.
func (g *gateway) reserveSpeech(now time.Time) error {
	month := now.In(time.FixedZone("Asia/Shanghai", 8*3600))
	if os.Getenv("PULSE_SPEECH_MONTHLY_LIMIT") != "unlimited" && month.Month() != month.Add(time.Minute).Month() {
		return errors.New("month rollover")
	}
	limit := 1000
	if raw := os.Getenv("PULSE_SPEECH_MONTHLY_LIMIT"); raw == "unlimited" {
		limit = -1
	} else if raw != "" {
		configured, parseErr := strconv.Atoi(raw)
		if parseErr != nil || configured < 0 {
			return errors.New("invalid monthly speech limit")
		}
		limit = configured
	}
	return g.reserveSpeechCount("qwen-asr-"+month.Format("2006-01"), limit)
}

func (g *gateway) reserveSpeechCount(counter string, limit int) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	name := filepath.Join(g.dir, counter)
	data, err := os.ReadFile(name)
	used := 0
	if err == nil {
		used, err = strconv.Atoi(string(data))
	} else if os.IsNotExist(err) {
		err = nil
	}
	if err != nil || used < 0 {
		return errors.New("budget unavailable")
	}
	if limit >= 0 && used >= limit {
		return errSpeechMonthlyLimit
	}
	// One server process owns this state directory. Sync both file and directory
	// before granting a billable request, so restarting cannot restore quota.
	f, err := os.CreateTemp(g.dir, ".speech-quota-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(strconv.Itoa(used + 1))
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), name); err != nil {
		return err
	}
	dir, err := os.Open(g.dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
func (g *gateway) speech(w http.ResponseWriter, r *http.Request) {
	owner := g.principal(r)
	if owner == "" || deviceScope(r) != "" {
		w.WriteHeader(401)
		return
	}
	key := os.Getenv("DASHSCOPE_API_KEY")
	workspace := os.Getenv("PULSE_DASHSCOPE_WORKSPACE")
	if !strings.HasPrefix(workspace, "ws-") || strings.Trim(workspace, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		w.WriteHeader(503)
		return
	}
	if key == "" || owner != os.Getenv("PULSE_SPEECH_USER") {
		w.WriteHeader(503)
		return
	}
	if r.Header.Get("Content-Type") != "audio/pcm" {
		w.WriteHeader(415)
		return
	}
	select {
	case g.requests <- struct{}{}:
		defer func() { <-g.requests }()
	default:
		w.WriteHeader(429)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 90*32000))
	if err != nil || len(body) < 3200 || len(body)%2 != 0 {
		w.WriteHeader(400)
		return
	}
	if err = g.reserveSpeech(time.Now()); err != nil {
		w.WriteHeader(429)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 18*time.Second)
	defer cancel()
	result, err := recognize(ctx, "https://"+workspace+".cn-beijing.maas.aliyuncs.com/api/v1/services/aigc/multimodal-generation/generation", key, body)
	if err != nil {
		w.WriteHeader(502)
		return
	}
	respond(w, map[string]string{"text": result})
}

func recognize(ctx context.Context, endpoint, key string, pcm []byte) (string, error) {
	var wave bytes.Buffer
	wave.WriteString("RIFF")
	write32 := func(value int) { _ = binary.Write(&wave, binary.LittleEndian, uint32(value)) }
	write32(36 + len(pcm))
	wave.WriteString("WAVEfmt ")
	write32(16)
	wave.Write([]byte{1, 0, 1, 0})
	write32(16000)
	write32(32000)
	wave.Write([]byte{2, 0, 16, 0})
	wave.WriteString("data")
	write32(len(pcm))
	wave.Write(pcm)
	audio := map[string]any{"type": "input_audio", "input_audio": map[string]string{"data": "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(wave.Bytes())}}
	payload := map[string]any{"model": "qwen-audio-3.1-asr-flash", "input": map[string]any{"messages": []any{map[string]any{"role": "user", "content": []any{audio}}}}, "parameters": map[string]any{"format": "wav", "sample_rate": 16000, "vocabulary": map[string]int{"Sharkode": 4, "Codex": 3, "SwiftUI": 3, "GitHub": 3, "TestFlight": 3, "OpenClaw": 3}}}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-DashScope-SSE", "disable")
	client := http.Client{Transport: speechTransport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", errors.New("speech provider rejected request")
	}
	var result struct{ Output struct{ Text string } }
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result); err != nil {
		return "", err
	}
	text := strings.TrimSpace(result.Output.Text)
	if text == "" {
		return "", errors.New("empty transcription")
	}
	return text, nil
}
