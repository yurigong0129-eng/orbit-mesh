package main

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestUnknownDevice(t *testing.T) {
	n := network(M{"here": "a", "available": true, "members": []any{M{"nodeId": "a", "state": "ok", "kind": "attached"}, M{"nodeId": "b", "state": "offline", "kind": "attached"}, M{"nodeId": "c", "kind": "attached", "state": "ok"}, M{"nodeId": "a", "state": "ok"}}, "candidates": []any{M{"nodeId": "a", "role": "owner"}, M{"nodeId": "b", "role": "owner"}, M{"nodeId": "c", "role": "member"}}}, "self")
	if n.Error != "" || len(n.Nodes) != 3 || len(n.Targets) != 1 || n.Targets[key("a")] != "a" || n.Nodes[1]["state"] != "offline" {
		t.Fatal("membership not scoped")
	}
}
func TestDenied(t *testing.T) {
	for _, c := range []M{{}, {"proof": "bad"}, {"proof": strings.Repeat("f", 48), "cmd": "ignored"}} {
		if execTool("list_devices", c)["error"] == nil {
			t.Fatal("missing authorization")
		}
	}
	if execTool("run", nil)["error"] == nil {
		t.Fatal("unsupported tool")
	}
}
func TestNoContent(t *testing.T) {
	a := M{"assistants": []any{M{"uid": "ai-blue", "name": "B", "job": "SECRET", "workdir": "SECRET"}}}
	s := M{"sessions": []any{M{"sessionKey": "g:abc", "preview": "SECRET", "title": "SECRET", "workdir": "/SECRET/start", "task": M{"assistant": "ai-blue", "dispatcher": "ai-orange", "requester": "SECRET"}, "runState": "running"}}}
	traffic := M{"rows": []any{M{"agent": "g", "sessionId": "abc", "leg": "direct", "model": "actual", "accountKey": "SECRET"}, M{"agent": "g", "sessionId": "abc", "leg": "relay"}}}
	r := botView(a, s, traffic, nil, "self")
	b := r["bots"].([]M)[0]
	v := r["sessions"].([]M)[0]
	c := obj(v["calls"])
	if v["bot"] != b["id"] || v["dispatch"] != key("orange") || c["own"] != 1 || c["platform"] != 1 || c["model"] != "actual" {
		t.Fatal("relation mismatch")
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "SECRET") {
		t.Fatal("raw text")
	}
}
func TestLimit(t *testing.T) {
	if percent(M{}) != nil || percent(M{"remainingPercent": 0.0}) != 0.0 || percent(M{"usedPercent": 90.0}) != 10.0 || percent(M{"remainingPercent": -1.0}) != nil || percent(M{"used": 90.0, "budget": 100.0}) != 10.0 {
		t.Fatal("ratio error")
	}
	if timestamp("") != 0 || timestamp("2126-01-01T00:00:00Z") != 0 || timestamp("2027-01-01T00:00:00Z") != 1798761600000 {
		t.Fatal("time conversion")
	}
}
func TestBalance(t *testing.T) {
	rows := quotaView(nil, M{"balance": 0.0}, M{"balance": M{"remaining": 2.0, "lots": []any{M{"expiresAt": 1798761600000.0, "remaining": 2.0}}}}, nil, nil, Network{})["rows"].([]M)
	if len(rows) != 2 || rows[0]["reset"] != nil || rows[0]["expires"] == nil || rows[1]["value"] != 0.0 {
		t.Fatal("balance error")
	}
}
func TestCoalescing(t *testing.T) {
	var count atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v := cached("a", 500, func() Result { count.Add(1); time.Sleep(time.Millisecond * 10); return Result{OS: "windows"} })
			if v.OS != "windows" {
				t.Error("empty")
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal("duplicated")
	}
}
func TestNetworkRetry(t *testing.T) {
	for _, tc := range []struct {
		first M
		want  int
	}{{nil, 2}, {M{"available": false}, 1}} {
		calls := 0
		n := requestNetwork("owner", func() M {
			calls++
			return tc.first
		})
		if calls != tc.want || n.Error == "" || len(n.Targets) != 0 {
			t.Fatal("missing response must retry once and denial must remain final")
		}
	}
}

func TestLocalRead(t *testing.T) {
	if os.Getenv("ORBIT_TEST_LOCAL") != "yes" {
		t.Skip("requires owner host")
	}
	if !setup() {
		t.Fatal("host")
	}
	n := readNetwork("")
	if n.Error != "" {
		t.Fatal(n.Error)
	}
	v := localActivity(n)
	v.Quotas = localHistory(n).Quotas
	t.Log("nodes", len(n.Nodes), "bots", len(v.Bots["bots"].([]M)), "sessions", len(v.Bots["sessions"].([]M)), "limits", len(v.Quotas["rows"].([]M)))
	if v.Bots["read"] != true || v.Quotas["accounts"] != true || len(v.Bots["sessions"].([]M)) == 0 {
		t.Fatal("unavailable")
	}
}
