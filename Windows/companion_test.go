package main

import (
	"encoding/json"
	"testing"
)

func TestCompanionWindowOnly(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"window":{"_0":"12345"}}`:              true,
		`{"window":{"_0":"$display-1"}}`:         false,
		`{"window":{"_0":"desktop"}}`:            false,
		`{"window":{"_0":""}}`:                   false,
		`{"window":{"_0":"12345"},"control":{}}`: false,
		`{"screen":{}}`:                          false,
	} {
		var request map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &request) != nil || companionAllowed(request) != want || directAllowed(request) {
			t.Errorf("unexpected companion policy for %s", raw)
		}
	}
}
