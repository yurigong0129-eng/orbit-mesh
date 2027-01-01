package main

import "sync"

// A native service can't acquire a conversation midway through its lifetime.
// Don't repeat rejected probes on every tile and every refresh.
var probe struct {
	sync.Mutex
	noIdentity bool
}

func networkStatus(target string) M {
	probe.Lock()
	defer probe.Unlock()
	if probe.noIdentity {
		return M{"orbitStatus": "noConversation"}
	}
	info := cli("spaces", "status", "--on", target)
	probe.noIdentity = info["orbitStatus"] == "noConversation"
	return info
}

// An open page can request a refresh. Network identity is resolved by Mira,
// independently of the short-lived proof used for the local service.
func readOnDemand(n Network, id string, last Result, now int64, status func(string) M, read func(Network, string, M) Result) Result {
	if id == "" || id == n.Here || !safeID.MatchString(id) || n.Owner == "" || n.Targets[key(id)] != id {
		return Result{Error: "设备未授权"}
	}
	if last.At > now+15000 {
		last = Result{}
	}
	if last.At > 0 && now-last.At < 23500 && last.Error == "" {
		return last
	}
	info := status(id)
	denied := Result{Error: "Mira 尚未授权这次组网读取"}
	fallback := func(reason string) Result {
		if last.At > 0 && last.Error == "" && now-last.At < maxAge.Milliseconds() {
			last.Note = reason
			return last
		}
		return Result{Error: reason}
	}
	for _, x := range arr(info["results"]) {
		if x["nodeId"] != id {
			continue
		}
		switch x["status"] {
		case "ok":
			fresh := read(n, id, obj(x["facts"]))
			if fresh.Error == "" && fresh.At > 0 {
				return fresh
			}
			if fresh.Error == "未取得授权摘要 · refused" {
				return denied
			}
			return fallback("本次未取得组网摘要")
		case "refused", "skipped":
			return denied
		default:
			return fallback("自动同步暂时未连上此设备")
		}
	}
	switch info["orbitStatus"] {
	case "noConversation":
		return fallback("Mira 要求由已授权会话发起同步")
	case "timeout":
		return fallback("同步超时")
	}
	return fallback("尚未收到组网同步结果")
}
func onDemand(n Network, id string) Result {
	old := remote(n, id)
	r := readOnDemand(n, id, old, ms(), networkStatus, project)
	if r.Error == "" && r.At > old.At {
		if p := packed(r); p != "" {
			bridge("storage.set", M{"key": "mesh." + key(id), "value": p, "scope": "user"})
		}
	}
	return r
}
