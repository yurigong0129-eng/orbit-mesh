package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestPairedDispatches(t *testing.T) {
	n := Network{Owner: "owner", Here: "home", Targets: map[string]string{key("peer"): "peer"}}
	session := map[string]bool{key("local"): false}
	cmd := `"$HOME/.mirasim/bin/mirasim" ui-cli --port 4970 prompt --assistant bot-42 --text PRIVATE`
	event := func(run bool, who, turn, peer, what, status string) string {
		b, _ := json.Marshal(M{"by": who, "op": "run", "sessionKey": "local", "turnId": turn, "id": "operation", "what": what, "at": int64(900), "spaces": []M{{"nodeId": peer, "status": status, "running": run}}})
		return string(b) + "\n"
	}
	start := event(true, "owner", "turn", "peer", cmd, "ok")
	finish := event(false, "owner", "turn", "peer", cmd, "ok")
	all := func(lines string) []M { return dispatches(strings.NewReader(lines), n, session, 1000) }
	rows := all(start + finish)
	if len(rows) != 1 || rows[0]["bot"] != key("bot-42") || rows[0]["peer"] != key("peer") || rows[0]["turn"] != key("turn") {
		t.Fatal("missing link")
	}
	raw, _ := json.Marshal(rows)
	for _, word := range []string{"PRIVATE", "ui-cli", "bot-42", "owner", "$HOME", "local"} {
		if strings.Contains(string(raw), word) {
			t.Fatal("raw data leaked")
		}
	}
	for _, bad := range []string{
		start, finish, finish + start,
		start + event(false, "member", "turn", "peer", cmd, "ok"),
		start + event(false, "owner", "other", "peer", cmd, "ok"),
		start + event(false, "owner", "turn", "other", cmd, "ok"),
		start + event(false, "owner", "turn", "peer", cmd, "failed"),
		strings.ReplaceAll(start+finish, "--assistant", "--text --assistant"),
		strings.ReplaceAll(start+finish, "peer", "offline"),
	} {
		if len(all(bad)) != 0 {
			t.Fatal("false edge")
		}
	}
	if len(dispatches(strings.NewReader(start+finish), n, session, routeAge.Milliseconds()+1001)) != 0 {
		t.Fatal("expired dispatch")
	}
	session[key("local")] = true
	live := all(start)
	if len(live) != 1 || live[0]["pending"] != true || live[0]["received"] != nil {
		t.Fatal("pending dispatch not visible")
	}
	if len(dispatches(strings.NewReader(start), n, session, 121000)) != 0 {
		t.Fatal("stale activity")
	}
	if live[0]["activity"] != nil {
		t.Fatal("invented activity")
	}
	mark := jobStamp.FindStringSubmatch("ORBIT_TRACE=OR-XYABC-STICKER cli")
	if len(mark) != 3 || mark[1] != "OR-XYABC" || mark[2] != "STICKER" {
		t.Fatal("trace metadata")
	}
}

func TestVisibleLocalTraces(t *testing.T) {
	if os.Getenv("ORBIT_TEST_LOCAL") != "yes" {
		t.Skip("local opt in only")
	}
	if !setup() {
		t.Fatal("host")
	}
	me := obj(bridge("me", M{}))
	if str(me["id"]) == "" {
		t.Fatal("owner unavailable")
	}
	n := readNetwork(str(me["id"]))
	if n.Error != "" {
		t.Fatal(n.Error)
	}
	data := localActivity(n)
	edges := readDispatches(n, data.Bots)
	t.Logf("outbound bot events %d", len(edges))
	for _, item := range edges {
		if item["session"] == "" || item["turn"] == "" || item["peer"] == "" {
			t.Fatal("unattributed dispatch")
		}
	}
}
