# Review notes · 0.1.2

## Stability changes

- Resolve one numeric port from local-*.token filenames on both hosts, without reading token contents. Missing or ambiguous instance markers stop the read.
- A missing session or caller holds status checks for that peer for one minute. The next due request rechecks through Mira. Explicit refusal hides both streams. This does not grant a background identity.
- If watch misses a network membership frame during a usage tick, allow one additional attempt on an activity tick. Verify owner and membership again. No automatic replay of rejected remote commands.
- Remote activity leaves the live counts at 90 seconds. Old details expire per stream at one hour. A delayed usage reply must match a still-authorized device ticket. The managed service is on demand, with idleSec 120. No OS scheduler, additional runtime, or external service is installed.

## Installation

One repository snapshot ships the unminified self-contained page, five demo images, the Go sources and both executables. The service command is the extensionless path under pro.mira. Windows resolves orbit.exe (x64). The macOS target is the executable orbit (Apple Silicon). The service has no daemon installer or external listeners. Only the owner can complete the local viewer challenge. A catalog install uses its own plugin storage, independently of a sideload.

## Data flow

- A single bundled MP3 is embedded in the app HTML. Playback is opt-in and loops locally. The volume preference is stored in the current viewer's personal plugin storage. The package contains no user preference values, account snapshots or device records. Test play, pause, mute and volume, then reload and check that playback waits for user interaction.

- The host launches the local service on demand through .mcp.json and reclaims it when idle. Running this executable is necessary to call the installed Mira CLI and project local device, routing and usage records to the page. The service only offers list_devices, list_bots and read_quotas. There is no user-supplied command, arbitrary file path or remote-control tool in the UI.
- The service identifies the unique Mira instance by the local port filename and invokes the local CLI. The page creates a short-lived random challenge in the viewer's private plugin storage. The service checks it and the host owner before serving data. Device identifiers in the page are hashed.
- For attribution it reads the tail of the local outbound network operations log (up to 4 MiB). For explicitly traced operations it can inspect the originating session's tool receipts (up to 16 MiB) to match task IDs. It does not deliver chat text, command lines, account secrets or full paths to the page. The app uses assistant names, model and agent identifiers, session metadata, folder display names and estimates.
- Remote queries are restricted to online, attached, owner-authorized nodes in Mira. They use fixed PowerShell or shell and jq queries through Mira's spaces command. These queries are visible in Mira's operation history. The caller stores activity and usage separately in two compressed entries per peer in its own personal plugin storage. The reader also accepts unexpired 0.1.0 combined entries. No other machine is written to. User display preferences and optional subscription prices also use personal storage. There are no third-party analytics, remote fonts or paid model calls.
- The visible page checks activity roughly every 15 seconds. Account limits and 30-day totals have a separate five-minute cadence. Permission checks apply to both. A temporary failure retains only unexpired data with the original sample time. At 90 seconds a remote activity highlight expires. At 60 minutes the corresponding detail is hidden. Missing prices or spaces are excluded from totals.
- Windows and macOS both require a network caller that Mira recognizes. A peer may be online with no details until a permitted foreground sync. Explicit denial hides the data. The plugin installs no startup entry and runs no independent scheduler. The optional sync command reads both summaries once. The watch command checks activity and usage while the user keeps it running in the foreground.

## Verify

1. Approve local execution and local service access on a Mira desktop host. Open Orbit from Apps as owner. A missing grant, unknown request or absent challenge must yield no private details.
2. Compare device, bot and quota counts with the authorized host. Test a missing remote snapshot and inspect its sample time and sync explanation. Check that an idle bot does not appear as running or gain an inferred assignment.
3. Delay a usage response through the next activity tick. Activity should appear and update independently. Check both times in the sync panel. Disconnect a device or revoke its permission while a request is running. Late responses must remain hidden.
4. Open usage details. Toggle the scope, edit individual USD monthly amounts, reload and clear one. Estimates do not imply a charge. The playground supports one through five assistants per page.
5. Close any foreground watch and disable the plugin to stop it. A failed public build can be delisted by removing the repository topic. No schema migration is required.

## Rebuild

Run `node build.mjs` in a source checkout with Node.js and Go available. The script extracts the six public PNGs from listing.html, tests the service and builds both executables. Keep the executable bit on pro.mira/orbit when tagging. Install only a complete tagged snapshot through the catalog.

The source branch splits the approved MP3 into seven text files under music to fit the upload limit. The build verifies the SHA-256 digest before embedding the recording. The release tag contains the inline audio once, with no extra audio files. Rebuilding the release verifies that embedded copy directly.

The page in pro.mira/ui/orbit.html is readable HTML, CSS and JavaScript with inline local media. No JS build or npm install is needed. Build the service with Go 1.23 or newer from the repository root. Only the standard library is used.

```sh
go test ./service
go vet ./service
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags '-s -w' -o pro.mira/orbit.exe ./service
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -buildvcs=false -trimpath -ldflags '-s -w' -o pro.mira/orbit ./service
chmod +x pro.mira/orbit
```

## 已知问题和审核建议

Windows 和 Mac 都可能因 Mira 未识别组网调用身份而仅显示设备在线。已修复 Windows 查询跨命令行环境时的参数兼容问题。请分别核对活动与近 30 天用量的采样时间、覆盖设备数及授权提示。当前版本不提供开机自启或关闭页面后的常驻同步。演示图采用虚构数据。
