package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestWatchDoesNotWaitForUsage(t *testing.T) {
	a := time.NewTicker(3 * time.Millisecond)
	defer a.Stop()
	q := time.NewTicker(time.Millisecond)
	defer q.Stop()
	started := make(chan struct{})
	unblock := make(chan struct{})
	end := make(chan struct{})
	calls := make(chan part, 100)
	go func() {
		watchStreams(a.C, q.C, func(k part) watchResult {
			if k == activity {
				<-started
			}
			calls <- k
			if k == history {
				close(started)
				<-unblock
				return watchResult{}
			}
			return watchResult{keep: true}
		})
		close(end)
	}()
	deadline := time.After(2 * time.Second)
	select {
	case <-started:
	case <-deadline:
		t.Fatal("usage never started")
	}
	count := 0
	usages := 0
	for count < 3 {
		select {
		case k := <-calls:
			if k == activity {
				count++
			} else {
				usages++
			}
		case <-deadline:
			close(unblock)
			t.Fatal("activity stalled behind usage")
		}
	}
	a.Stop()
	q.Stop()
	close(unblock)
	select {
	case <-end:
	case <-deadline:
		t.Fatal("expected authorization failure to stop the watch")
	}
	if usages != 1 {
		t.Fatal("concurrent usage read")
	}
}

func TestIndependentClocks(t *testing.T) {
	const now = int64(9000000)
	r := Result{At: now - 16000, Bots: M{"read": true}, Quotas: M{"accounts": true, "usage": M{"calls": 1}}}
	legacy := packed(r)
	if !activity.due(r, now) || history.due(r, now) || !history.due(r, r.At+300000) {
		t.Fatal("sampling intervals")
	}
	if activity.slot("peer") == history.slot("peer") {
		t.Fatal("storage collision")
	}
	fresh := packed(Result{At: now, Bots: r.Bots})
	a := chooseSample(activity, now, fresh, legacy)
	q := chooseSample(history, now, fresh, legacy)
	if a.At != now || a.Quotas != nil || q.At != r.At || q.Bots != nil {
		t.Fatal("legacy clock mismatch")
	}
	if history.present(a) || activity.present(q) {
		t.Fatal("mixed payloads")
	}
	if v := mergeRefresh(history, q, Result{At: now, Quotas: M{"accounts": true}}, now); v.At != q.At || v.Note == "" {
		t.Fatal("partial usage refreshed old data")
	}
	if chooseSample(activity, now+maxAge.Milliseconds(), fresh, legacy).Bots != nil {
		t.Fatal("expired")
	}
	if r := mergeRefresh(activity, a, Result{Error: "未取得授权摘要 · refused"}, now); r.Bots != nil {
		t.Fatal("denied")
	}
	if strings.Contains(winRead, "traffic stats") || strings.Contains(macRead, "traffic stats") || strings.Contains(macHistory, "listSessions") || strings.Contains(winHistory, "listSessions") {
		t.Fatal("coupled remote calls")
	}
	if len(winCommand(winHistory)) > 8191 {
		t.Fatal("usage command length")
	}
}

// Opt-in only. Compares the two read paths on explicitly selected, attached
// owner devices without using plugin storage or printing personal details.
func TestOwnerReadOnly(t *testing.T) {
	peers := strings.Fields(os.Getenv("ORBIT_TEST_PEERS"))
	if len(peers) == 0 {
		t.Skip("requires selected owner devices")
	}
	if !setup() {
		t.Fatal("no active Mira host")
	}
	who := obj(frame("chatOpen", "chatOpened", M{})["me"])
	if who["role"] != "owner" || str(who["uid"]) == "" {
		t.Fatal("owner required")
	}
	n := readNetwork(str(who["uid"]))
	if n.Error != "" {
		t.Fatal(n.Error)
	}
	check := func(id string) {
		var facts M
		start := time.Now()
		if id != n.Here {
			if n.Targets[key(id)] != id {
				t.Error("device not available")
				return
			}
			status := networkStatus(id)
			for _, x := range arr(status["results"]) {
				if x["nodeId"] == id && x["status"] == "ok" {
					facts = obj(x["facts"])
				}
			}
			if facts == nil {
				t.Errorf("status unavailable %s", str(status["orbitStatus"]))
				return
			}
		}
		for _, k := range []part{activity, history} {
			begin := time.Now()
			var r Result
			if id != n.Here {
				r = project(n, id, facts, k)
			} else if k == activity {
				r = localActivity(n)
			} else {
				r = localHistory(n)
			}
			if !k.present(r) || r.Error != "" {
				t.Errorf("incomplete %s %s", k, r.Error)
				continue
			}
			if k == activity {
				t.Logf("local=%v %s assistants=%d sessions=%d read=%.2fs elapsed=%.2fs", id == n.Here, r.OS, len(r.Bots["bots"].([]M)), len(r.Bots["sessions"].([]M)), time.Since(begin).Seconds(), time.Since(start).Seconds())
			} else {
				d, _ := obj(r.Quotas["usage"])["daily"].([]M)
				t.Logf("local=%v %s days=%d read=%.2fs", id == n.Here, r.OS, len(d), time.Since(begin).Seconds())
				if len(d) != 30 {
					t.Error("expected 30 daily buckets")
				}
			}
		}
	}
	var fns []func()
	for _, id := range append(peers, n.Here) {
		fns = append(fns, func() { check(id) })
	}
	parallel(fns...)
}

// Run only activity ticks until the check is complete. No second
// five-minute tick can accidentally satisfy an early retry expectation.
func TestWatchUsageRecovery(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first watchResult
		want  int
	}{
		{"missing", watchResult{keep: true, missingFrame: true}, 2},
		{"denied", watchResult{}, 1},
		{"other", watchResult{keep: true}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tick := time.NewTicker(2 * time.Millisecond)
			defer tick.Stop()
			var attempts int
			var ticks int
			done := make(chan struct{})
			started := make(chan struct{})
			go func() {
				defer close(done)
				watchStreams(tick.C, nil, func(k part) watchResult {
					if k == history {
						attempts++
						if attempts == 1 {
							close(started)
						}
						return tc.first
					}
					<-started
					ticks++
					return watchResult{keep: ticks < 12}
				})
			}()
			select {
			case <-done:
				if attempts != tc.want {
					t.Fatalf("usage attempts=%d want=%d", attempts, tc.want)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("watch did not stop")
			}
		})
	}
}
