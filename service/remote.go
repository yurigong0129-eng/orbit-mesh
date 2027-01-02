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
$p=@(Get-ChildItem -LiteralPath "$HOME/.mirasim/run" -File -ErrorAction SilentlyContinue -Filter 'local-*.token' | ForEach-Object {if($_.Name -cmatch '^local-([1-9][0-9]{0,4})\.token$' -and [int]$Matches[1] -le 65535){$Matches[1]}})
if($p.Count -ne 1){exit 78}
$port=$p[0]
$PSNativeCommandArgumentPassing="Legacy"
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)`
const winZip = `$buf=[IO.MemoryStream]::new()
$zip=[IO.Compression.GZipStream]::new($buf,[IO.Compression.CompressionMode]::Compress,$true)
try { $data=[Text.Encoding]::UTF8.GetBytes($json); $zip.Write($data,0,$data.Length) } finally { $zip.Dispose() }
"z1."+[Convert]::ToBase64String($buf.ToArray())`
const winRead = winHead + `
$roster=(& $m ui-cli --port $port chat assistants list | ConvertFrom-Json)
if($LASTEXITCODE -ne 0 -or $null -eq $roster.assistants){throw "Incomplete roster"}
$aa=@($roster.assistants | Select-Object uid,id,name,agent,model,credit,disabled,runnable,uses)
$sf=(& $m ui-cli --port $port call listSessions --args '{\"scope\":\"global\",\"limit\":2000,\"archived\":\"exclude\"}'|ConvertFrom-Json).frames|Where-Object type -eq sessions|Select-Object -Last 1
if($LASTEXITCODE -ne 0 -or $null -eq $sf.sessions){throw "Incomplete activity"}
$ss=$sf.sessions | Select-Object sessionKey,agent,model,numTurns,runState,updatedAt,failed,phase,route,parentSessionKey,@{n='task';e={@{assistant=$_.task.assistant;dispatcher=$_.task.dispatcher}}},@{n='chat';e={@{assistant=$_.chat.assistant}}}
try { $tt=@((& $m ui-cli --port $port traffic calls --hours 24 --limit 100|ConvertFrom-Json).rows | Select-Object sessionId,agent,leg,ts,model); if($LASTEXITCODE -ne 0){$tt=$null} } catch { $tt=$null }
try { $uses=(& $m ui-cli --port $port chat assistants uses ai-matrix|ConvertFrom-Json).uses; if($LASTEXITCODE -ne 0){$uses=$null} } catch { $uses=$null }
$json=[PSCustomObject]@{a=@($aa);s=@($ss);more=$sf.hasMore;t=$tt;u=$uses}|ConvertTo-Json -Compress -Depth 10
` + winZip
const winHistory = winHead + `
$qq=(& $m ui-cli --port $port call listAccounts --args '{\"away\":true}' | ConvertFrom-Json).frames | Where-Object type -eq accounts | ForEach-Object { @{type="accounts";agent=$_.agent;defaultSignedIn=$_.defaultSignedIn;defaultUsage=@{planType=$_.defaultUsage.planType;capturedAt=$_.defaultUsage.capturedAt;windows=@($_.defaultUsage.windows|Select-Object pool,label,remainingPercent,usedPercent,status,resetAt)};accounts=@($_.accounts | ForEach-Object { @{usage=@{planType=$_.usage.planType;capturedAt=$_.usage.capturedAt;windows=@($_.usage.windows|Select-Object pool,label,remainingPercent,usedPercent,status,resetAt)}} })} }
$g=@()
try { $g=(& $m ui-cli --port $port call getUsage --args '{\"away\":true,\"fresh\":false}'|ConvertFrom-Json).frames | Where-Object type -eq usage | ForEach-Object {$_.usage} | Where-Object agent -eq grok | ForEach-Object {@{agent='grok';ok=$_.ok;capturedAt=$_.capturedAt;windows=@($_.windows|Select-Object pool,label,remainingPercent,usedPercent,status,resetAt)}} } catch { $g=@() }
$stats=$null
try {
 $r=(& $m ui-cli --port $port traffic stats --route own --days 30 --group-by model|ConvertFrom-Json)
 if ($null -ne $r.totals.costUsd) {
  $stats=@{fromMs=$r.fromMs;toMs=$r.toMs;totals=($r.totals|Select-Object calls,unpricedCalls,unmeteredCalls,input,output,cacheRead,cacheWrite,costUsd);breakdowns=@{models=@($r.breakdowns.models|Select-Object key,calls,costUsd);agents=@($r.breakdowns.agents|Select-Object key,calls,costUsd)};series=@($r.series|ForEach-Object {@{ts=$_.ts;costUsd=($_.groups|Measure-Object costUsd -Sum).Sum}})}
 }
} catch {$stats=$null}
$json=[PSCustomObject]@{q=@($qq);g=@($g);stats=$stats}|ConvertTo-Json -Compress -Depth 10
` + winZip
const macHead = `set -e
m="$HOME/.mirasim/bin/mirasim"
port=
set +f
if [ -n "$ZSH_VERSION" ]; then setopt NULL_GLOB; fi
for f in "$HOME"/.mirasim/run/local-*.token; do
 [ -f "$f" ] || continue
 p=${f##*/local-}; p=${p%.token}
 case "$p" in ""|0*|*[!0-9]*|??????*) continue ;; esac
 [ "$p" -le 65535 ] || continue
 [ -z "$port" ] || exit 78
 port=$p
