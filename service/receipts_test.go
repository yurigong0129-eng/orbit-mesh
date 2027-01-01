package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTraceReceipt(t *testing.T) {
	label := "ORBIT_TRACE=ORB-GIF mirasim ui-cli prompt --assistant design --session antigravity:11223344…"
	e := netEvent{At: 200, SessionKey: "codex:host", TurnID: "turn", What: label}
	result, _ := json.Marshal(M{"results": []M{{"nodeId": "mac", "code": 0, "status": "ok", "output": `{"sessionKey":"antigravity:remote","taskId":"task","settled":false}`}}})
	data, _ := json.Marshal(M{"taskId": "turn", "toolCalls": []M{{"name": "shell", "summary": "Run shell: " + label, "status": "done", "startedAt": 90, "endedAt": 215, "result": string(result)}}})
	list := indexReceipts(strings.NewReader(string(data)), e.TurnID)
	if len(indexReceipts(strings.NewReader(string(data)), "another")) != 0 {
		t.Fatal("unrelated receipt")
	}
	if targetFor(list, e, "mac", 100) != key("antigravity:remote") {
		t.Fatal("no confirmed remote session")
	}
	if declaredTarget(label) != "" || declaredTarget(strings.Replace(label, "…", " --agent xyz", 1)) != key("antigravity:11223344") {
		t.Fatal("truncated session accepted or complete ID missed")
	}
	if declaredTarget("mirasim ui-cli prompt --assistant design --text --session antigravity:11223344") != "" {
		t.Fatal("prompt injection")
	}
	if targetFor(list, e, "wrong", 100) != "" || targetFor(list, e, "mac", 60) != "" {
		t.Fatal("mismatched device/time")
	}
	other := list[0]
	other.target = key("antigravity:other")
	if targetFor(append(list, other), e, "mac", 100) != "" {
		t.Fatal("conflict")
	}
	e.TurnID = "unrelated"
	if targetFor(list, e, "mac", 100) != "" {
		t.Fatal("wrong turn")
	}
}
