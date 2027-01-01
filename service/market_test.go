package main

import (
	"path/filepath"
	"testing"
)

func TestInstalledStorageID(t *testing.T) {
	for _, c := range []struct{ market, name, want string }{
		{"mira", "yurigong0129-eng.orbit-mesh", "yurigong0129-eng.orbit-mesh@mira"},
		{"direct", "orbit-mesh", "orbit-mesh@direct"},
		{"mira", "other", ""},
	} {
		if got := installedID(filepath.Join("cache", c.market, c.name, "0.1.0", "pro.mira", "orbit")); got != c.want {
			t.Errorf("%s: %s", c.market, got)
		}
	}
}
func TestDeniedProbe(t *testing.T) {
	n := Network{Owner: "test", Here: "local", Targets: map[string]string{key("peer"): "peer"}}
	const now = int64(9000000)
	status := func(string) M { return M{"orbitStatus": "noConversation"} }
	for _, tc := range []struct {
		age  int64
		keep bool
	}{{30000, true}, {3599999, true}, {3600000, false}, {-30000, false}} {
		r := readOnDemand(n, "peer", Result{At: now - tc.age}, now, status, nil)
		if tc.keep != (r.Error == "" && r.At == now-tc.age && r.Note != "") || (!tc.keep && r.At != 0) {
			t.Errorf("age=%d got=%+v", tc.age, r)
		}
	}
}
