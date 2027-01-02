package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type M = map[string]any

var plugin = "orbit-mesh@direct"

const version = "0.1.2"

// Bind the private storage challenge to the installed copy. A catalog
// installation must never borrow the development copy's authorization.
func installedID(path string) string {
	root := filepath.Dir(filepath.Dir(filepath.Clean(path)))
	nameDir := filepath.Dir(root)
	if filepath.Base(filepath.Dir(nameDir)) == "mira" {
		name := filepath.Base(nameDir)
		if name == "orbit-mesh" || strings.EqualFold(name, "yurigong0129-eng.orbit-mesh") {
			return name + "@mira"
		}
		return ""
	}
	return "orbit-mesh@direct"
}

var (
	port         string
	exe          string
	proofPattern = regexp.MustCompile("^[0-9a-f]{48}$")
	safeID       = regexp.MustCompile("^[a-zA-Z0-9_-]{1,120}$")
	ops          = []string{"list_devices", "list_bots", "read_quotas"}
)

func str(v any) string { s, _ := v.(string); return s }
func obj(v any) M      { x, _ := v.(M); return x }
func arr(v any) []M {
	x, _ := v.([]any)
	o := []M{}
	for _, v := range x {
		if m := obj(v); m != nil {
			o = append(o, m)
		}
	}
	return o
}
func num(v any) float64 { x, _ := v.(float64); return x }
func key(s string) string {
	if s == "" {
		return ""
	}
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:12])
}
func first(v ...any) string {
	for _, x := range v {
		if s := str(x); s != "" {
			return s
		}
	}
	return ""
}
func short(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}
func ms() int64 { return time.Now().UnixMilli() }
func setup() bool {
	port = ""
	path, err := os.Executable()
	if err != nil {
		return false
	}
	plugin = installedID(path)
	if plugin == "" {
		return false
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return false
	}
	root := filepath.Join(home, ".mirasim")
	exe = filepath.Join(root, "bin", "mirasim")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	entries, _ := os.ReadDir(filepath.Join(root, "run"))
	for _, x := range entries {
		v := x.Name()
		if !strings.HasPrefix(v, "local-") || !strings.HasSuffix(v, ".token") {
			continue
		}
		p := v[6 : len(v)-6]
		n, e := strconv.Atoi(p)
		if e == nil && n > 0 && n <= 65535 && p == strconv.Itoa(n) && x.Type().IsRegular() {
			if port != "" {
				return false
			}
			port = p
		}
	}
	return port != ""
}

var slots = make(chan struct{}, 2)

func cli(args ...string) M {
	if args[0] != "spaces" {
		slots <- struct{}{}
		defer func() { <-slots }()
	}
	timeout := 6 * time.Second
	if len(args) > 1 && args[1] == "getSpaceNetwork" {
		timeout = 15 * time.Second
	}
	if args[0] == "spaces" {
		timeout = 26 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, append([]string{"ui-cli", "--port", port, "--timeout", strconv.Itoa(int(timeout.Milliseconds() - 600))}, args...)...)
	cmd.Dir, _ = os.UserHomeDir()
	hide(cmd)
	cmd.WaitDelay = 1 * time.Second
	b, e := cmd.Output()
	if args[0] == "spaces" && e != nil {
		// A structured refusal wins over a generic diagnostic on stderr.
		var reply M
		if json.Unmarshal(bytes.TrimPrefix(bytes.TrimSpace(b), []byte{239, 187, 191}), &reply) == nil {
			for _, x := range arr(reply["results"]) {
				if x["status"] == "refused" || x["status"] == "skipped" {
					return reply
				}
			}
		}
		if ex, ok := e.(*exec.ExitError); ok {
			message := strings.ToLower(string(ex.Stderr))
			for _, reason := range []string{"refused", "forbidden", "not_allowed", "not allowed", "denied", "unauthorized"} {
				if strings.Contains(message, reason) {
					return M{"orbitStatus": "denied"}
				}
			}
			if ctx.Err() == context.DeadlineExceeded {
				return M{"orbitStatus": "timeout"}
			}
			if strings.Contains(message, "could not tell which program is asking") {
				return M{"orbitStatus": "caller"}
			}
			if strings.Contains(message, "conversation") || strings.Contains(message, "not a session") {
				return M{"orbitStatus": "noConversation"}
			}
			if strings.Contains(message, "timeout") || strings.Contains(message, "timed out") {
				return M{"orbitStatus": "timeout"}
			}
		}
	}
	if os.Getenv("ORBIT_DEBUG") == "summary" {
		fmt.Fprintln(os.Stderr, "read", args[:min(2, len(args))], len(b), ctx.Err(), e)
	}
	if e != nil && len(b) == 0 {
		return nil
	}
	var out M
	if json.Unmarshal(bytes.TrimPrefix(bytes.TrimSpace(b), []byte{239, 187, 191}), &out) != nil {
		if os.Getenv("ORBIT_DEBUG") == "summary" {
			fmt.Fprintln(os.Stderr, "invalid JSON", args[0])
		}
		return nil
	}
	return out
}
func call(atom string, args M) []M {
	b, _ := json.Marshal(args)
	return arr(cli("call", atom, "--args", string(b))["frames"])
}
func frame(name, kind string, args M) M {
	for _, f := range call(name, args) {
		if f["type"] == kind {
			return f
		}
	}
	return nil
}
func bridge(action string, args M) any {
	r := frame("spaceAppCall", "spaceAppResult", M{"id": "plugin:" + plugin, "session": "orbit-owner", "action": action, "args": args})
	if r["ok"] != true {
		return nil
	}
	return r["data"]
}

