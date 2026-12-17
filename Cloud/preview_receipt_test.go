package main

import (
	"encoding/json"
	"github.com/gorilla/websocket"
	bolt "go.etcd.io/bbolt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMatchedPreviewReceipt(t *testing.T) {
	b, err := openBusiness(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	g := gateway{dir: t.TempDir(), biz: b, signing: random(32), streams: map[string]*liveRoom{}}
	defer g.flushRoute()
	now := time.Now()
	day := bizDate(now).Format(time.DateOnly)
	const device = "10000000-0000-4000-8000-000000000001"
	const session = "20000000-0000-4000-8000-000000000001"
	const opening = "30000000-0000-4000-8000-000000000001"
	const another = "40000000-0000-4000-8000-000000000001"
	const body = `{"OS":"ios","Build":289,"Host":"macos","Kind":"open","Quality":"auto","Network":"wifi","Points":[{"Event":"attempt","Attempt":1},{"Event":"relayVisible","Attempt":1,"Ms":500}]}`
	raw, _ := json.Marshal(credential{RegisteredAt: now.Unix()})
	if err := os.WriteFile(filepath.Join(g.dir, "user-reader"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	room := new(liveRoom)
	g.streams["reader/"+device+"/"+session] = room
	post := func(user, dev, id, header, input string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(input))
		r.SetPathValue("device", dev)
		r.Header.Set("X-Sharkode-Visible-Preview", header)
		w := httptest.NewRecorder()
		g.openingEvent(w, r, user, id)
		if w.Code != 204 {
			t.Fatalf("receipt affected endpoint %d", w.Code)
		}
	}
	post("reader", device, opening, session, body)
	if room.receipt.Load() != nil {
		t.Fatal("no server delivery")
	}
	room.delivered.Store(true)
	post("reader", device, opening, "", body)
	post("reader", device, opening, session+"bad", body)
	post("reader", device, opening, another, body)
	post("reader", another, opening, session, body)
	post("unrelated", device, opening, session, body)
	post("reader", device, another, session, strings.Replace(body, "relayVisible", "visible", 1))
	if room.receipt.Load() != nil {
		t.Fatal("wrong recipient, missing or direct report acknowledged")
	}
	post("reader", device, opening, session, body)
	receipt := room.receipt.Load()
	if receipt == nil || receipt.newDay != day {
		t.Fatalf("missing new user receipt %v", receipt)
	}
	next := new(liveRoom)
	next.delivered.Store(true)
	g.streams["reader/"+device+"/"+another] = next
	post("reader", device, opening, another, body)
	if next.receipt.Load() != nil {
		t.Fatal("reused opening on a second link")
	}
	post("reader", device, another, another, body)
	if r := next.receipt.Load(); r == nil || r.newDay != "" {
		t.Fatal("direct already visible")
	}
	for _, user := range []string{"unknown", "old", "apple-no-date"} {
		stamp := int64(0)
		if user == "old" {
			stamp = now.Add(-48 * time.Hour).Unix()
		}
		data, _ := json.Marshal(credential{RegisteredAt: stamp})
		if err := os.WriteFile(filepath.Join(g.dir, "user-"+user), data, 0600); err != nil {
			t.Fatal(err)
		}
		existing := new(liveRoom)
		existing.delivered.Store(true)
		g.streams[user+"/"+device+"/"+session] = existing
		post(user, device, opening, session, body)
		if r := existing.receipt.Load(); r == nil || r.newDay != "" {
			t.Fatal("existing or undated account counted as a new user")
		}
	}
}

func TestShownPreviewAccounting(t *testing.T) {
	b, err := openBusiness(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	g := gateway{biz: b, signing: random(32)}
	now := time.Now()
	day := "2026-12-16"
	r := &previewReceipt{newDay: day}
	var u relayUsage
	send := func(sec int, receipt *previewReceipt) {
		g.recordDelivery(&u, "fixture", day, 500, now.Add(time.Duration(sec)*time.Second), receipt)
	}
	send(0, nil)
	for _, s := range []int{8, 22, 39, 55} {
		send(s, r)
	}
	if u.qualified {
		t.Fatal("pre-confirmation or idle gap counted as a continuous session")
	}
	send(69, r)
	if !u.qualified {
		t.Fatal("missing 30 second stream")
	}
	u = relayUsage{}
	for _, s := range []int{70, 85, 100} {
		send(s, r)
	}
	g.recordDelivery(&u, "fixture", "2026-12-17", 200, now.Add(105*time.Second), r)
	g.flushRoute()
	if err = b.db.View(func(tx *bolt.Tx) error {
		for field, want := range map[string]int{day + "/relayStarts": 2, day + "/relayDownBytes": 4500, day + "/relayShownBytes": 4000, day + "/relayShownStarts": 2, day + "/relayShownUs": 74000000, day + "/relayNew30": 1, day + "/relayNewBytes": 4000, "2026-12-17/relayShownUs": 0, "2026-12-17/relayShownBytes": 200, "2026-12-17/relayNewBytes": 0} {
			n, e := counter(tx, "/transport/"+field)
			if e != nil || n != want {
				t.Errorf("%s %d want %d err %v", field, n, want, e)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Use a real loopback room to exercise both authenticated routes. Nothing
// involving the optional receipt may unlock or reconfigure a relay.
func TestPreviewReceiptOverHTTP(t *testing.T) {
	f := mailSetup(t)
	g := f.g
	g.requests = make(chan struct{}, 8)
	defer g.flushRoute()
	const u = "new-viewer"
	const device = "10000000-0000-4000-8000-000000000001"
	const session = "20000000-0000-4000-8000-000000000001"
	const opening = "30000000-0000-4000-8000-000000000001"
	c := credential{Salt: random(16), Hash: random(32), RegisteredAt: time.Now().Unix()}
	if err := publishCredential(g.dir, u, c, false); err != nil {
		t.Fatal(err)
	}
	if err := g.biz.db.Update(func(tx *bolt.Tx) error {
		return save(tx, "accounts", u, customer{GrantUntil: time.Now().Add(time.Hour).Unix()})
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(f.public)
	defer server.Close()
	viewerToken := g.issue(u, c, "mobile", time.Hour)
	hostToken := g.issue(u, c, "dev."+device+".nonce", time.Hour)
	dial := func(role, token string) *websocket.Conn {
		t.Helper()
		url := "ws" + strings.TrimPrefix(server.URL, "http") + "/v1/preview/" + device + "/" + session + "/" + role
		ws, resp, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": []string{"Bearer " + token}, "X-Sharkode-Meter": []string{"1"}})
		if err != nil {
			if resp != nil {
				t.Fatal(err, resp.StatusCode)
			}
			t.Fatal(err)
		}
		return ws
	}
	host := dial("host", hostToken)
	defer host.Close()
	viewer := dial("viewer", viewerToken)
	defer viewer.Close()
	frame := func() {
		t.Helper()
		if err := host.WriteMessage(websocket.BinaryMessage, []byte("fixture")); err != nil {
			t.Fatal(err)
		}
		viewer.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, b, err := viewer.ReadMessage(); err != nil || string(b) != "fixture" {
			t.Fatal("relay", err)
		}
	}
	frame()
	path := "/v1/routes/" + device + "/" + opening + "/experience"
	post := func(tok string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", path, strings.NewReader(`{"OS":"ipad","Build":290,"Host":"windows","Kind":"open","Quality":"auto","Network":"wifi","Points":[{"Event":"attempt","Attempt":1},{"Event":"relayVisible","Attempt":1,"Ms":500}]}`))
		r.Header.Set("Authorization", "Bearer "+tok)
		r.Header.Set("X-Sharkode-Visible-Preview", session)
		w := httptest.NewRecorder()
		f.public.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("status %d expected %d", w.Code, want)
		}
	}
	post("wrong", 401)
	post(hostToken, 403)
	post(viewerToken, 204)
	post(viewerToken, 204)
	frame()
	// A reply travels in the opposite direction. It must not count as delivery.
	if err := viewer.WriteMessage(websocket.BinaryMessage, []byte("input")); err != nil {
		t.Fatal(err)
	}
	host.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := host.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		g.flushRoute()
		var report struct {
			Days []struct{ RelayShownBytes, RelayDownBytes, RelayShownStarts, RelayNewBytes int }
		}
		resp, err := g.overview(1, bizDate(time.Now()))
		if err != nil {
			t.Fatal(err)
		}
		bytes, err := json.Marshal(resp)
		if err != nil || json.Unmarshal(bytes, &report) != nil || len(report.Days) != 1 {
			t.Fatal("bad daily overview")
		}
		d := report.Days[0]
		if d.RelayShownBytes == 7 && d.RelayDownBytes == 14 && d.RelayShownStarts == 1 && d.RelayNewBytes == 7 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("bad delivery totals %+v", d)
		}
		time.Sleep(time.Millisecond * 5)
	}
}
