//go:build !windows

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Opt-in browser fixture runs the real panel and enrollment loop, never writes a real profile.
func TestPanelBrowserFixture(t *testing.T) {
	dir := os.Getenv("SHARKODE_WIN_PANEL_FIXTURE")
	if dir == "" {
		t.Skip("browser integration fixture")
	}
	// Settings forms in this fixture must never write to the developer's profile.
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	if os.Getenv("SHARKODE_WIN_LIVE_QR") != "1" {
		accountHTTP = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			code, body := 204, ""
			switch r.URL.Path {
			case "/v1/enroll/start":
				code, body = 200, `{"Claim":"panel-test-claim","Poll":"panel-test-poll"}`
				if _, e := os.Stat(filepath.Join(dir, "fail")); e == nil {
					code = 503
				}
			case "/v1/enroll/poll":
				if _, e := os.Stat(filepath.Join(dir, "claim")); e == nil {
					code, body = 200, `{"Username":"panel-test","Token":"panel-test-token"}`
				}
			case "/v1/commerce/binding-state":
				code, body = 200, `{"State":"active"}`
			default:
				select {
				case <-time.After(500 * time.Millisecond):
				case <-r.Context().Done():
					return nil, r.Context().Err()
				}
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
		})}
	}
	u, e := localPanel(nil, newHost(&testDesktop{}))
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(u)
	if e = os.WriteFile(filepath.Join(dir, "url"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 900; i++ {
		if _, e = os.Stat(filepath.Join(dir, "done")); e == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("browser fixture timeout")
}
