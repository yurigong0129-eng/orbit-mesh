package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// Fixed queries, filtered at source and gated by Mira's caller checks.
// Neither paths nor commands are supplied by the UI.
const winHead = `$m="$HOME/.mirasim/bin/mirasim.exe"
$ErrorActionPreference="Stop"
$ProgressPreference="SilentlyContinue"
$PSNativeCommandArgumentPassing="Legacy"
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)`
const winZip = `$buf=[IO.MemoryStream]::new()
$zip=[IO.Compression.GZipStream]::new($buf,[IO.Compression.CompressionMode]::Compress,$true)
try { $data=[Text.Encoding]::UTF8.GetBytes($json); $zip.Write($data,0,$data.Length) } finally { $zip.Dispose() }
"z1."+[Convert]::ToBase64String($buf.ToArray())`
const winRead = winHead + `
$aa=(& $m ui-cli --port 4970 chat assistants list | ConvertFrom-Json).assistants | Select-Object uid,id,name,agent,model,credit,disabled,runnable,uses
$sf=(& $m ui-cli --port 4970 call listSessions --args '{\"scope\":\"global\",\"limit\":2000,\"archived\":\"exclude\"}'|ConvertFrom-Json).frames|Where-Object type -eq sessions|Select-Object -Last 1
if($null -eq $sf.sessions -or $null -eq $aa){throw "Incomplete activity"}
$ss=$sf.sessions | Select-Object sessionKey,agent,model,numTurns,runState,updatedAt,failed,phase,route,parentSessionKey,@{n='task';e={@{assistant=$_.task.assistant;dispatcher=$_.task.dispatcher}}},@{n='chat';e={@{assistant=$_.chat.assistant}}}
$tt=(& $m ui-cli --port 4970 traffic calls --hours 24 --limit 100|ConvertFrom-Json).rows | Select-Object sessionId,agent,leg,ts,model
$uses=(& $m ui-cli --port 4970 chat assistants uses ai-matrix|ConvertFrom-Json).uses
$json=[PSCustomObject]@{a=@($aa);s=@($ss);more=$sf.hasMore;t=@($tt);u=@($uses)}|ConvertTo-Json -Compress -Depth 10
` + winZip
const winHistory = winHead + `
$qq=(& $m ui-cli --port 4970 call listAccounts --args '{\"away\":true}' | ConvertFrom-Json).frames | Where-Object type -eq accounts | ForEach-Object { @{type="accounts";agent=$_.agent;defaultSignedIn=$_.defaultSignedIn;defaultUsage=@{planType=$_.defaultUsage.planType;capturedAt=$_.defaultUsage.capturedAt;windows=@($_.defaultUsage.windows|Select-Object pool,label,remainingPercent,usedPercent,status,resetAt)};accounts=@($_.accounts | ForEach-Object { @{usage=@{planType=$_.usage.planType;capturedAt=$_.usage.capturedAt;windows=@($_.usage.windows|Select-Object pool,label,remainingPercent,usedPercent,status,resetAt)}} })} }
$g=@()
  $g=(& $m ui-cli --port 4970 call getUsage --args '{\"away\":true,\"fresh\":false}'|ConvertFrom-Json).frames | Where-Object type -eq usage | ForEach-Object {$_.usage} | Where-Object agent -eq grok | ForEach-Object {@{agent='grok';ok=$_.ok;capturedAt=$_.capturedAt;windows=@($_.windows|Select-Object pool,label,remainingPercent,usedPercent,status,resetAt)}}
$stats=$null
try {
 $r=(& $m ui-cli --port 4970 traffic stats --route own --days 30 --group-by model|ConvertFrom-Json)
 if ($null -ne $r.totals.costUsd) {
  $stats=@{fromMs=$r.fromMs;toMs=$r.toMs;totals=($r.totals|Select-Object calls,unpricedCalls,unmeteredCalls,input,output,cacheRead,cacheWrite,costUsd);breakdowns=@{models=@($r.breakdowns.models|Select-Object key,calls,costUsd);agents=@($r.breakdowns.agents|Select-Object key,calls,costUsd)};series=@($r.series|ForEach-Object {@{ts=$_.ts;costUsd=($_.groups|Measure-Object costUsd -Sum).Sum}})}
 }
} catch {$stats=$null}
$json=[PSCustomObject]@{q=@($qq);g=@($g);stats=$stats}|ConvertTo-Json -Compress -Depth 10
` + winZip
const macHead = `set -e
m="$HOME/.mirasim/bin/mirasim"`
const macRead = macHead + `
a=$("$m" ui-cli --port 4970 chat assistants list | /usr/bin/jq -c '[.assistants[]|{uid,id,name,agent,model,credit,disabled,runnable,uses}]')
s=$("$m" ui-cli --port 4970 call listSessions --args '{"scope":"global","limit":2000,"archived":"exclude"}' | /usr/bin/jq -ce '([.frames[]|select(.type=="sessions")]|last)|select(.sessions|type=="array")|{more:.hasMore,s:[.sessions[]|{sessionKey,agent,model,numTurns,runState,updatedAt,failed,phase,route,parentSessionKey,task:(.task|{assistant,dispatcher}),chat:(.chat|{assistant})}]}')
t=$("$m" ui-cli --port 4970 traffic calls --hours 24 --limit 100 | /usr/bin/jq -c '[.rows[]?|{sessionId,agent,leg,ts,model}]')
u=$("$m" ui-cli --port 4970 chat assistants uses ai-matrix|/usr/bin/jq -c '.uses//[]')
printf '{"a":%s,"ss":%s,"t":%s,"u":%s}\n' "$a" "$s" "$t" "$u" | /usr/bin/gzip -c | /usr/bin/base64 -b 0 | /usr/bin/awk 'BEGIN{printf "z1."}{printf "%s",$0}'`
const macHistory = macHead + `
q=$("$m" ui-cli --port 4970 call listAccounts --args '{"away":true}'| /usr/bin/jq -c 'def windowsOf: {planType,capturedAt,windows:[.windows[]?|{pool,label,remainingPercent,usedPercent,status,resetAt}]};[.frames[]|select(.type=="accounts")|{type,agent,defaultSignedIn,defaultUsage:(.defaultUsage|windowsOf),accounts:[.accounts[]?|{usage:(.usage|windowsOf)}]}]')
g=$("$m" ui-cli --port 4970 call getUsage --args '{"away":true,"fresh":false}'| /usr/bin/jq -c '[.frames[]|select(.type=="usage")|.usage[]?|select(.agent=="grok")|{agent,ok,capturedAt,windows:[.windows[]?|{pool,label,remainingPercent,usedPercent,status,resetAt}]}]') || g='[]'
stats=$("$m" ui-cli --port 4970 traffic stats --route own --days 30 --group-by model | /usr/bin/jq -c 'def rows: [.[]?|{key,calls,costUsd}];{fromMs,toMs,totals:(.totals|{calls,unpricedCalls,unmeteredCalls,input,output,cacheRead,cacheWrite,costUsd}),breakdowns:{models:(.breakdowns.models|rows),agents:(.breakdowns.agents|rows)},series:[.series[]?|{ts,costUsd:([.groups[]?.costUsd]|add//0)}]}' ) || stats=null
[ -n "$stats" ] || stats=null
printf '{"q":%s,"g":%s,"stats":%s}\n' "$q" "$g" "$stats"`
const maxAge = 60 * time.Minute

