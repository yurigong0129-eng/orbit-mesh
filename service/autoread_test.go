package main

import "testing"

func TestAutoRead(t *testing.T) {
	n := Network{Here: "self", Owner: "me", Targets: map[string]string{key("self"): "self", key("peer"): "peer"}}
	const ts = int64(9000000)
	for _, c := range []struct {
		label, id      string
		last           int64
		status, reason string
		wantCalls      int
		wantAt         int64
		wantError      bool
	}{
		{"offline", "unknown", 0, "ok", "", 0, 0, true},
		{"self", "self", 0, "ok", "", 0, 0, true},
		{"fresh", "peer", ts - 4000, "ok", "", 0, ts - 4000, false},
		{"cold", "peer", 0, "ok", "", 1, ts, false},
		{"refresh", "peer", ts - 31000, "ok", "", 1, ts, false},
		{"denied", "peer", ts - 31000, "refused", "not_allowed", 0, 0, true},
		{"temporary", "peer", ts - 31000, "failed", "", 0, ts - 31000, false},
		{"detached", "peer", 0, "", "", 0, 0, true},
	} {
		t.Run(c.label, func(t *testing.T) {
			count := 0
			read := func(id string) M {
				if id != "peer" {
					t.Fatal("wrong target")
				}
				if c.status == "" {
					return M{"ok": false, "error": "no caller"}
				}
				return M{"results": []any{M{"nodeId": id, "status": c.status, "reason": c.reason, "facts": M{"ok": true}}}}
			}
			project := func(_ Network, id string, _ M) Result { count++; return Result{At: ts} }
			got := readOnDemand(n, c.id, Result{At: c.last}, ts, read, project)
			if count != c.wantCalls || got.At != c.wantAt || (got.Error != "") != c.wantError {
				t.Fatalf("calls=%d value=%+v", count, got)
			}
		})
	}
}