type Network struct {
	Nodes   []M
	Here    string
	Owner   string
	Targets map[string]string
	Error   string
}

const missingNetwork = "组网接口未返回，请重试"

func network(f M, owner string) Network {
	n := Network{Here: str(f["here"]), Owner: owner, Targets: map[string]string{}}
	if f == nil {
		n.Error = missingNetwork
		return n
	}
	if n.Here == "" || f["available"] != true {
		n.Error = "暂时无法读取组网"
		return n
	}
	roles := map[string]string{}
	for _, x := range arr(f["candidates"]) {
		roles[str(x["nodeId"])] = str(x["role"])
	}
	seen := map[string]bool{}
	for _, x := range arr(f["members"]) {
		id := str(x["nodeId"])
		if !safeID.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		here := id == n.Here
		status := "unknown"
		switch x["state"] {
		case "ok", "online":
			status = "online"
		case "offline", "asleep", "sleeping":
			status = "offline"
		}
		platform := ""
		if here {
			platform = runtime.GOOS
			status = "online"
		}
		permitted := roles[id] == "owner" && x["kind"] == "attached"
		if permitted && status == "online" {
			n.Targets[key(id)] = id
		}
		n.Nodes = append(n.Nodes, M{"id": key(id), "name": short(first(x["name"], "未命名设备"), 64), "here": here, "state": status, "allowed": permitted, "os": platform})
	}
	if n.Targets[key(n.Here)] == "" {
		n.Error = "当前主机未确认所有者权限"
	}
	return n
}

// Both the local service and the foreground sync can miss a host response
// while the network refreshes. Retry only a missing frame, never a denial.
func readNetwork(owner string) Network {
	return requestNetwork(owner, func() M { return frame("getSpaceNetwork", "spaceNetwork", M{}) })
}

func requestNetwork(owner string, read func() M) Network {
	f := read()
	if f == nil {
		f = read()
	}
	return network(f, owner)
}

// The native service receives no caller identity in MCP. Match the short-lived
// challenge in the host owner's private plugin storage before returning data.
func authorize(token string) Network {
	denied := Network{Error: "未确认查看者身份，请使用这台设备的所有者账户重新打开星轨"}
	if !proofPattern.MatchString(token) || port == "" {
		return denied
	}
	var me, who M
	var p string
	parallel(func() { who = obj(frame("chatOpen", "chatOpened", M{})["me"]) }, func() { me = obj(bridge("me", M{})) }, func() { p = str(obj(bridge("storage.get", M{"scope": "user", "key": "orbit." + token[:12]}))["value"]) })
	if p != token || who["role"] != "owner" || who["uid"] != me["id"] || str(me["id"]) == "" {
		return denied
	}
	return readNetwork(str(me["id"]))
}
func parallel(tasks ...func()) {
	var w sync.WaitGroup
	for _, t := range tasks {
		w.Add(1)
		go func(fn func()) { defer w.Done(); fn() }(t)
	}
	w.Wait()
}

type Result struct {
	Note         string `json:",omitempty"`
	Bots, Quotas M
	Error        string
	OS           string
	At           int64
}
type Job struct {
	done  chan struct{}
	value Result
	until int64
}

var mu sync.Mutex
var jobs = map[string]*Job{}

