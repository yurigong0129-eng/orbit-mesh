package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// Fixed queries, filtered at source and gated by Mira's caller checks.
// Neither paths nor commands are supplied by the UI.
const winRead = `$m="$HOME/.mirasim/bin/mirasim.exe"
$ErrorActionPreference="Stop"
$PSNativeCommandArgumentPassing="Legacy"
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$aa=(& $m ui-cli --port 4970 chat assistants list | ConvertFrom-Json).assistants | Select-Object uid,id,name,agent,model,credit,disabled,runnable,uses
$ss=(& $m ui-cli --port 4970 sessions --limit 500 --full | ConvertFrom-Json) | Where-Object {!$_.archived} | Select-Object sessionKey,agent,model,numTurns,runState,updatedAt,failed,phase,route,parentSessionKey,@{n='task';e={@{assistant=$_.task.assistant;dispatcher=$_.task.dispatcher}}},@{n='chat';e={@{assistant=$_.chat.assistant}}}
$qq=(& $m ui-cli --port 4970 call listAccounts --args '{\"away\":true}' | ConvertFrom-Json).frames | Where-Object type -eq accounts | ForEach-Object { @{type="accounts";agent=$_.agent;defaultSignedIn=$_.defaultSignedIn;defaultUsage=@{planType=$_.defaultUsage.planType;capturedAt=$_.defaultUsage.capturedAt;windows=@($_.defaultUsage.windows|Select-Object pool,label,remainingPercent,usedPercent,status,resetAt)};accounts=@($_.accounts | ForEach-Object { @{usage=@{planType=$_.usage.planType;capturedAt=$_.usage.capturedAt;windows=@($_.usage.windows|Select-Object pool,label,remainingPercent,usedPercent,status,resetAt)}} })} }
$tt=(& $m ui-cli --port 4970 traffic calls --hours 24 --limit 100|ConvertFrom-Json).rows | Select-Object sessionId,agent,leg,ts,model
$uses=(& $m ui-cli --port 4970 chat assistants uses ai-matrix|ConvertFrom-Json).uses
$g=@()
if ($aa.agent -contains 'grok') {
  $g=(& $m ui-cli --port 4970 call getUsage --args '{\"away\":true,\"fresh\":false}'|ConvertFrom-Json).frames | Where-Object type -eq usage | ForEach-Object {$_.usage} | Where-Object agent -eq grok | ForEach-Object {@{agent='grok';ok=$_.ok;capturedAt=$_.capturedAt;windows=@($_.windows|Select-Object pool,label,remainingPercent,usedPercent,status,resetAt)}}
}
$stats=$null
try {
 $r=(& $m ui-cli --port 4970 traffic stats --route own --days 30 --group-by model|ConvertFrom-Json)
 if ($null -ne $r.totals.costUsd) {
  $stats=@{fromMs=$r.fromMs;toMs=$r.toMs;totals=($r.totals|Select-Object calls,unpricedCalls,unmeteredCalls,input,output,cacheRead,cacheWrite,costUsd);breakdowns=@{models=@($r.breakdowns.models|Select-Object key,calls,costUsd);agents=@($r.breakdowns.agents|Select-Object key,calls,costUsd)};series=@($r.series|ForEach-Object {@{ts=$_.ts;costUsd=($_.groups|Measure-Object costUsd -Sum).Sum}})}
 }
} catch {$stats=$null}
$json=[PSCustomObject]@{stats=$stats;a=@($aa);s=@($ss);q=@($qq);t=@($tt);u=@($uses);g=@($g)} | ConvertTo-Json -Compress -Depth 10
$buf=[IO.MemoryStream]::new()
$zip=[IO.Compression.GZipStream]::new($buf,[IO.Compression.CompressionMode]::Compress,$true)
try { $data=[Text.Encoding]::UTF8.GetBytes($json); $zip.Write($data,0,$data.Length) } finally { $zip.Dispose() }
"z1."+[Convert]::ToBase64String($buf.ToArray())`
const macRead = `set -e
m="$HOME/.mirasim/bin/mirasim"
a=$("$m" ui-cli --port 4970 chat assistants list | /usr/bin/jq -c '[.assistants[]|{uid,id,name,agent,model,credit,disabled,runnable,uses}]')
s=$("$m" ui-cli --port 4970 sessions --limit 500 --full | /usr/bin/jq -c '[.[]|select(.archived!=true)|{sessionKey,agent,model,numTurns,runState,updatedAt,failed,phase,route,parentSessionKey,task:(.task|{assistant,dispatcher}),chat:(.chat|{assistant})}]')
q=$("$m" ui-cli --port 4970 call listAccounts --args '{"away":true}'| /usr/bin/jq -c 'def windowsOf: {planType,capturedAt,windows:[.windows[]?|{pool,label,remainingPercent,usedPercent,status,resetAt}]};[.frames[]|select(.type=="accounts")|{type,agent,defaultSignedIn,defaultUsage:(.defaultUsage|windowsOf),accounts:[.accounts[]?|{usage:(.usage|windowsOf)}]}]')
t=$("$m" ui-cli --port 4970 traffic calls --hours 24 --limit 100 | /usr/bin/jq -c '[.rows[]?|{sessionId,agent,leg,ts,model}]')
u=$("$m" ui-cli --port 4970 chat assistants uses ai-matrix|/usr/bin/jq -c '.uses//[]')
g='[]'
if printf '%s' "$a" | /usr/bin/jq -e 'any(.[]; .agent=="grok")' >/dev/null; then
 g=$("$m" ui-cli --port 4970 call getUsage --args '{"away":true,"fresh":false}'| /usr/bin/jq -c '[.frames[]|select(.type=="usage")|.usage[]?|select(.agent=="grok")|{agent,ok,capturedAt,windows:[.windows[]?|{pool,label,remainingPercent,usedPercent,status,resetAt}]}]')
fi
stats=$("$m" ui-cli --port 4970 traffic stats --route own --days 30 --group-by model | /usr/bin/jq -c 'def rows: [.[]?|{key,calls,costUsd}];{fromMs,toMs,totals:(.totals|{calls,unpricedCalls,unmeteredCalls,input,output,cacheRead,cacheWrite,costUsd}),breakdowns:{models:(.breakdowns.models|rows),agents:(.breakdowns.agents|rows)},series:[.series[]?|{ts,costUsd:([.groups[]?.costUsd]|add//0)}]}' ) || stats=null
[ -n "$stats" ] || stats=null
printf '{"stats":%s,"a":%s,"s":%s,"q":%s,"t":%s,"u":%s,"g":%s}\n' "$stats" "$a" "$s" "$q" "$t" "$u" "$g"`
const maxAge = 60 * time.Minute

