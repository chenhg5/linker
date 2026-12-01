# Changelog

## v0.1.0

The first release of Linker: an agent-friendly proxy client for macOS (and a CLI for macOS, Windows and Linux), built on the sing-box core.

**Downloads.** `Linker_v0.1.0_macos_arm64.zip` is the desktop app for Apple Silicon Macs. It is signed ad hoc, not notarized: the first time, right-click Linker.app and choose Open (or run `xattr -dr com.apple.quarantine /Applications/Linker.app`). The `linker_v0.1.0_<os>_<arch>` archives hold the command-line tool alone. `SHA256SUMS` lists checksums.

- **Desktop app (macOS):** a Home page with live traffic, the network in use and a network check; Locations grouped by country or subscription, sorted by speed, with nicknames and each line's real exit IP; per-app routing; light and dark themes with a choice of soft accent colours; Chinese and English; menu bar icon with live speed; starts at login if you want.
- **Where lines really exit:** Linker measures each line's exit IP (country and city) instead of trusting its name.
- **Per-app routing:** each app can follow the home page, take the fastest line, leave from one country, use one specific line, or go direct; this covers every process of an app (for example ChatGPT Helper).
- **Fastest means fastest:** automatic groups pick by real download speed among the quickest lines, not by latency alone, and re-check hourly.
- **Network check:** tells whether slowness comes from your own Wi-Fi or mobile network or from the line.
- **Route changes take effect at once:** switching lines moves open connections too, so long-lived connections do not stay on the old line.
- **Subscriptions and imports:** share links, base64 lists, Clash/mihomo YAML subscriptions and whole Clash configs; VLESS (REALITY/Vision), VMess, Shadowsocks, Trojan, Hysteria2, TUIC, SOCKS5 and HTTP(S).
- **System proxy** on macOS and Windows, restored when Linker stops and turned back on when it starts again.
- **For agents:** the `linker` CLI (JSON output, structured errors, `--dry-run`), a local HTTP API, an MCP server (`linker mcp`) and an installable skill (`linker skill install`).

**中文**

Linker 的第一个版本：一个对 agent 友好的代理客户端，基于 sing-box 内核。桌面 App 支持 macOS，命令行工具支持 macOS、Windows 和 Linux。

**下载。** `Linker_v0.1.0_macos_arm64.zip` 是 Apple 芯片 Mac 的桌面 App。它是 ad hoc 签名，没有经过 Apple 公证：第一次打开时请右键点 Linker.app 选「打开」（或运行 `xattr -dr com.apple.quarantine /Applications/Linker.app`）。`linker_v0.1.0_<系统>_<架构>` 压缩包里只有命令行工具。`SHA256SUMS` 是校验和。

- **桌面 App（macOS）：** 首页显示实时流量、正在用的线路和网络体检；线路页可按地区或订阅分组、按速度排序，能起昵称，并显示每条线路的实际出口 IP；按应用分流；深浅色和多种低饱和主题色；中英文；菜单栏图标显示实时速度；可开机自动打开。
- **按实际出口识别地区：** Linker 实测每条线路的出口 IP（国家和城市），不靠线路名字猜。
- **按应用分流：** 每个 App 可以跟首页、自动最快、固定某个地区、固定某条线路或直连；规则覆盖 App 的所有进程（比如 ChatGPT Helper）。
- **「自动最快」按真实速度选：** 在延迟最低的几条线路里按实际下载速度挑最快的，每小时重新测一次。
- **网络体检：** 告诉你变慢是自己的 Wi-Fi/移动网络不稳，还是线路不稳。
- **切换立即生效：** 切换线路时，已经打开的连接也会一起迁移，长连接不会留在旧线路上。
- **订阅和导入：** 分享链接、base64 列表、Clash/mihomo 订阅和完整的 Clash 配置；支持 VLESS（REALITY/Vision）、VMess、Shadowsocks、Trojan、Hysteria2、TUIC、SOCKS5、HTTP(S)。
- **系统代理：** 支持 macOS 和 Windows；Linker 停止时恢复原设置，再启动时自动重新接管。
- **给 agent 用：** `linker` 命令行（JSON 输出、结构化错误、`--dry-run`）、本地 HTTP API、MCP 服务（`linker mcp`）和可安装的 skill（`linker skill install`）。
