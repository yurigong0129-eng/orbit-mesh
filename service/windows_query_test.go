package main

import (
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestWindowsQueryUsesFixedPowerShellScript(t *testing.T) {
	args := strings.Fields(windowsReadCommand())
	if len(args) != 5 || strings.Join(args[:4], " ") != "powershell.exe -NoProfile -NonInteractive -EncodedCommand" {
		t.Fatalf("expected one shell-safe argument after the fixed PowerShell invocation")
	}
	if len(windowsReadCommand()) > 8191 {
		t.Fatal("query may exceed Windows command length")
	}
	b, err := base64.StdEncoding.DecodeString(args[4])
	if err != nil || len(b)%2 != 0 {
		t.Fatal("invalid UTF-16LE payload")
	}
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	if string(utf16.Decode(units)) != winRead {
		t.Fatal("query changed while crossing the host shell")
	}
}

func TestExpiredDetailsAndDenials(t *testing.T) {
	const now = int64(9_000_000)
	n := Network{Owner: "owner", Here: "self", Targets: map[string]string{key("other"): "other"}}
	old := Result{At: now - maxAge.Milliseconds(), Bots: M{"read": true}, Quotas: M{"accounts": true}}
	expired := decodeRemote(packed(old), now)
	if expired.Error != expiredDetail || expired.Bots != nil || expired.Quotas != nil || expired.At != 0 {
		t.Fatal("expired data leaked")
	}
	noCaller := func(string) M { return M{"orbitStatus": "noConversation"} }
	get := func(last Result) Result { return readOnDemand(n, "other", last, now, noCaller, nil) }
	if !strings.Contains(get(expired).Error, "超过 1 小时") || !strings.Contains(get(decodeRemote(nil, now)).Error, "首次") {
		t.Fatal("missing and expired snapshots must differ")
	}
	old.At++
	if r := get(decodeRemote(packed(old), now)); r.Error != "" || r.Note == "" || r.At != old.At {
		t.Fatal("valid snapshot lost")
	}
	denied := func(string) M { return M{"results": []any{M{"nodeId": "other", "status": "refused"}}} }
	if r := readOnDemand(n, "other", expired, now, denied, nil); !strings.Contains(r.Error, "未授权") || r.Bots != nil {
		t.Fatal("denial must override the previous reason")
	}
}

// Get-ChildItem can autoload a Windows PowerShell module. With EncodedCommand,
// the progress stream then adds CLIXML to Mira's combined process output.
func TestWindowsNoProgressBeforePortDiscovery(t *testing.T) {
	for _, script := range []string{winRead, winHistory} {
		p := strings.Index(script, `$ProgressPreference="SilentlyContinue"`)
		d := strings.Index(script, "Get-ChildItem")
		if p < 0 || d < 0 || p >= d {
			t.Fatal("progress can corrupt Windows response before instance detection")
		}
	}
}