// Store one atomic snapshot, including the 30 daily values. JSON-escaped
// command lines can exceed the Windows process limit for larger rosters.
func packed(r Result) string {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if json.NewEncoder(w).Encode(r) != nil || w.Close() != nil {
		return ""
	}
	return "z1." + base64.StdEncoding.EncodeToString(b.Bytes())
}
func unpacked(v any) []byte {
	if s := str(v); strings.HasPrefix(s, "z1.") {
		src, err := base64.StdEncoding.DecodeString(s[3:])
		if err != nil {
			return nil
		}
		z, err := gzip.NewReader(bytes.NewReader(src))
		if err != nil {
			return nil
		}
		defer z.Close()
		b, err := io.ReadAll(io.LimitReader(z, 2<<20))
		if err != nil || len(b) >= 2<<20 {
			return nil
		}
		return b
	}
	b, _ := json.Marshal(v)
	return b
}
func remote(n Network, id string) Result {
	if n.Targets[key(id)] != id || !safeID.MatchString(id) {
		return Result{Error: "设备未授权"}
	}
	f := obj(bridge("storage.get", M{"key": "mesh." + key(id), "scope": "user"}))
	if f == nil {
		return Result{Error: "暂时未读到远端摘要"}
	}
	b := unpacked(f["value"])
	var r Result
	if json.Unmarshal(b, &r) != nil || r.At <= 0 || r.At > ms()+15000 || ms()-r.At > maxAge.Milliseconds() {
		return Result{Error: "等待本人同步组网摘要"}
	}
	return r
}
func project(n Network, id string, fact M) Result {
	bad := Result{Error: "未返回可核对的摘要"}
	if n.Targets[key(id)] != id || !safeID.MatchString(id) || id == n.Here {
		return bad
	}
	work := arr(fact["workspaces"])
	platform := ""
	cmd := ""
	if len(work) > 0 {
		s := str(work[0]["path"])
		if len(s) > 2 && s[1] == ':' {
			platform = "windows"
			cmd = winRead
		} else if strings.HasPrefix(s, "/Users/") {
			platform = "darwin"
			cmd = macRead
		}
	}
	if cmd == "" {
		return Result{Error: "无法确定系统类型"}
	}
	info := cli("spaces", "run", "--on", id, "--max-seconds", "22", "--cmd", cmd)
	for _, x := range arr(info["results"]) {
		if x["status"] != "ok" {
			return Result{Error: "未取得授权摘要 · " + str(x["status"])}
		}
		var p M
		raw := strings.TrimSpace(str(x["output"]))
		body := []byte(raw)
		if strings.HasPrefix(raw, "z1.") {
			body = unpacked(raw)
		}
		if json.Unmarshal(body, &p) != nil {
			return Result{Error: fmt.Sprint("摘要不完整，长度 ", len(raw))}
		}
		accounts := withGrokUsage(arr(p["q"]), arr(p["g"]))
		if len(accounts) == 0 || len(arr(p["a"])) == 0 {
			return bad
		}
		for _, a := range arr(p["a"]) {
			if a["id"] == "matrix" {
				a["uses"] = p["u"]
			}
		}
		space := obj(frame("getSpaceCredit", "spaceCredit", M{"nodeId": id})["view"])
		result := Result{OS: platform, At: ms(), Bots: botView(M{"assistants": p["a"]}, M{"sessions": p["s"], "hasMore": len(arr(p["s"])) >= 500}, M{"rows": p["t"], "nextCursor": len(arr(p["t"])) >= 100}, nil, n.Owner), Quotas: quotaView(accounts, space, nil, nil, nil, n)}
		result.Quotas["usage"] = usageView(obj(p["stats"]), accounts)
		return result
	}
	if info == nil {
		return Result{Error: "组网未返回数据，请检查连接或权限"}
	}
	return bad
}

