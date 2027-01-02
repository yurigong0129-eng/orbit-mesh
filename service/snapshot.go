package main

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func localActivity(n Network) Result {
	var a, s, traffic, rules M
	parallel(func() { a = frame("chatAssistants", "chatAssistantList", M{}) },
		func() {
			s = frame("listSessions", "sessions", M{"scope": "global", "limit": 2000, "archived": "exclude"})
		},
		func() { traffic = cli("traffic", "calls", "--hours", "24", "--limit", "500") },
		func() { rules = cli("chat", "routing", "show") })
	if a == nil || s == nil {
		return Result{Error: "暂时未读到助手或会话状态"}
	}
	at := ms()
	assistant := arr(a["assistants"])
	for _, b := range assistant {
		if b["id"] == "matrix" && b["uses"] == nil {
			b["uses"] = cli("chat", "assistants", "uses", "ai-matrix")["uses"]
		}
	}
	bots := botView(a, s, traffic, rules, n.Owner)
	return Result{Bots: bots, OS: runtime.GOOS, At: at}
}

func localHistory(n Network) Result {
	var stats, space, credit, relay, models M
	var accounts, usage []M
	parallel(func() { stats = cli("traffic", "stats", "--route", "own", "--days", "30", "--group-by", "model") },
		func() { accounts = call("listAccounts", M{"away": true, "fresh": false}) },
		func() { usage = arr(frame("getUsage", "usage", M{"away": true, "fresh": false})["usage"]) },
		func() { space = obj(frame("getSpaceCredit", "spaceCredit", M{"nodeId": n.Here})["view"]) },
		func() { credit = obj(frame("getCreditActivity", "creditActivity", M{})["activity"]) },
		func() { relay = obj(frame("getRelay", "relay", M{})["relay"]) },
		func() { models = frame("getModelLayer", "modelLayer", M{"balances": false}) })
	accounts = withGrokUsage(accounts, usage)
	q := quotaView(accounts, space, credit, relay, models, n)
	q["usage"] = usageView(stats, accounts)
	r := Result{Quotas: q, OS: runtime.GOOS, At: ms()}
	if q["accounts"] != true && obj(q["usage"]) == nil && q["personal"] != true && q["space"] != true && q["platform"] != true {
		return Result{Error: "暂时未读到本机额度和用量"}
	}
	if q["accounts"] != true || obj(q["usage"]) == nil {
		r.Note = "本机额度或用量不完整"
	}
	return r
}

