package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Only inspect the originating turn of a visible, owner-issued ORBIT_TRACE
// invocation. Neither command arguments nor user/assistant text enter the index.
type receipt struct {
	turn, summary, node, target string
	start, end                  int64
}
type receiptResolver func(netEvent, string, int64) string

var sessionRef = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}:[a-zA-Z0-9_-]{1,120}$")
var explicitSession = regexp.MustCompile("^--session ([a-zA-Z0-9_-]+:[a-zA-Z0-9_-]+)(?:[[:space:]]|$)")

// A complete --session argument is evidence even while the CLI is waiting.
// Never match a clipped UUID, shell expression or text after --text.
func declaredTarget(label string) string {
	prefix := promptCall.FindString(label)
	if prefix == "" {
		return ""
	}
	m := explicitSession.FindStringSubmatch(strings.TrimLeft(label[len(prefix):], " \t"))
	if len(m) != 2 || !sessionRef.MatchString(m[1]) {
		return ""
	}
	return key(m[1])
}
func localReceipts(home string) receiptResolver {
	cache := map[string][]receipt{}
	return func(e netEvent, node string, sent int64) string {
		if !sessionRef.MatchString(e.SessionKey) || !safeID.MatchString(e.TurnID) || !jobStamp.MatchString(e.What) || !promptCall.MatchString(e.What) {
			return ""
		}
		scope := e.SessionKey + ":" + e.TurnID
		if _, ok := cache[scope]; !ok {
			cache[scope] = nil
			agent, id, _ := strings.Cut(e.SessionKey, ":")
			file := filepath.Join(home, ".mirasim", "sessions", agent, id, "turns.jsonl")
			f, err := os.Open(file)
			if err != nil {
				return ""
			}
			defer f.Close()
			const limit = 16 << 20
			if stat, err := f.Stat(); err != nil {
				return ""
			} else if stat.Size() > limit {
				if _, err = f.Seek(-limit, io.SeekEnd); err != nil {
					return ""
				}
			}
			cache[scope] = indexReceipts(f, e.TurnID)
		}
		return targetFor(cache[scope], e, node, sent)
	}
}
func targetFor(list []receipt, e netEvent, node string, sent int64) string {
	target := ""
	for _, r := range list {
		if r.turn != e.TurnID || r.node != node || r.start > sent || r.end < e.At || !strings.Contains(r.summary, strings.TrimSuffix(e.What, "…")) {
			continue
		}
		if target != "" && target != r.target {
			return ""
		}
		target = r.target
	}
	return target
}
func indexReceipts(src io.Reader, turn string) []receipt {
	var out []receipt
	scan := bufio.NewScanner(src)
	scan.Buffer(make([]byte, 65536), 16<<20)
	for scan.Scan() {
		if !bytes.Contains(scan.Bytes(), []byte(turn)) {
			continue
		}
		if !bytes.Contains(scan.Bytes(), []byte("ORBIT_TRACE=")) && !bytes.Contains(scan.Bytes(), []byte("$orbitTrace=")) {
			continue
		}
		var t struct {
			TaskID    string
			ToolCalls []struct {
				Name, Status, Summary string
				StartedAt, EndedAt    int64
				Result                json.RawMessage
			}
		}
		if json.Unmarshal(scan.Bytes(), &t) != nil || t.TaskID != turn {
			continue
		}
		for _, call := range t.ToolCalls {
			if call.Name != "shell" || call.Status != "done" || call.StartedAt <= 0 || call.EndedAt < call.StartedAt || len(call.Result) > 256<<10 {
				continue
			}
			if !strings.Contains(call.Summary, "ORBIT_TRACE=") && !strings.Contains(call.Summary, "$orbitTrace=") {
				continue
			}
			var raw string
			var response struct {
				Results []struct {
					NodeID, Status, Output string
					Code                   *int
				}
			}
			if json.Unmarshal(call.Result, &raw) != nil || json.Unmarshal([]byte(raw), &response) != nil {
				continue
			}
			for _, res := range response.Results {
				if res.Status != "ok" || res.Code == nil || *res.Code != 0 || res.NodeID == "" {
					continue
				}
				var result struct{ SessionKey, TaskID string }
				if json.Unmarshal([]byte(res.Output), &result) != nil || !sessionRef.MatchString(result.SessionKey) || !safeID.MatchString(result.TaskID) {
					continue
				}
				out = append(out, receipt{t.TaskID, call.Summary, res.NodeID, key(result.SessionKey), call.StartedAt, call.EndedAt})
			}
		}
	}
	return out
}
