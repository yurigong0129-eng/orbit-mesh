package main

import (
	"sync"
	"time"
)

// Share in-flight checks. Cache only missing caller context, by target,
// for a bounded time. Never cache authorization or invent an identity.
type probeJob struct {
	done chan struct{}
	info M
}
type probeWait struct {
	reason string
	until  time.Time
}
type statusProbe struct {
	sync.Mutex
	pending map[string]*probeJob
	wait    map[string]probeWait
}

var probe statusProbe

func networkStatus(target string) M {
	return probe.check(target, time.Now, func() M { return cli("spaces", "status", "--on", target) })
}
func (p *statusProbe) check(target string, clock func() time.Time, run func() M) M {
	p.Lock()
	now := clock()
	for id, w := range p.wait {
		if !now.Before(w.until) {
			delete(p.wait, id)
		}
	}
	if w, ok := p.wait[target]; ok {
		p.Unlock()
		return M{"orbitStatus": w.reason}
	}
	if j := p.pending[target]; j != nil {
		p.Unlock()
		<-j.done
		return j.info
	}
	if p.pending == nil {
		p.pending = make(map[string]*probeJob)
		p.wait = make(map[string]probeWait)
	}
	j := &probeJob{done: make(chan struct{})}
	p.pending[target] = j
	p.Unlock()
	info := run()
	p.Lock()
	defer p.Unlock()
	j.info = info
	delete(p.pending, target)
	close(j.done)
	if s := str(info["orbitStatus"]); (s == "noConversation" || s == "caller") && readFailure(info, target) != readRefused {
		p.wait[target] = probeWait{s, clock().Add(time.Minute)}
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
	if readFailure(info, id) == readRefused {
		return denied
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
			switch fresh.Error {
			case readRefused:
				return denied
			case instanceError, missingCaller, missingSession, readTimeout, "无法确定系统类型":
				return fallback(fresh.Error)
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
		// The page's missing session does not tell us whether a separate
		// foreground watch is running. Keep the original sample clock.
		if last.Bots != nil && last.Quotas == nil {
			if now-last.At < 90000 {
				return fallback("已读取最近的助手摘要。页面无组网会话，以采样时间为准")
			}
			return fallback("助手摘要已满 90 秒，活动高亮已失效。请检查前台同步")
		}
		if last.Quotas != nil && last.Bots == nil {
			return fallback("已保留上次用量摘要。页面无组网会话，请核对用量采样时间")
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
	if r.At > 0 && ms()-r.At >= maxAge.Milliseconds() {
		return Result{Error: expiredDetail}
	}
	r = mergeRefresh(k, old, r, ms())
	if r.Error == "" && r.At > old.At {
		if !storeSample(n, id, k, r) {
			r.Note = "本次读取成功，未能写入本机缓存"
		}
	}
	return r
}
