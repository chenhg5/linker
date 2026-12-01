# Linker

An agent-friendly proxy client for macOS and Windows, in the spirit of Surge, built on the [sing-box](https://sing-box.sagernet.org/) core.

> 一个对 agent 友好的代理客户端（类 Surge），基于 sing-box 内核，支持 macOS 与 Windows。CLI 与本地 API 让 Claude Code、Codex 等 agent 可以直接查看、测速、切换线路和修改规则。

**Status: v0.1.0, the first release (engine, CLI, macOS app).** See [CHANGELOG.md](CHANGELOG.md) and [docs/research-architecture.md](docs/research-architecture.md).

## Download

Get the latest from [Releases](https://github.com/chenhg5/linker/releases):

- **macOS app:** `Linker_<version>_macos.dmg` runs on Apple silicon and Intel Macs: open it and drag Linker to Applications. The same app comes zipped as `Linker_<version>_macos_universal.zip`, and per chip as `_macos_arm64.zip` (Apple silicon) and `_macos_amd64.zip` (Intel). Releases built without the Developer ID secrets are signed ad hoc: the first time, right-click Linker.app and choose Open (or run `xattr -dr com.apple.quarantine /Applications/Linker.app`).
- **Windows app:** `Linker_<version>_windows_amd64.exe` (most PCs) or `_windows_arm64.exe` (ARM laptops). It needs the WebView2 runtime, which Windows 10 and 11 include. It is not code-signed yet, so SmartScreen may ask you to confirm ("More info" > "Run anyway").
- **Command line (macOS, Windows, Linux):** `linker_<version>_<os>_<arch>` archives; checksums in `SHA256SUMS`.

Maintainers publish a release by adding its section to `CHANGELOG.md` and pushing a tag such as `v0.1.0`; `.github/workflows/release.yml` builds and publishes everything. The Mac packages come from `scripts/mac-package.sh` (runs on any Mac too); with the repository secrets `MAC_CERT_P12_BASE64`, `MAC_CERT_PASSWORD`, `NOTARY_APPLE_ID`, `NOTARY_PASSWORD` (and optionally `NOTARY_TEAM_ID`) they are signed with a Developer ID and notarized.

## Desktop app (macOS)

```bash
make app                          # bin/Linker.app (needs macOS + Xcode command line tools)
ditto bin/Linker.app /Applications/Linker.app
```

`make preview-app` builds **Linker Preview** for testing: its own name, bundle id, data directory (`linker-preview`), API port 9098, CLI link `linker-preview` and login item, so it runs beside the official app without touching it.

The app *is* the daemon: it runs linkerd in-process, shows the UI (Overview, Policies, Rules, Subscriptions, Agents, Profile), puts an icon in the menu bar (on/off, system proxy, mode) and links the bundled `linker` CLI into `~/.local/bin`, so agents drive the same instance. Closing the window keeps it running; quit from the menu bar. Builds are signed ad hoc; set `LINKER_SIGN_IDENTITY` to a Developer ID to sign for distribution. CI builds the app on every push to `main` (artifact `Linker-macos-arm64`).

UI development: `cd web && npm install`, run `linker daemon run`, then `LINKER_TOKEN=<token from daemon.json> npm run dev`; `make web` rebuilds the embedded UI.

## What works today

- **Protocols:** VLESS (incl. REALITY / Vision), VMess, Shadowsocks (incl. 2022, obfs/v2ray-plugin), Trojan, Hysteria2, TUIC, SOCKS5, HTTP(S); WebSocket, gRPC, HTTP/2 and HTTPUpgrade transports; uTLS fingerprints.
- **Import:** share links, base64 subscription lists, Clash/mihomo YAML subscriptions, and whole Clash configs (proxies, groups and rules converted, with a report of anything dropped).
- **Profile:** one readable YAML file with Surge/Clash-style rules: `DOMAIN`, `DOMAIN-SUFFIX`, `DOMAIN-KEYWORD`, `DOMAIN-REGEX`, `IP-CIDR`, `SRC-IP-CIDR`, `GEOIP`, `GEOSITE`, `PROCESS-NAME`, `PROCESS-PATH`, `DST-PORT`, `NETWORK`, `RULE-SET`, `IN-USER` (per-browser routing), `MATCH`. See [docs/profile.md](docs/profile.md).
- **Sites and rule subscriptions:** route kinds of sites (AI tools, Google, video and music, social, Telegram, GitHub, Microsoft, Apple, Steam, ads, mainland sites) or single sites through a country, the fastest node, one node, direct or block, from the app's Sites page or `linker site route`. Subscribe to rule lists in Surge, Clash rule-provider or sing-box format (`linker rulelist add`); Linker converts them and updates them daily. Clash imports bring their rule-providers along.
- **Policy groups:** `select` (switch live, remembered across restarts), `url-test` (automatic fastest), `fallback` (approximated by url-test for now).
- **Modes:** rule, global, direct.
- **Enhanced mode (macOS):** a virtual network interface (TUN) takes every app's traffic, including games, command-line tools and Docker that ignore the system proxy, so per-app routing covers them too. A small privileged helper runs the core; the app installs it the first time (one administrator password prompt). See [docs/enhanced-mode.md](docs/enhanced-mode.md).
- **System proxy** on macOS (`networksetup`) and Windows (WinINet registry), restored when the core stops.
- **Agent interface:** `linker` CLI with JSON output, structured errors, distinct exit codes, `--dry-run`, optimistic locking on profile edits, and `linker route explain` to answer "which rule and node will this request use?". The same operations are on a local HTTP API ([docs/api.md](docs/api.md)).

## Quick start

```bash
make build                       # bin/linker (Go 1.26+)
bin/linker daemon run &          # linkerd: profile, core, API
bin/linker node import --text "vless://...#US"
bin/linker sub add --name airport --url "https://..." --group Proxy
bin/linker core start --system-proxy
bin/linker node test --group Proxy
bin/linker group select --group Proxy --member "US"
bin/linker rule add --rule "PROCESS-NAME,Cursor,Proxy"
bin/linker route explain --host api.openai.com --process Cursor
```

Data lives in `~/Library/Application Support/linker` (macOS), `%AppData%\linker` (Windows) or `~/.config/linker`; set `LINKER_HOME` or `--home` to override.

## Browser Profile Launcher (prototype)

The optional [MV3 browser extension](browser-extension/README.md) pins an independent Dia / Chromium profile to one Linker node and provides a website launcher with a fail-closed preflight. It checks exact routing, repeated target connectivity, latency/jitter, exit country and the real browser exit before opening a tab. An optional ongoing guardian blocks new requests and closes protected launcher tabs when later checks fail. This is a macOS prototype with a restricted native messaging bridge and detection windows, not a zero-leak firewall. See its README for scope, installation and validation limits.

## For agents

- **MCP:** `claude mcp add linker -- linker mcp` gives Claude Code (or any MCP client) tools for status, traffic, connections, site checks, apps, groups, nodes, rules, explain_route, test_latency, locate_nodes, select_node, set_mode, add/remove_rule, import_nodes, start/stop, close_connections. Tools are annotated read-only or destructive, and errors carry a suggestion.
- **Where nodes really exit:** `linker node locate` (MCP `locate_nodes`, `GET /v1/regions`) checks each node's exit IP and reports country and city, so a node named "LA-03" that exits in Taiwan shows as Taiwan.
- **Live data:** `linker traffic show` (speed, totals) and `linker conn list` (host, app, rule, route per connection).

- Run `linker schema` to get every command, flag and exit code as JSON.
- Output is JSON whenever stdout is not a terminal; errors go to stderr as `{"error", "message", "suggestion", "retryable"}`.
- Exit codes: 0 ok, 1 internal, 2 usage, 3 not found, 4 auth, 5 invalid/conflict, 6 daemon or core unavailable, 7 unsupported, 10 dry-run ok.
- Change safely: every state-changing command takes `--dry-run`; `linker profile set --revision <rev>` fails if someone else edited the profile first.

## License

GPL-3.0-or-later. Linker embeds sing-box (GPL-3.0-or-later). Linker is an independent project and is not affiliated with or endorsed by sing-box.