done
[ -n "$port" ] || exit 78`
const macRead = macHead + `
a=$("$m" ui-cli --port $port chat assistants list | /usr/bin/jq -ce 'select(.assistants|type=="array") | [.assistants[]|{uid,id,name,agent,model,credit,disabled,runnable,uses}]')
s=$("$m" ui-cli --port $port call listSessions --args '{"scope":"global","limit":2000,"archived":"exclude"}' | /usr/bin/jq -ce '([.frames[]|select(.type=="sessions")]|last)|select(.sessions|type=="array")|{more:.hasMore,s:[.sessions[]|{sessionKey,agent,model,numTurns,runState,updatedAt,failed,phase,route,parentSessionKey,task:(.task|{assistant,dispatcher}),chat:(.chat|{assistant})}]}')
t=$("$m" ui-cli --port $port traffic calls --hours 24 --limit 100 | /usr/bin/jq -c '[.rows[]?|{sessionId,agent,leg,ts,model}]') || t=null
[ -n "$t" ] || t=null
u=$("$m" ui-cli --port $port chat assistants uses ai-matrix|/usr/bin/jq -c '.uses//[]') || u=null
[ -n "$u" ] || u=null
printf '{"a":%s,"ss":%s,"t":%s,"u":%s}\n' "$a" "$s" "$t" "$u" | /usr/bin/gzip -c | /usr/bin/base64 -b 0 | /usr/bin/awk 'BEGIN{printf "z1."}{printf "%s",$0}'`
const macHistory = macHead + `
q=$("$m" ui-cli --port $port call listAccounts --args '{"away":true}'| /usr/bin/jq -ce 'def windowsOf: {planType,capturedAt,windows:[.windows[]?|{pool,label,remainingPercent,usedPercent,status,resetAt}]};[.frames[]|select(.type=="accounts")|{type,agent,defaultSignedIn,defaultUsage:(.defaultUsage|windowsOf),accounts:[.accounts[]?|{usage:(.usage|windowsOf)}]}]')
g=$("$m" ui-cli --port $port call getUsage --args '{"away":true,"fresh":false}'| /usr/bin/jq -c '[.frames[]|select(.type=="usage")|.usage[]?|select(.agent=="grok")|{agent,ok,capturedAt,windows:[.windows[]?|{pool,label,remainingPercent,usedPercent,status,resetAt}]}]') || g='[]'
[ -n "$g" ] || g='[]'
stats=$("$m" ui-cli --port $port traffic stats --route own --days 30 --group-by model | /usr/bin/jq -c 'def rows: [.[]?|{key,calls,costUsd}];{fromMs,toMs,totals:(.totals|{calls,unpricedCalls,unmeteredCalls,input,output,cacheRead,cacheWrite,costUsd}),breakdowns:{models:(.breakdowns.models|rows),agents:(.breakdowns.agents|rows)},series:[.series[]?|{ts,costUsd:([.groups[]?.costUsd]|add//0)}]}' ) || stats=null
[ -n "$stats" ] || stats=null
printf '{"q":%s,"g":%s,"stats":%s}\n' "$q" "$g" "$stats"`
const instanceError = "远端没有唯一可用的 Mira 实例，请核对主机"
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

const (
	readRefused    = "未取得授权摘要 · refused"
	missingCaller  = "Mira 未识别调用程序，请在本人已授权的 Mira 会话中同步"
	missingSession = "本次同步缺少 Mira 会话，请在本人已授权的 Mira 会话中同步"
	readTimeout    = "远端查询超时"
)

func readFailure(info M, id string) string {
	for _, x := range arr(info["results"]) {
		if x["nodeId"] == id && (x["status"] == "refused" || x["status"] == "skipped") {
			return readRefused
		}
	}
	switch info["orbitStatus"] {
	case "denied":
		return readRefused
	case "caller":
		return missingCaller
	case "noConversation":
		return missingSession
	case "timeout":
		return readTimeout
	}
	return ""
}

func stopsWatch(reason string) bool {
	return reason == readRefused || reason == missingCaller || reason == missingSession
}

func peerPlatform(work []M) string {
	platform := ""
	for _, w := range work {
		s := str(w["path"])
		var detected string
		switch {
		case len(s) > 2 && s[1] == ':' && (s[2] == '\\' || s[2] == '/'):
			detected = "windows"
		case strings.HasPrefix(s, "/Users/"), strings.HasPrefix(s, "/Volumes/"):
			detected = "darwin"
		default:
			continue
		}
		if platform != "" && platform != detected {
			return ""
		}
		platform = detected
	}
	return platform
}

func project(n Network, id string, fact M, kind part) Result {
	bad := Result{Error: "未返回可核对的摘要"}
	if n.Owner == "" || n.Targets[key(id)] != id || !safeID.MatchString(id) || id == n.Here {
		return bad
	}
	platform := peerPlatform(arr(fact["workspaces"]))
	cmd := ""
	switch platform {
	case "windows":
		cmd = windowsReadCommand()
		if kind == history {
			cmd = winCommand(winHistory)
		}
	case "darwin":
		cmd = macRead
		if kind == history {
			cmd = macHistory
		}
	}
	if cmd == "" {
		return Result{Error: "无法确定系统类型"}
	}
	info := cli("spaces", "run", "--on", id, "--max-seconds", "22", "--cmd", cmd)
	if reason := readFailure(info, id); reason != "" {
		return Result{Error: reason}
	}
	for _, x := range arr(info["results"]) {
		if x["nodeId"] != id {
			continue
		}
		if x["status"] != "ok" {
			if x["status"] == "failed" && num(x["code"]) == 78 {
				return Result{Error: instanceError}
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
			_, validBots := p["a"].([]any)
			if _, ok := p["s"].([]any); !ok || !validBots {
				return bad
			}
			for _, a := range arr(p["a"]) {
				if a["id"] == "matrix" && p["u"] != nil {
					a["uses"] = p["u"]
				}
			}
			var traffic M
			if rows, ok := p["t"].([]any); ok {
				traffic = M{"rows": rows}
				if len(rows) >= 100 {
					traffic["nextCursor"] = true
				}
			}
			bots := botView(M{"assistants": p["a"]}, M{"sessions": p["s"], "hasMore": p["more"] == true}, traffic, nil, n.Owner)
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
func syncOnce(parts ...part) (ok, retry, missingFrame bool) {
	me := obj(bridge("me", M{}))
	who := obj(frame("chatOpen", "chatOpened", M{})["me"])
	if who["role"] != "owner" || who["uid"] != me["id"] || str(me["id"]) == "" {
		fmt.Println("需要在星轨所在主机上由所有者发起")
		return false, false, false
	}
	n := readNetwork(str(me["id"]))
	if n.Error != "" {
		fmt.Println(n.Error)
		// Recheck the owner and the entire network on the next foreground
		// iteration after a missing frame. A denial still stops the watch.
		return false, n.Error == missingNetwork, n.Error == missingNetwork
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
					if x["status"] == "ok" && readFailure(info, id) == "" {
						facts = obj(x["facts"])
					}
					transient = x["status"] == "failed"
					break
				}
			}
			if facts == nil {
				syncMu.Lock()
				ok = false
				if !transient || stopsWatch(readFailure(info, id)) {
					denied = true
					fmt.Println(name, "设备状态", first(readFailure(info, id), "未取得设备状态，需核对授权和目标信息"))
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
					if stopsWatch(r.Error) {
						denied = true
					}
					fmt.Println(name, string(k), first(r.Error, r.Note, "摘要不完整"))
					return
				}
				if k == activity {
					fmt.Println(name, "助手和会话已更新", time.UnixMilli(r.At).Format(time.RFC3339))
				} else if obj(r.Quotas["usage"]) != nil {
					fmt.Println(name, "额度和用量已更新", time.UnixMilli(r.At).Format(time.RFC3339))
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
		return false, true, false
	}
	return ok, !denied, false
}

type watchResult struct {
	keep         bool
	missingFrame bool
}

// A slow usage request must not delay an activity tick. At most one read
// per stream may run. A denial stops both timers and drains in-flight work.
func watchStreams(a, q <-chan time.Time, read func(part) watchResult) {
	type outcome struct {
		k part
		watchResult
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
	// Only a missing membership frame is eligible. One extra usage
	// attempt per period, on the next activity tick. Re-enter syncOnce
	// to revalidate the owner and targets. Never replay a peer command.
	pending, used := false, false
	launch(activity)
	launch(history)
	for a != nil || len(running) > 0 {
		select {
		case <-a:
			launch(activity)
			if pending {
				pending, used = false, true
				launch(history)
			}
		case <-q:
			if !running[history] {
				pending, used = false, false
				launch(history)
			}
		case r := <-done:
			delete(running, r.k)
			if !r.keep {
				a = nil
				q = nil
				pending = false
			} else if r.k == history && r.missingFrame && !used && a != nil {
				pending = true
			}
		}
	}
}

func foreground() {
	fmt.Println("星轨 · 通过 Mira 组网读取已授权的助手、会话状态和额度摘要。")
	if os.Args[1] == "sync" {
		if ok, _, _ := syncOnce(activity, history); !ok {
			os.Exit(1)
		}
		return
	}
	fmt.Println("保持窗口打开，约每 15 秒检查助手和会话，约每 5 分钟更新用量，按 Ctrl+C 停止。")
	a, q := time.NewTicker(activityEvery), time.NewTicker(historyEvery)
	watchStreams(a.C, q.C, func(k part) watchResult {
		ok, retry, missing := syncOnce(k)
		if !ok && retry {
			fmt.Printf("[%s] 部分设备未更新。保留成功的结果，下轮重新检查连接和授权。\n", k)
		}
		return watchResult{keep: ok || retry, missingFrame: missing}
	})
	a.Stop()
	q.Stop()
	os.Exit(1)
}
