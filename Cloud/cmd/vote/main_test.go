package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestBallot(t *testing.T) {
	path := t.TempDir() + "/poll.db"
	p, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	request := func(ip, body string, local bool) (int, result) {
		method := "POST"
		if body == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, "/vote/api", strings.NewReader(body))
		if local {
			r.RemoteAddr = "127.0.0.1:10000"
		}
		r.Header.Set("X-Real-IP", ip)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		var v result
		if w.Code == 200 || w.Code == 409 {
			if json.Unmarshal(w.Body.Bytes(), &v) != nil {
				t.Error("json")
			}
		}
		return w.Code, v
	}
	for _, bad := range []string{"[]", "[0,1,0,0]", "[1,1,null,0,0]", "[4,1,1,0,1]", "[0,0,0,2,1]", "[1,2,1,0,0,0]", "[1,2,1,0,0]{}"} {
		if code, _ := request("192.0.2.3", bad, true); code != 400 {
			t.Fatal(code, bad)
		}
	}
	const body = "[0,3,0,1,0]"
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, v := request("192.0.2.3", body, true)
			if code == 200 {
				wins.Add(1)
			} else if code != 409 {
				t.Error(code)
			}
			if !v.Voted || v.Count != 1 {
				t.Error(v)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal(wins.Load())
	}
	p.db.Close()
	p, err = open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.db.Close()
	if code, v := request("::ffff:192.0.2.3", body, true); code != 409 || v.Votes[1][3] != 1 {
		t.Fatal(code, v)
	}
	if code, v := request("2001:db8::2", body, true); code != 200 || v.Count != 2 {
		t.Fatal(code, v)
	}
	if code, _ := request("2001:db8:0::2", body, true); code != 409 {
		t.Fatal(code)
	}
	if code, _ := request("10.1.1.1", body, false); code != 200 {
		t.Fatal(code)
	}
	if code, _ := request("10.1.1.2", body, false); code != 409 {
		t.Fatal("trusted spoofed header")
	}
	if _, v := request("192.0.2.8", "", true); v.Voted || v.Count != 3 {
		t.Fatal(v)
	}
}
