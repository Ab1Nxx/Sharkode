package main

import (
	"net/http"
	"os"
	"time"
)

// Match only the authenticated principal. Absolute expiry survives restarts.
func directOnly(user string) bool {
	if user == "" || user != os.Getenv("SHARKODE_DIRECT_USER") {
		return false
	}
	until, err := time.Parse(time.RFC3339, os.Getenv("SHARKODE_DIRECT_UNTIL"))
	return err == nil && time.Now().Before(until)
}

func allowDirectCall(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-Sharkode-Video") == "relay" {
		http.Error(w, "direct_required", http.StatusForbidden)
		return false
	}
	// Legacy builds without route metadata cannot distinguish frame polling.
	if !clientBuild.MatchString(r.Header.Get("X-Sharkode-Client")) {
		http.Error(w, "client_update_required", http.StatusPreconditionFailed)
		return false
	}
	return true
}