func cached(id string, ttl int64, fn func() Result) Result {
	mu.Lock()
	for k, j := range jobs {
		if j.until > 0 && ms() >= j.until {
			delete(jobs, k)
		}
	}
	j := jobs[id]
	if j != nil {
		mu.Unlock()
		<-j.done
		return j.value
	}
	j = &Job{done: make(chan struct{})}
	jobs[id] = j
	mu.Unlock()
	j.value = fn()
	mu.Lock()
	defer mu.Unlock()
	if j.value.Error != "" || j.value.Note != "" {
		ttl = min(ttl, 3000)
	}
	j.until = ms() + ttl
	close(j.done)
	return j.value
}
func execTool(name string, args M) M {
	if !slices.Contains(ops, name) {
		return M{"error": "未知工具"}
	}
	for k := range args {
		if k != "proof" && k != "node" {
			return M{"error": "不支持的参数"}
		}
	}
	token := str(args["proof"])
	if !proofPattern.MatchString(token) {
		return M{"error": "请从星轨页面打开"}
	}
	n := signed(token)
	if n.Error != "" {
		return M{"error": n.Error}
	}
	if name == ops[0] {
		return M{"nodes": n.Nodes, "at": ms()}
	}
	id := n.Targets[str(args["node"])]
	if id == "" {
		return M{"error": "此设备不可用或未授权"}
	}
	kind := activity
	if name == ops[2] {
		kind = history
	}
	ttl := int64(5000)
	if kind == history && id == n.Here {
		ttl = historyEvery.Milliseconds()
	}
	v := cached(n.Owner+"/"+id+"/"+string(kind), ttl, func() Result {
		if id == n.Here {
			if kind == history {
				return localHistory(n)
			}
			return localActivity(n)
		}
		return onDemand(n, id, kind)
	})
	if v.Error != "" {
		return M{"error": v.Error}
	}
	payload := v.Bots
	if name == ops[2] {
		payload = v.Quotas
	} else if id == n.Here {
		// A dispatch can begin or finish before the activity sample expires.
		// Keep the cached map immutable across concurrent requests.
		payload = M{}
		for k, item := range v.Bots {
			payload[k] = item
		}
		payload["dispatches"] = readDispatches(n, v.Bots)
	}
	return M{"os": v.OS, "data": payload, "at": v.At, "syncNote": v.Note}
}

var authMu sync.Mutex
var authKey string
var authAt int64
var authNet Network

func signed(token string) Network {
	authMu.Lock()
	defer authMu.Unlock()
	if authKey == token && ms()-authAt < 24000 {
		return authNet
	}
	authNet = authorize(token)
	authKey = token
	authAt = ms()
	return authNet
}
func respond(q M) M {
	r := M{"jsonrpc": "2.0", "id": q["id"]}
	var v any
	switch q["method"] {
	case "initialize":
		v = M{"protocolVersion": "2024-11-05", "capabilities": M{"tools": M{}}, "serverInfo": M{"name": "orbit-mesh", "version": version}}
	case "ping":
		v = M{}
	case "tools/list":
		tools := []M{}
		for _, op := range ops {
			tools = append(tools, M{"name": op, "inputSchema": M{"type": "object", "properties": M{"node": M{"type": "string"}, "proof": M{"type": "string"}}, "additionalProperties": false}, "annotations": M{"readOnlyHint": true}})
		}
		v = M{"tools": tools}
	case "tools/call":
		p := obj(q["params"])
		val := execTool(str(p["name"]), obj(p["arguments"]))
		b, _ := json.Marshal(val)
		v = M{"content": []M{{"type": "text", "text": string(b)}}}
	default:
		r["error"] = M{"code": -32601, "message": "Method not found"}
		return r
	}
	r["result"] = v
	return r
}
func main() {
	ok := setup()
	if len(os.Args) == 2 && (os.Args[1] == "sync" || os.Args[1] == "watch") {
		if !ok {
			fmt.Fprintln(os.Stderr, "未找到唯一可用的 Mira 实例或插件安装位置，请核对本机 Mira 与星轨安装。")
			os.Exit(1)
		}
		foreground()
		return
	}
	if len(os.Args) != 2 || os.Args[1] != "serve" {
		return
	}
	if !ok {
		port = ""
	}
	scan := bufio.NewScanner(os.Stdin)
	var w sync.WaitGroup
	var write sync.Mutex
	limit := make(chan struct{}, 16)
	for scan.Scan() {
		var q M
		if json.Unmarshal(scan.Bytes(), &q) != nil || q["id"] == nil {
			continue
		}
		limit <- struct{}{}
		w.Add(1)
		go func(q M) {
			defer w.Done()
			defer func() { <-limit }()
			v := respond(q)
			b, _ := json.Marshal(v)
			write.Lock()
			fmt.Println(string(b))
			write.Unlock()
		}(q)
	}
	w.Wait()
}
