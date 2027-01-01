package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMembershipProviders(t *testing.T) {
	g := M{"ok": true, "agent": "grok", "capturedAt": "2027-01-01T09:18:28Z", "creditsSummary": "PRIVATE", "windows": []any{M{"label": "7d", "remainingPercent": 98.0, "resetAt": "2027-01-02T13:47:15.521Z"}}}
	a := []M{{"type": "accounts", "agent": "claude", "defaultSignedIn": true, "defaultUsage": g}, {"type": "accounts", "agent": "antigravity", "defaultUsage": M{"windows": []any{M{"label": "7d", "pool": "Claude / GPT", "remainingPercent": 27.0}}}}}
	merged := withGrokUsage(a, []M{g, {"agent": "kimi", "windows": g["windows"]}})
	merged = withGrokUsage(merged, []M{g})
	rows := quotaView(merged, nil, nil, nil, nil, Network{})["rows"].([]M)
	if len(rows) != 2 || rows[0]["pool"] != "Claude / GPT" || rows[1]["agent"] != "grok" || rows[1]["value"] != 98.0 || rows[1]["reset"] != timestamp("2027-01-02T13:47:15.521Z") {
		t.Fatalf("bad subscription mapping %#v", rows)
	}
	if b, _ := json.Marshal(rows); strings.Contains(string(b), "PRIVATE") {
		t.Fatal("leaked source metadata")
	}
	if len(withGrokUsage(nil, []M{{"agent": "grok", "ok": false, "windows": g["windows"]}})) != 0 {
		t.Fatal("failed source must stay unknown")
	}
}
