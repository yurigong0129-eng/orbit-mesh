package main

import "time"

type part string

const (
	activity      part = "activity"
	history       part = "usage"
	activityEvery      = 15 * time.Second
	historyEvery       = 5 * time.Minute
)

func (k part) slot(id string) string { return "mesh." + string(k) + "." + key(id) }
func (k part) fields(r Result) Result {
	if k == history {
		r.Bots = nil
	} else {
		r.Quotas = nil
	}
	return r
}
func (k part) present(r Result) bool {
	if k == history {
		return r.Quotas != nil && r.Quotas["accounts"] == true
	}
	return r.Bots != nil && r.Bots["read"] == true
}
func (k part) due(r Result, now int64) bool {
	if r.At <= 0 || r.At > now+15000 || r.Error != "" || !k.present(r) {
		return true
	}
	if k == history {
		return obj(r.Quotas["usage"]) == nil || now-r.At >= historyEvery.Milliseconds()
	}
	return now-r.At >= 12000
}

// Compare the two clocks separately. v0.1.0 foreground tools may still have
// written a newer combined sample. Never copy its time to a different field.
func chooseSample(k part, now int64, values ...any) Result {
	best := Result{Error: "等待本人同步组网摘要"}
	for _, v := range values {
		r := decodeRemote(v, now)
		if r.Error == expiredDetail && best.At == 0 {
			best = r
		}
		if r.Error == "" && k.present(r) && r.At > best.At {
			best = k.fields(r)
		}
	}
	return best
}
func remote(n Network, id string, k part) Result {
	if id == "" || id == n.Here || n.Owner == "" || n.Targets[key(id)] != id || !safeID.MatchString(id) {
		return Result{Error: "设备未授权"}
	}
	get := func(name string) M { return obj(bridge("storage.get", M{"key": name, "scope": "user"})) }
	current := get(k.slot(id))
	if current == nil {
		return Result{Error: "暂时未读到远端摘要"}
	}
	// Skip the legacy read while this stream is up to date.
	sample := chooseSample(k, ms(), current["value"])
	if !k.due(sample, ms()) {
		return sample
	}
	old := get("mesh." + key(id))
	return chooseSample(k, ms(), current["value"], old["value"])
}
func storeSample(n Network, id string, k part, r Result) bool {
	if id == "" || id == n.Here || n.Owner == "" || n.Targets[key(id)] != id || !safeID.MatchString(id) || !k.present(r) || r.Error != "" || r.At <= 0 {
		return false
	}
	p := packed(k.fields(r))
	return p != "" && obj(bridge("storage.set", M{"key": k.slot(id), "scope": "user", "value": p}))["ok"] == true
}

func mergeRefresh(k part, old, new Result, now int64) Result {
	if new.Error != "" || !k.present(new) {
		return new
	}
	if k == history && obj(new.Quotas["usage"]) == nil && obj(old.Quotas["usage"]) != nil && old.At > 0 && now-old.At < maxAge.Milliseconds() {
		old.Note = "本次未读到用量，保留上次采样"
		return old
	}
	if old.At > new.At && old.At <= now+15000 && k.present(old) {
		return old
	}
	return new
}