// This entry point is for a person at their own terminal or an explicitly
// requested foreground sync in their Mira conversation. Never started by MCP.
func syncOnce() (ok, retry bool) {
	me := obj(bridge("me", M{}))
	who := obj(frame("chatOpen", "chatOpened", M{})["me"])
	if who["role"] != "owner" || who["uid"] != me["id"] || str(me["id"]) == "" {
		fmt.Println("需要在星轨所在主机上由所有者发起")
		return false, false
	}
	n := readNetwork(str(me["id"]))
	if n.Error != "" {
		fmt.Println(n.Error)
		return false, false
	}
	var wg sync.WaitGroup
	var syncMu sync.Mutex
	ok = true
	attempts := 0
	for _, node := range n.Nodes {
		id := n.Targets[str(node["id"])]
		if id == "" || id == n.Here {
			continue
		}
		attempts++
		wg.Add(1)
		go func(id, name string) {
			defer wg.Done()
			info := cli("spaces", "status", "--on", id)
			var r Result
			r.Error = "请在本人终端或本人发起的 Mira 会话中同步"
			mayRetry := info["orbitStatus"] == "timeout"
			for _, x := range arr(info["results"]) {
				if x["nodeId"] != id {
					continue
				}
				switch x["status"] {
				case "ok":
					r = project(n, id, obj(x["facts"]))
					mayRetry = r.Error != "未取得授权摘要 · refused"
				case "failed":
					r.Error = "连接暂时失败"
					mayRetry = true
				}
			}
			syncMu.Lock()
			defer syncMu.Unlock()
			if r.Error != "" {
				ok = false
				retry = retry || mayRetry
				fmt.Println(name, r.Error)
				return
			}
			if snapshot := packed(r); snapshot == "" || obj(bridge("storage.set", M{"key": "mesh." + key(id), "value": snapshot, "scope": "user"}))["ok"] != true {
				ok = false
				retry = true
				fmt.Println(name, "未能保存到当前使用者")
				return
			}
			retry = true
			fmt.Println(name, len(r.Bots["bots"].([]M)), "Bot", len(r.Bots["sessions"].([]M)), "sessions", len(r.Quotas["rows"].([]M)), "limits")
		}(id, str(node["name"]))
	}
	wg.Wait()
	if attempts == 0 {
		fmt.Println("当前没有已连接且允许同步的远端设备")
	}
	return ok, retry
}
func foreground() {
	fmt.Println("星轨 · 通过 Mira 组网读取已授权的助手、会话状态和额度摘要。")
	for {
		start := time.Now()
		ok, retry := syncOnce()
		if !ok && (os.Args[1] != "watch" || !retry) {
			os.Exit(1)
		}
		if !ok {
			fmt.Println("部分设备未更新。保留成功的结果，下轮重新检查连接和授权。")
		}
		if os.Args[1] != "watch" {
			return
		}
		fmt.Println("当前窗口保持打开时约每 30 秒更新，按 Ctrl+C 停止。")
		time.Sleep(max(5*time.Second, 30*time.Second-time.Since(start)))
	}
}
