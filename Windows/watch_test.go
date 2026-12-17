package main

import "testing"

func TestWindowWatch(t *testing.T) {
	w := watchProgress{}
	for i, p := range [][2]string{{"running", "running"}, {"running", ""}, {"approval", "approval"}, {"approval", ""}, {"input_required", "input_required"}, {"", ""}, {"idle", ""}, {"idle", "turn_finished"}, {"idle", ""}, {"running", "running"}, {"running", ""}, {"idle", ""}, {"idle", "turn_finished"}} {
		if w.observe(p[0]) != p[1] {
			t.Fatal(i)
		}
	}
	if watchKey("a", "Cursor", "b") == "" || watchKey("a", "Other", "b") != "" || watchKey("a", "Code", "b") == watchKey("a", "Code", "c") {
		t.Fatal("window identity")
	}
}

func TestAgentWindowIdentity(t *testing.T) {
	for app, want := range map[string]string{"Cursor": "Cursor", "Google Antigravity": "Antigravity", "DeepSeek-Harness": "DeepSeek Harness", "Cursor Settings Helper": ""} {
		if got := agentName(app); got != want || (watchKey("device", app, "window") != "") != (want != "") {
			t.Errorf("unexpected watch identity for %q: %q", app, got)
		}
	}
}

func TestCodexWatchSurvivesConversationChange(t *testing.T) {
	key := watchKey("17/a", "Codex", "工作会话")
	if key == "" || key != watchKey("17/a", "codex", "Sharkode演示会话") {
		t.Fatal("changing conversations dropped Codex watch")
	}
	for _, id := range []string{"17/b", "18/a"} {
		if watchKey(id, "Codex", "工作会话") == key {
			t.Fatal("watch followed a different process or window")
		}
	}
}

func TestChatGPTWatchAfterFirstReply(t *testing.T) {
	key := watchKey("12/ab", "ChatGPT", "New chat")
	if key == "" || key != watchKey("12/ab", "chatgpt", "New title") || key == watchKey("12/ac", "ChatGPT", "New title") || key == watchKey("12/ab", "Codex", "New title") {
		t.Fatal("watch must stay with the same ChatGPT window")
	}
	var w watchProgress
	for i, s := range []string{"idle", "running", "idle", "idle", "idle"} {
		if (w.observe(s) == "turn_finished") != (i == 3) {
			t.Fatal(i)
		}
	}
}