// Mira runs Windows commands under either Git Bash or PowerShell. Pass the
// fixed script to Windows PowerShell itself so the outer shell cannot parse
// its variables, JSON literals and pipelines. -EncodedCommand uses UTF-16LE.
func windowsReadCommand() string { return winCommand(winRead) }
func winCommand(script string) string {
	units := utf16.Encode([]rune(script))
	b := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(b[2*i:], u)
	}
	return "powershell.exe -NoProfile -NonInteractive -EncodedCommand " + base64.StdEncoding.EncodeToString(b)
}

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

const expiredDetail = "设备在线，详情已超过 1 小时，请重新同步"

func decodeRemote(v any, now int64) Result {
	var r Result
	if json.Unmarshal(unpacked(v), &r) != nil || r.At <= 0 || r.At > now+15000 {
		return Result{Error: "等待本人同步组网摘要"}
	}
	if now-r.At >= maxAge.Milliseconds() {
		// Preserve the reason only. Never pass expired details to the page.
		return Result{Error: expiredDetail}
	}
	return r
}

func project(n Network, id string, fact M, kind part) Result {
	bad := Result{Error: "未返回可核对的摘要"}
	if n.Owner == "" || n.Targets[key(id)] != id || !safeID.MatchString(id) || id == n.Here {
		return bad
	}
	work := arr(fact["workspaces"])
	platform := ""
	cmd := ""
	if len(work) > 0 {
		s := str(work[0]["path"])
		if len(s) > 2 && s[1] == ':' {
			platform = "windows"
			cmd = windowsReadCommand()
			if kind == history {
				cmd = winCommand(winHistory)
			}
		} else if strings.HasPrefix(s, "/Users/") {
			platform = "darwin"
			cmd = macRead
			if kind == history {
				cmd = macHistory
			}
		}
	}
	if cmd == "" {
		return Result{Error: "无法确定系统类型"}
	}
	info := cli("spaces", "run", "--on", id, "--max-seconds", "22", "--cmd", cmd)
	if info["orbitStatus"] == "caller" || info["orbitStatus"] == "noConversation" {
		return Result{Error: "未取得授权摘要 · refused"}
	}
	for _, x := range arr(info["results"]) {
		if x["nodeId"] != id {
			continue
		}
		if x["status"] != "ok" {
			if x["status"] == "skipped" {
				return Result{Error: "未取得授权摘要 · refused"}
			}
			if platform == "windows" && x["status"] == "failed" && num(x["code"]) != 0 {
				return Result{Error: fmt.Sprintf("Windows 摘要查询失败（退出码 %d）", int(num(x["code"])))}
			}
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
		at := ms()
		if kind == activity {
			if ss := obj(p["ss"]); ss != nil {
				p["s"] = ss["s"]
				p["more"] = ss["more"]
			}
			if _, ok := p["s"].([]any); !ok || len(arr(p["a"])) == 0 {
				return bad
			}
			for _, a := range arr(p["a"]) {
				if a["id"] == "matrix" {
					a["uses"] = p["u"]
				}
			}
			bots := botView(M{"assistants": p["a"]}, M{"sessions": p["s"], "hasMore": p["more"] == true}, M{"rows": p["t"], "nextCursor": len(arr(p["t"])) >= 100}, nil, n.Owner)
			return Result{OS: platform, At: at, Bots: bots}
		}
		accounts := withGrokUsage(arr(p["q"]), arr(p["g"]))
		if len(accounts) == 0 {
			return bad
		}
		space := obj(frame("getSpaceCredit", "spaceCredit", M{"nodeId": id})["view"])
		q := quotaView(accounts, space, nil, nil, nil, n)
		q["usage"] = usageView(obj(p["stats"]), accounts)
		return Result{OS: platform, At: at, Quotas: q}

	}
	if info == nil {
		return Result{Error: "组网未返回数据，请检查连接或权限"}
	}
	return bad
}

// This entry point is for a person at their own terminal or an explicitly
// requested foreground sync in their Mira conversation. Never started by MCP.
func syncOnce(parts ...part) (ok, retry bool) {
	me := obj(bridge("me", M{}))
	who := obj(frame("chatOpen", "chatOpened", M{})["me"])
	if who["role"] != "owner" || who["uid"] != me["id"] || str(me["id"]) == "" {
		fmt.Println("需要在星轨所在主机上由所有者发起")
		return false, false
	}
	n := readNetwork(str(me["id"]))
	if n.Error != "" {
		fmt.Println(n.Error)
		// Recheck the owner and the entire network on the next foreground
		// iteration after a missing frame. A denial still stops the watch.
		return false, n.Error == missingNetwork
	}
	var wg sync.WaitGroup
	var syncMu sync.Mutex
	ok = true
	attempts := 0
	denied := false
	for _, node := range n.Nodes {
		id := n.Targets[str(node["id"])]
		if id == "" || id == n.Here {
			continue
		}
		attempts++
		wg.Add(1)
		go func(id, name string) {
			defer wg.Done()
			info := networkStatus(id)
			var facts M
			transient := info == nil || info["orbitStatus"] == "timeout"
			for _, x := range arr(info["results"]) {
				if x["nodeId"] == id {
					if x["status"] == "ok" {
						facts = obj(x["facts"])
					}
					transient = x["status"] == "failed"
					break
				}
			}
			if facts == nil {
				syncMu.Lock()
				ok = false
				if !transient {
					denied = true
					fmt.Println(name, "未取得组网授权，请在本人已授权的 Mira 会话中同步")
				} else {
					fmt.Println(name, "暂时未取得设备状态")
				}
				syncMu.Unlock()
				return
			}
			pull := func(k part) {
				old := remote(n, id, k)
				r := mergeRefresh(k, old, project(n, id, facts, k), ms())
				if r.Error == "" && r.At > old.At && !storeSample(n, id, k, r) {
					r.Error = "未能保存到当前使用者"
				}
				syncMu.Lock()
				defer syncMu.Unlock()
				if r.Error != "" || r.Note != "" || !k.present(r) {
					ok = false
					if r.Error == "未取得授权摘要 · refused" {
						denied = true
					}
					fmt.Println(name, string(k), first(r.Error, r.Note, "摘要不完整"))
					return
				}
				if k == activity {
					fmt.Println(name, "助手和会话已更新")
				} else if obj(r.Quotas["usage"]) != nil {
					fmt.Println(name, "额度和用量已更新")
				} else {
					ok = false
					fmt.Println(name, "额度已更新，暂未取得用量")
				}
			}
			var steps []func()
			for _, k := range parts {
				steps = append(steps, func() { pull(k) })
			}
			parallel(steps...)
		}(id, str(node["name"]))
	}
	wg.Wait()
	if attempts == 0 {
		fmt.Println("当前没有已连接且允许同步的远端设备")
	}
	return ok, !denied
}

// A slow usage request must not delay an activity tick. At most one read
// per stream may run. A denial stops both timers and drains in-flight work.
func watchStreams(a, q <-chan time.Time, read func(part) bool) {
	type outcome struct {
		k    part
		keep bool
	}
	done := make(chan outcome, 2)
	running := map[part]bool{}
	launch := func(k part) {
		if running[k] {
			return
		}
		running[k] = true
		go func() { done <- outcome{k, read(k)} }()
	}
	launch(activity)
	launch(history)
	for a != nil || len(running) > 0 {
		select {
		case <-a:
			launch(activity)
		case <-q:
			launch(history)
		case r := <-done:
			delete(running, r.k)
			if !r.keep {
				a = nil
				q = nil
			}
		}
	}
}

func foreground() {
	fmt.Println("星轨 · 通过 Mira 组网读取已授权的助手、会话状态和额度摘要。")
	if os.Args[1] == "sync" {
		if ok, _ := syncOnce(activity, history); !ok {
			os.Exit(1)
		}
		return
	}
	fmt.Println("保持窗口打开，约每 15 秒检查助手和会话，约每 5 分钟更新用量，按 Ctrl+C 停止。")
	a, q := time.NewTicker(activityEvery), time.NewTicker(historyEvery)
	watchStreams(a.C, q.C, func(k part) bool {
		ok, retry := syncOnce(k)
		if !ok && retry {
			fmt.Println("部分设备未更新。保留成功的结果，下轮重新检查连接和授权。")
		}
		return ok || retry
	})
	a.Stop()
	q.Stop()
	os.Exit(1)
}
