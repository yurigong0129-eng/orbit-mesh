package main

import "testing"

func TestPairRunFailure(t *testing.T) {
	const now = int64(9000000)
	peer := "peer"
	n := Network{Here: "here", Owner: "owner", Targets: map[string]string{key(peer): peer}}
	status := func(id string) M { return M{"results": []any{M{"nodeId": id, "status": "ok"}}} }
	for _, test := range []struct {
		name  string
		info  M
		want  string
		cache bool
		stop  bool
	}{
		{"caller", M{"orbitStatus": "caller"}, missingCaller, true, true},
		{"noSession", M{"orbitStatus": "noConversation"}, missingSession, true, true},
		{"deadline", M{"orbitStatus": "timeout"}, readTimeout, true, false},
		{"denied", M{"orbitStatus": "denied"}, readRefused, false, true},
		{"explicitWins", M{"orbitStatus": "caller", "results": []any{M{"nodeId": peer, "status": "refused"}}}, readRefused, false, true},
		{"skipped", M{"results": []any{M{"nodeId": peer, "status": "skipped"}}}, readRefused, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			reason := readFailure(test.info, peer)
			if reason != test.want || stopsWatch(reason) != test.stop {
				t.Fatal("wrong classification", reason)
			}
			fail := func(Network, string, M) Result { return Result{Error: reason} }
			for _, k := range []part{activity, history} {
				for _, age := range []int64{31000, 3599999, 3600000} {
					old := k.fields(Result{At: now - age, Bots: M{"read": true}, Quotas: M{"accounts": true}})
					r := readOnDemand(n, peer, old, now, status, fail)
					if test.cache && age < 3600000 {
						if r.At != old.At || r.Note != reason || !k.present(r) || r.Error != "" {
							t.Fatal("old sample changed", r)
						}
					} else if r.At != 0 || r.Bots != nil || r.Quotas != nil || r.Error == "" {
						t.Fatal("returned denied or expired data")
					}
				}
			}
		})
	}
}
func TestPairWorkspace(t *testing.T) {
	for _, tt := range []struct {
		paths []string
		want  string
	}{
		{[]string{"", "D:/studio"}, "windows"},
		{[]string{"unknown", "/Volumes/Audio"}, "darwin"},
		{[]string{"/Users/owner", "C:/dev"}, ""},
		{[]string{"", "unknown"}, ""},
	} {
		w := []M{}
		for _, p := range tt.paths {
			w = append(w, M{"path": p})
		}
		if peerPlatform(w) != tt.want {
			t.Fatalf("bad selection for %v", tt.paths)
		}
	}
}