// Grok's subscription is reported by the usage panel even when there is no
// entry in the account manager. Use that provider's quota windows only.
func withGrokUsage(accounts, usage []M) []M {
	var selected M
	for _, u := range usage {
		if u["agent"] != "grok" || u["ok"] == false || len(arr(u["windows"])) == 0 {
			continue
		}
		if selected == nil || timestamp(u["capturedAt"]) > timestamp(selected["capturedAt"]) {
			selected = u
		}
	}
	if selected == nil {
		return accounts
	}
	for _, a := range accounts {
		if a["type"] != "accounts" || a["agent"] != "grok" {
			continue
		}
		existing := obj(a["defaultUsage"])
		if len(arr(existing["windows"])) == 0 || timestamp(selected["capturedAt"]) > timestamp(existing["capturedAt"]) {
			a["defaultUsage"] = selected
		}
		return accounts
	}
	return append(accounts, M{"type": "accounts", "agent": "grok", "defaultUsage": selected})
}
func botID(v any) string {
	if str(v) == "" {
		return ""
	}
	return key(strings.TrimPrefix(str(v), "ai-"))
}
func botView(a, s, t, r M, owner string) M {
	bots := []M{}
	sessions := []M{}
	rules := []M{}
	for _, b := range arr(a["assistants"]) {
		uses := []string{}
		lst, _ := b["uses"].([]any)
		for _, v := range lst {
			if str(v) != "" {
				uses = append(uses, botID(v))
			}
		}
		bots = append(bots, M{"id": botID(first(b["uid"], b["id"])), "name": short(str(b["name"]), 48), "agent": str(b["agent"]), "model": short(str(b["model"]), 64), "credit": str(b["credit"]), "disabled": b["disabled"] == true || b["enabled"] == false, "runnable": b["runnable"], "uses": uses})
	}
	for _, x := range arr(r["rules"]) {
		if dst := first(x["assistant"], x["to"]); dst != "" {
			rules = append(rules, M{"name": short(first(x["area"], x["name"], "分配规则"), 40), "to": botID(dst)})
		}
	}
	calls := map[string]M{}
	for _, x := range arr(t["rows"]) {
		id := str(x["agent"]) + ":" + str(x["sessionId"])
		if str(x["sessionId"]) == "" {
			continue
		}
		if calls[id] == nil {
			calls[id] = M{"own": 0, "platform": 0, "other": 0, "ts": x["ts"], "model": short(str(x["model"]), 70), "leg": str(x["leg"])}
		}
		c := calls[id]
		kind := "other"
		switch x["leg"] {
		case "relay":
			kind = "platform"
		case "direct", "local":
			kind = "own"
		}
		c[kind] = c[kind].(int) + 1
	}
	for _, x := range arr(s["sessions"]) {
		sk := str(x["sessionKey"])
		if sk == "" {
			continue
		}
		task := obj(x["task"])
		chat := obj(x["chat"])
		creator := obj(obj(x["people"])["creator"])
		aid := first(task["assistant"], chat["assistant"])
		disp := str(task["dispatcher"])
		dispatcher := ""
		if strings.HasPrefix(disp, "ai-") {
			dispatcher = botID(disp)
		}
		state := str(x["runState"])
		if x["failed"] == true || state == "failed" {
			state = "failed"
		} else if slices.Contains([]string{"waiting", "needs_input", "asking", "approval", "needs-reply", "needs_approval"}, first(x["phase"], state)) {
			state = "waiting"
		}
		from := ""
		if str(creator["userId"]) == owner || task["requester"] == owner {
			from = "我"
		} else if creator["userId"] != nil {
			from = "其他成员"
		}
		folder := ""
		if path := str(x["workdir"]); path != "" {
			folder = short(filepath.Base(path), 36)
		}
		// A chat session can have a private conversation excerpt in its title.
		// Show stable aliases and only the approved session metadata.
		sessions = append(sessions, M{"id": key(sk), "bot": botID(aid), "agent": str(x["agent"]), "model": short(str(x["model"]), 64), "state": state, "from": from, "dispatch": dispatcher, "updated": x["updatedAt"], "turns": x["numTurns"], "folder": folder, "route": str(x["route"]), "calls": calls[sk], "parent": key(first(x["parentSessionKey"], x["parentSession"]))})
	}
	return M{"bots": bots, "sessions": sessions, "rules": rules, "fallback": botID(r["fallback"]), "complete": s != nil && s["hasMore"] != true, "read": a["ok"] == true || a["assistants"] != nil, "traffic": t != nil, "moreCalls": t["nextCursor"] != nil}
}
func timestamp(v any) int64 {
	n := int64(num(v))
	if str(v) != "" {
		t, err := time.Parse(time.RFC3339, str(v))
		if err != nil {
			return 0
		}
		n = t.UnixMilli()
	}
	if n > 0 && n < 1e11 {
		n *= 1000
	}
	if n < 1e12 || n > time.Now().AddDate(10, 0, 0).UnixMilli() {
		return 0
	}
	return n
}
func percent(w M) any {
	if f, ok := w["remainingPercent"].(float64); ok && f >= 0 && f <= 100 {
		return f
	}
	if f, ok := w["usedPercent"].(float64); ok && f >= 0 && f <= 100 {
		return 100 - f
	}
	if f, ok := w["used"].(float64); ok && num(w["budget"]) > 0 && f >= 0 {
		return math.Max(0, 100-100*f/num(w["budget"]))
	}
	return nil
}
func quotaView(accounts []M, space, credit, relay, models M, n Network) M {
	rows := []M{}
	reported := false
	windows := func(agent, source, account, group string, u M) {
		ww := arr(u["windows"])
		if len(ww) == 0 {
			rows = append(rows, M{"agent": agent, "source": source, "account": account, "pool": group, "missing": true})
			return
		}
		for _, w := range ww {
			label := first(w["label"], "周期")
			pool := first(w["pool"], group)
			merge := ""
			if account != "" {
				merge = key(agent + "|" + account + "|" + pool + "|" + label)
			}
			rows = append(rows, M{"agent": agent, "source": source, "pool": short(pool, 48), "label": short(label, 24), "merge": merge, "value": percent(w), "unit": "%", "reset": timestamp(w["resetAt"]), "captured": timestamp(u["capturedAt"]), "limited": w["status"] == "limit_reached"})
		}
	}
	for _, a := range accounts {
		if a["type"] != "accounts" {
			continue
		}
		reported = true
		agent := str(a["agent"])
		if agent == "claude" || agent == "claude-code" {
			continue
		}
		u := obj(a["defaultUsage"])
		if a["defaultSignedIn"] == true || len(arr(u["windows"])) > 0 {
			windows(agent, "会员", key(strings.ToLower(first(a["defaultEmail"], u["email"]))), "默认账号", u)
		}
		for i, x := range arr(a["accounts"]) {
			u := obj(x["usage"])
			windows(agent, "会员", key(strings.ToLower(first(x["email"], u["email"]))), fmt.Sprintf("账号 %d", i+1), u)
		}
	}
	if u := obj(relay["usage"]); len(arr(u["windows"])) > 0 {
		windows("Mira", "平台周期", key(n.Owner), "平台额度", u)
	}
	balance := obj(credit["balance"])
	if balance["remaining"] != nil {
		var expiry int64
		var part any
		for _, lot := range arr(balance["lots"]) {
			v := timestamp(lot["expiresAt"])
			if num(lot["remaining"]) > 0 && v > 0 && (expiry == 0 || v < expiry) {
				expiry = v
				part = lot["remaining"]
			}
		}
		rows = append(rows, M{"agent": "Mira", "source": "个人点数", "pool": "可用余额", "value": balance["remaining"], "unit": "点", "expires": expiry, "part": part, "merge": key("personal/" + n.Owner)})
	}
	if space["balance"] != nil {
		rows = append(rows, M{"agent": "Mira", "source": "空间额度", "pool": "可用余额", "value": space["balance"], "unit": "点"})
	}
	if me := obj(space["me"]); me["remaining"] != nil {
		rows = append(rows, M{"agent": "Mira", "source": "空间额度", "pool": "本人可用", "value": me["remaining"], "unit": "点"})
	}
	for i, p := range arr(models["providers"]) {
		b := obj(p["balance"])
		if _, ok := b["remaining"].(float64); ok {
			rows = append(rows, M{"agent": "API", "source": "模型账户", "pool": fmt.Sprintf("账号 %d", i+1), "value": b["remaining"], "unit": short(str(b["unit"]), 8), "reset": timestamp(b["resetAt"])})
		}
	}
	return M{"rows": rows, "accounts": reported, "personal": balance["remaining"] != nil, "space": space["balance"] != nil, "platform": relay != nil}
}
