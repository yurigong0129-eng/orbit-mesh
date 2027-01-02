package main

import (
	"strings"
	"testing"
)

func TestActivityFallbackNote(t *testing.T) {
	const now = int64(9000000)
	n := Network{Here: "local", Owner: "owner", Targets: map[string]string{key("peer"): "peer"}}
	noSession := func(string) M { return M{"orbitStatus": "noConversation"} }
	for _, age := range []int64{11999, 12000, 15000, 31000, 89999, 90000, 3599999, 3600000} {
		old := Result{At: now - age, Bots: M{"read": true}}
		got := readOnDemand(n, "peer", old, now, noSession, nil)
		if age >= 3600000 {
			if got.At != 0 || got.Bots != nil || got.Error == "" {
				t.Fatalf("expired activity exposed: %+v", got)
			}
			continue
		}
		if got.At != old.At || got.Bots == nil || got.Error != "" {
			t.Fatalf("sample modified: %+v", got)
		}
		if age < 12000 && got.Note != "" {
			t.Fatal("fresh record should not be probed")
		}
		if age >= 12000 && age < 90000 && (!strings.Contains(got.Note, "助手摘要") || strings.Contains(got.Note, "继续同步")) {
			t.Errorf("age %d: %s", age, got.Note)
		}
		if age >= 90000 && !strings.Contains(got.Note, "90 秒") {
			t.Errorf("age %d: %s", age, got.Note)
		}
	}
	old := Result{At: now - 300000, Quotas: M{"accounts": true}}
	got := readOnDemand(n, "peer", old, now, noSession, nil)
	if !strings.Contains(got.Note, "用量") || strings.Contains(got.Note, "90 秒") || got.At != old.At {
		t.Errorf("usage needs an independent note: %+v", got)
	}
	denied := func(string) M { return M{"results": []any{M{"nodeId": "peer", "status": "refused"}}} }
	r := readOnDemand(n, "peer", Result{At: now - 15000, Bots: M{"read": true}}, now, denied, nil)
	if r.At != 0 || r.Bots != nil || r.Error == "" {
		t.Fatalf("denied data exposed: %+v", r)
	}
}
