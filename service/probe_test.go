package main

import (
	"testing"
	"time"
)

func TestProbeExpiresIndependently(t *testing.T) {
	for _, reason := range []string{"noConversation", "caller"} {
		var p statusProbe
		now := time.Unix(0, 0)
		clock := func() time.Time { return now }
		calls := 0
		run := func() M {
			calls++
			if calls == 1 {
				return M{"orbitStatus": reason}
			}
			return M{"ok": true}
		}
		check := func(id string) M { return p.check(id, clock, run) }
		if check("mac")["orbitStatus"] != reason || check("desktop")["ok"] != true {
			t.Fatal("blocked another device")
		}
		now = now.Add(time.Minute - time.Millisecond)
		if check("mac")["orbitStatus"] != reason || calls != 2 {
			t.Fatal("cooldown lost")
		}
		now = now.Add(time.Millisecond)
		if check("mac")["ok"] != true || calls != 3 {
			t.Fatal("caller context never rechecked")
		}
		if check("mac")["ok"] != true || calls != 4 {
			t.Fatal("must not reuse an access decision")
		}
	}
}
func TestProbeDenialNotReplacedByCooldown(t *testing.T) {
	var p statusProbe
	for i := 0; i < 2; i++ {
		r := p.check("mac", time.Now, func() M { return M{"orbitStatus": "caller", "results": []any{M{"nodeId": "mac", "status": "refused"}}} })
		if readFailure(r, "mac") != readRefused {
			t.Fatal("denial lost")
		}
	}
}
