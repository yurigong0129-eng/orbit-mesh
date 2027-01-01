package main

import (
	"regexp"
	"strings"
)

var planText = regexp.MustCompile(`^[A-Za-z0-9 _+./$()-]{1,56}$`)

// Only aggregate counters for the owner's own route. Never pass traffic
// records, account identifiers, sessions, folders or usage reports to the UI.
func usageView(r M, accounts []M) M {
	t := obj(r["totals"])
	if _, ok := t["costUsd"].(float64); !ok || num(t["costUsd"]) < 0 || num(r["fromMs"]) <= 0 || num(r["toMs"]) <= num(r["fromMs"]) {
		return nil
	}
	out := M{"fromMs": r["fromMs"], "toMs": r["toMs"]}
	for _, k := range strings.Fields("calls unpricedCalls unmeteredCalls input output cacheRead cacheWrite costUsd") {
		out[k] = num(t[k])
	}
	daily := []M{}
	for _, day := range arr(r["series"]) {
		cost := num(day["costUsd"])
		for _, v := range arr(day["groups"]) {
			cost += num(v["costUsd"])
		}
		daily = append(daily, M{"ts": num(day["ts"]), "costUsd": cost})
	}
	out["daily"] = daily
	for _, name := range []string{"models", "agents"} {
		list := []M{}
		for _, v := range arr(obj(r["breakdowns"])[name]) {
			if len(list) >= 100 {
				break
			}
			list = append(list, M{"key": short(str(v["key"]), 64), "calls": num(v["calls"]), "costUsd": num(v["costUsd"])})
		}
		out[name] = list
	}
	plans := []M{}
	for _, a := range accounts {
		agent := str(a["agent"])
		if agent != "codex" && agent != "antigravity" && agent != "grok" {
			continue
		}
		add := func(u M) {
			plan := strings.TrimSpace(str(u["planType"]))
			if !planText.MatchString(plan) {
				plan = ""
			}
			if plan != "" || len(arr(u["windows"])) > 0 {
				plans = append(plans, M{"agent": agent, "plan": plan})
			}
		}
		add(obj(a["defaultUsage"]))
		for _, acc := range arr(a["accounts"]) {
			add(obj(acc["usage"]))
		}
	}
	out["plans"] = plans
	return out
}
