package main

import (
	"encoding/json"
	"testing"
)

func TestDirectScope(t *testing.T) {
	for raw, want := range map[string]bool{`{"windows":{}}`: true, `{"control":{"_0":{"gesture":{"type":{}}}}}`: true, `{"attachment":{"_0":{"operation":"write"}}}`: true, `{"attachment":{"_0":{"operation":"finish"}}}`: false, `{"privacyScreen":{}}`: false, `{"windows":{},"status":{}}`: false} {
		var req map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &req) != nil || directAllowed(req) != want {
			t.Fatal(raw)
		}
	}
	var b relayBudget
	b.observe(1, .5)
	b.observe(2, 1.6)
	if !b.low {
		t.Fatal("not constrained")
	}
	b.observe(8, 7.9)
	b.observe(17, 16.9)
	if b.low {
		t.Fatal("not recovered")
	}
}
