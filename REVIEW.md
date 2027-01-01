# Review notes · 0.1.0

## Installation

One repository snapshot ships the unminified self-contained page, five demo images, the Go sources and both executables. The service command is the extensionless path under pro.mira. Windows resolves orbit.exe (x64). The macOS target is the executable orbit (Apple Silicon). The service has no daemon installer or external listeners. Only the owner can complete the local viewer challenge. A catalog install uses its own plugin storage, independently of a sideload.

## Data flow

- A single bundled MP3 is embedded in the app HTML. Playback is opt-in and loops locally. The volume preference is stored in the current viewer's personal plugin storage. The package contains no user preference values, account snapshots or device records. Test play, pause, mute and volume, then reload and check that playback waits for user interaction.

- The host launches the local service on demand through .mcp.json and reclaims it when idle. Running this executable is necessary to call the installed Mira CLI and project local device, routing and usage records to the page. The service only offers list_devices, list_bots and read_quotas. There is no user-supplied command, arbitrary file path or remote-control tool in the UI.
- The service identifies the unique Mira instance by the local port filename and invokes the local CLI. The page creates a short-lived random challenge in the viewer's private plugin storage. The service checks it and the host owner before serving data. Device identifiers in the page are hashed.
- For attribution it reads the tail of the local outbound network operations log (up to 4 MiB). For explicitly traced operations it can inspect the originating session's tool receipts (up to 16 MiB) to match task IDs. It does not deliver chat text, command lines, account secrets or full paths to the page. The app uses assistant names, model and agent identifiers, session metadata, folder display names and estimates.
- Remote queries are restricted to online, attached, owner-authorized nodes in Mira. They use fixed PowerShell or shell and jq queries through Mira's spaces command. These queries are visible in Mira's operation history. A successful refresh stores one compressed snapshot per peer in personal plugin storage. User display preferences and optional subscription prices also use personal storage. There are no third-party analytics, remote fonts or paid model calls.
- A service caller may lack a valid Mira network identity. An online device can then have no details, especially on macOS. A permitted foreground sync can populate snapshots. Even a foreground attempt can fail for one peer. Successful samples are kept separately. A stale peer cannot show activity after 90 seconds. At 60 minutes its data stops being shown. A missing price or space must not be interpreted as a zero bill.

## Verify

1. Approve local execution and local service access on a Mira desktop host. Open Orbit from Apps as owner. A missing grant, unknown request or absent challenge must yield no private details.
2. Compare device, bot and quota counts with the authorized host. Test a missing remote snapshot and inspect its sample time and sync explanation. Check that an idle bot does not appear as running or gain an inferred assignment.
3. Open usage details. Toggle the scope, edit individual USD monthly amounts, reload and clear one. Estimates do not imply a charge. The playground supports one through five assistants per page.
4. Close any foreground watch and disable the plugin to stop it. A failed public build can be delisted by removing the repository topic. No schema migration is required.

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

Mac 端能正常显示本机数据。仅打开页面，可能只能看到组网设备在线。前台同步也可能出现一台更新、另一台无数据的情况。已修正 Windows 端 PowerShell 版本差异引起的额度查询失败，单台暂时失败时保留其他结果。尚未保证所有设备持续自动更新。请核对每台采样时间、已覆盖空间数、实际派发证据和权限提示。演示图为虚构数据。
