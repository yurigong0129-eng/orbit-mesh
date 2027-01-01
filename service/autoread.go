package main

import "sync"

// A native service can't acquire a conversation midway through its lifetime.
// Don't repeat rejected probes on every tile and every refresh.
type probeJob struct {
	done chan struct{}
	info M
}

var probe struct {
	pending map[string]*probeJob
	sync.Mutex
	blocked string
}

func networkStatus(target string) M {
	probe.Lock()
	if probe.blocked != "" {
		defer probe.Unlock()
		return M{"orbitStatus": probe.blocked}
	}
	if j := probe.pending[target]; j != nil {
		probe.Unlock()
		<-j.done
		return j.info
	}
	if probe.pending == nil {
		probe.pending = make(map[string]*probeJob)
	}
	j := &probeJob{done: make(chan struct{})}
	probe.pending[target] = j
	probe.Unlock()
	info := cli("spaces", "status", "--on", target)
	probe.Lock()
	defer probe.Unlock()
	j.info = info
	delete(probe.pending, target)
	close(j.done)
	if s := str(info["orbitStatus"]); s == "noConversation" || s == "caller" {
		probe.blocked = s
	}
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
	if last.At > 0 && now-last.At < 12000 && last.Error == "" {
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
	case "caller":
		return fallback("设备在线，Mira 未识别后台程序。请由本人在已授权会话中同步")
	case "noConversation":
		if last.Error == expiredDetail {
			return Result{Error: expiredDetail + "。请从本人终端或已授权会话启动"}
		}
		if last.At == 0 {
			return Result{Error: "设备在线，等待本人终端或已授权会话首次同步"}
		}
		return fallback("正在显示最近的同步结果。请在本人终端或已授权会话中继续同步")
	case "timeout":
		return fallback("同步超时")
	}
	return fallback("尚未收到组网同步结果")
}
func onDemand(n Network, id string, k part) Result {
	old := remote(n, id, k)
	if !k.due(old, ms()) {
		return old
	}
	r := readOnDemand(n, id, old, ms(), networkStatus, func(n Network, id string, facts M) Result { return project(n, id, facts, k) })
	r = mergeRefresh(k, old, r, ms())
	if r.Error == "" && r.At > old.At {
		if !storeSample(n, id, k, r) {
			r.Note = "本次读取成功，未能写入本机缓存"
		}
	}
	return r
}
