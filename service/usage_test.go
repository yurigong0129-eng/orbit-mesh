package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	var raw M
	json.Unmarshal([]byte(`{"fromMs":123,"toMs":678,"totals":{"calls":5,"costUsd":3.25,"input":60,"unmeteredCalls":1,"secret":"PRIVATE"},"breakdowns":{"models":[{"key":"gpt","calls":5,"costUsd":3.25,"secret":"PRIVATE"}],"agents":[{"key":"codex","calls":5,"costUsd":3.25}],"accounts":[{"key":"PRIVATE"}]},"series":[{"ts":123,"groups":[{"costUsd":2.0},{"costUsd":1.25}]}]}`), &raw)
	r := usageView(raw, []M{{"agent": "codex", "defaultUsage": M{"planType": "prolite", "email": "PRIVATE"}}})
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "PRIVATE") || !strings.Contains(string(b), "prolite") || num(r["daily"].([]M)[0]["costUsd"]) != 3.25 {
		t.Fatal(string(b))
	}
	if usageView(nil, nil) != nil || usageView(M{"totals": M{"calls": float64(2)}}, nil) != nil {
		t.Fatal("missing estimate")
	}
}
func TestPacked(t *testing.T) {
	r := Result{At: 123, Bots: M{"name": strings.Repeat("跨空间", 13000)}}
	enc := packed(r)
	var out Result
	if len(enc) > 30000 || json.Unmarshal(unpacked(enc), &out) != nil || out.Bots["name"] != r.Bots["name"] {
		t.Fatal("roundtrip")
	}
	if unpacked("z1.broken") != nil || json.Unmarshal(unpacked(r), &out) != nil {
		t.Fatal("legacy or corrupt")
	}
}
