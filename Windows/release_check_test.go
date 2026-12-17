package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type releaseTransport string

func (t releaseTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(t))), Header: http.Header{}}, nil
}
func TestManualReleaseCheck(t *testing.T) {
	c, b := http.DefaultClient, releaseBuild
	defer func() { http.DefaultClient = c; releaseBuild = b }()
	for _, tc := range []struct {
		local, manifest string
		status          int
		newer           bool
	}{{"111", "ok", 200, true}, {"112", "ok", 200, false}, {"113", "ok", 200, false}, {"112", "bad", 503, false}} {
		body := tc.manifest
		if body == "ok" {
			body = `url:"/downloads/1.0.4-112/Sharkode-Windows-x64.zip",url:"/downloads/1.0.4-112/Sharkode-Windows-arm64.zip"`
		}
		http.DefaultClient = &http.Client{Transport: releaseTransport(body)}
		releaseBuild = tc.local
		w := httptest.NewRecorder()
		publishedRelease(w, httptest.NewRequest("GET", "/", nil))
		if w.Code != tc.status {
			t.Fatal(w.Code, tc)
		}
		if w.Code == 200 {
			var n struct {
				Available bool
				Version   string
			}
			if json.Unmarshal(w.Body.Bytes(), &n) != nil || n.Available != tc.newer || n.Version != "1.0.4" {
				t.Fatal(w.Body.String())
			}
		}
	}
}
