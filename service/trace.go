package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// The host records one start and one result per outgoing operation. Join by
// operation, initiating session, turn, and peer. Do not pair by proximity.
type netEvent struct {
	At                                   int64
	SessionKey, TurnID, ID, Op, By, What string
	Spaces                               []struct {
		NodeID, Status, SessionKey string
		Running                    bool
	}
}

const routeAge = 24 * time.Hour

// Recognize a simple Mira assistant invocation only. "what" is a truncated
// host label, not a script to execute or a value to forward to the app.
var promptCall = regexp.MustCompile(`^(?:(?:ORBIT_TRACE=[A-Za-z0-9_-]+|\$orbitTrace='[A-Za-z0-9_-]+';)\s+)?(?:&\s+)?(?:"\$HOME/\.mirasim/bin/mirasim(?:\.exe)?"|mirasim(?:\.exe)?)\s+ui-cli\s+(?:--port\s+[0-9]+\s+)?prompt\s+--assistant\s+([a-zA-Z0-9_-]{1,100})\s`)

var jobStamp = regexp.MustCompile(`^(?:ORBIT_TRACE=|\$orbitTrace=')([A-Za-z0-9_-]{4,48})-([A-Za-z0-9]+)[' ]`)

func readDispatches(n Network, bots M) []M {
	home, err := os.UserHomeDir()
	if err != nil || n.Owner == "" || n.Here == "" {
		return nil
	}
	f, err := os.Open(filepath.Join(home, ".mirasim", "collab", "net-ops-sent.jsonl"))
	if err != nil {
		return nil
	}
	defer f.Close()
	const maxBytes = 4 << 20
	stat, err := f.Stat()
	if err != nil {
		return nil
	}
	if stat.Size() > maxBytes {
		if _, err = f.Seek(stat.Size()-maxBytes, io.SeekStart); err != nil {
			return nil
		}
	}
	sessions := map[string]bool{}
	list, _ := bots["sessions"].([]M)
	for _, s := range list {
		if str(s["bot"]) != "" {
			sessions[str(s["id"])] = s["state"] == "running"
		}
	}
	return dispatches(f, n, sessions, ms(), localReceipts(home))
}
func dispatches(src io.Reader, n Network, local map[string]bool, now int64, resolvers ...receiptResolver) []M {
	s := bufio.NewScanner(src)
	s.Buffer(make([]byte, 65536), 1<<20)
	type eventKey struct{ session, turn, op, peer string }
	pending := map[eventKey]M{}
	out := []M{}
	for s.Scan() {
		var e netEvent
		if json.Unmarshal(s.Bytes(), &e) != nil || e.By != n.Owner || e.At < now-routeAge.Milliseconds() || e.At > now+15000 || e.TurnID == "" || e.ID == "" {
			continue
		}
		if _, visible := local[key(e.SessionKey)]; !visible {
			continue
		}
		var bot string
		switch e.Op {
		case "run":
			match := promptCall.FindStringSubmatch(e.What)
			if len(match) != 2 {
				continue
			}
			bot = botID(match[1])
		case "task":
		default:
			continue
		}
		for _, peer := range e.Spaces {
			id := key(peer.NodeID)
			if id == "" || n.Targets[id] != peer.NodeID || peer.NodeID == n.Here {
				continue
			}
			k := eventKey{e.SessionKey, e.TurnID, e.ID, peer.NodeID}
			if peer.Running {
				if peer.Status != "ok" {
					continue
				}
				pending[k] = M{"op": key(e.ID), "turn": key(e.TurnID), "session": key(e.SessionKey), "peer": id, "bot": bot, "sent": e.At}
				if target := declaredTarget(e.What); bot != "" && target != "" {
					pending[k]["target"] = target
				}
				if stamp := jobStamp.FindStringSubmatch(e.What); len(stamp) == 3 {
					pending[k]["batch"] = key(stamp[1])
					switch stamp[2] {
					case "STICKER", "SLOGAN":
						pending[k]["activity"] = stamp[2]
					}
				}
				continue
			}
			edge := pending[k]
			delete(pending, k)
			if edge == nil || peer.Status != "ok" || edge["sent"].(int64) > e.At || edge["bot"] != bot {
				continue
			}
			edge["received"] = e.At
			target := key(peer.SessionKey)
			if target == "" && bot != "" && len(resolvers) > 0 {
				target = resolvers[0](e, peer.NodeID, edge["sent"].(int64))
			}
			if target != "" {
				if prev := str(edge["target"]); prev != "" && prev != target {
					continue
				}
				edge["target"] = target
			}
			if bot != "" || peer.SessionKey != "" {
				out = append(out, edge)
			}
		}
	}
	// Never turn an incomplete dispatch into a success. Only show a recent
	// unanswered request while its verified local origin is still active.
	for _, edge := range pending {
		if local[str(edge["session"])] && str(edge["bot"]) != "" && now-edge["sent"].(int64) < 120000 {
			edge["pending"] = true
			edge["observed"] = now
			out = append(out, edge)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i]["sent"].(int64) > out[j]["sent"].(int64) })
	return out[:min(len(out), 100)]
}
