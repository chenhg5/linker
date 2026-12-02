# Linker for Android: research and plan (LNK-61, phase 0)

Status: proposal, 2026-12-02. Nothing here is built yet. Development starts once the plan is approved.

Android ships in step with iOS ([ios-plan.md](ios-plan.md), LNK-58). Both apps share one Go package, `mobile/linkerkit`. Only the system glue (VpnService here, Packet Tunnel there) and the native UI differ. This document covers what is different on Android and assumes the iOS plan for everything else.

## 1. How other Android clients do it

I read the manifests and the VPN service code of the four clients most people use (main branches, December 2026).

| | sing-box for Android (SFA) | Clash Meta for Android (CMFA) | v2rayNG | FlClash |
|---|---|---|---|---|
| Core | sing-box `libbox` (gomobile aar) | mihomo (Go, cgo `.so`, JNI) | Xray (`libv2ray.aar`, gomobile) | mihomo (Go, FFI) |
| UI | Kotlin, Views moving to Compose | Kotlin, Views | Kotlin, Views | Flutter |
| VPN process | the app's own process | separate `:background` process | separate `:daemon` process | not checked in detail |
| UI ↔ core | libbox command server on a unix socket (gRPC since 1.13), even in one process | Binder across processes | Broadcasts | Flutter channels to Kotlin |
| Foreground service type | `systemExempted` (a VPN app may use it) | `specialUse` | `specialUse` | `specialUse` |
| Quick Settings tile | yes, `TOGGLEABLE_TILE` | yes | yes | yes |
| Boot start | `BOOT_COMPLETED`, `MY_PACKAGE_REPLACED` receiver | `BOOT_COMPLETED` | `BOOT_COMPLETED`, `LOCKED_BOOT_COMPLETED` | none (the tile and Always-on VPN cover it) |
| Always-on VPN | supported (starts from the saved profile when the system asks) | supported | `SUPPORTS_ALWAYS_ON` meta-data | supported |
| Per-app | `include_package` / `exclude_package` in the tun inbound → `Builder.addAllowedApplication` / `addDisallowedApplication`; `package_name` route rules | an "Access control" page: allow list or deny list | "Per-app proxy": allow list or deny list, bypass mode | allow list or deny list, by app category |

What they all do the same way:

1. **Getting the tun fd.** The core asks the platform to open the interface. In libbox this is `PlatformInterface.OpenTun(options)`. Kotlin builds a `VpnService.Builder`: addresses, routes (`addRoute`, and `excludeRoute` on Android 13+), DNS, MTU, allowed and disallowed apps, `setMetered(false)`, and optionally `setHttpProxy` and `allowBypass`. It calls `establish()` and gives the fd to Go. The Go side reads the interface name with `ioctl(TUNGETIFF)` (`libbox/tun_name_linux.go`), dups the fd and hands it to sing-tun.
2. **No loops.** Every socket the core opens to reach a server is passed to `VpnService.protect(fd)` before connect. In libbox: `UsePlatformAutoDetectInterfaceControl() = true`, and `AutoDetectInterfaceControl(fd)` calls `protect`. Without this the core's own traffic goes back into the tunnel. iOS does not need this; Android does.
3. **Network changes.** `ConnectivityManager.registerBestMatchingNetworkCallback` (Android 12+) or `registerDefaultNetworkCallback` reports the default network. Go then binds outbound sockets to it, and `Builder.setUnderlyingNetworks` tells the system which network the VPN rides on, so metering and "no internet" signals stay right. Since Android 11, apps may not read netlink, so the interface list comes from `ConnectivityManager` (`UsePlatformNetworkInterfaces() = true` in libbox), not from Go's `net.Interfaces`.
4. **App attribution.** `ConnectivityManager.getConnectionOwnerUid` (Android 10+, VPN apps only) maps a connection to a uid. `PackageManager.getPackagesForUid` maps the uid to package names. This is what makes `package_name` rules and the Requests page's app column work.
5. **Local DNS.** The core's own lookups for "system DNS" go through `DnsResolver` on the underlying network (libbox `LocalDNSTransport`). Go's pure resolver finds no `/etc/resolv.conf` on Android, and lookups through the tunnel would loop.
6. **Foreground service.** The VpnService is promoted with `startForeground` and an ongoing notification. Android 14+ requires a `foregroundServiceType`, and `systemExempted` is allowed for VPN apps. The notification shows state, current speed and a Stop action. Android 13+ needs `POST_NOTIFICATIONS` at runtime; the VPN works without it, but the notification is hidden.
7. **Consent.** `VpnService.prepare(context)` returns an Intent the first time. The app launches it, the system shows its VPN dialog, and the VPN starts after `RESULT_OK`. A tile or a boot receiver cannot show that dialog, so they open the app when consent is missing.

Sources: github.com/SagerNet/sing-box-for-android (`AndroidManifest.xml`, `bg/VPNService.kt`, `bg/PlatformInterfaceWrapper.kt`, `bg/BoxService.kt`, `bg/DefaultNetworkMonitor.kt`, `bg/LocalResolver.kt`), sing-box 1.14.6 `experimental/libbox` (`platform.go`, `service.go`, `dns.go`, `tun_name_linux.go`), github.com/MetaCubeX/ClashMetaForAndroid (`service/src/main/AndroidManifest.xml`), github.com/2dust/v2rayNG (`AndroidManifest.xml`), github.com/chen08209/FlClash (`android/app/src/main/AndroidManifest.xml`), and the Android `VpnService` reference.

## 2. What is shared with iOS

Everything that `mobile/linkerkit` gives iOS, Android uses unchanged:

- **`Manager`**: the daemon (`daemon.Service`) in the app process, its HTTP API served in memory through `Manager.Call(method, path, body)`. `internal/api` and `docs/api.md` are the Kotlin contract, as they are the Swift one.
- **`vpnCore`**: the daemon's core is a `remote.Client` on a unix socket. Starting writes `tunnel.json` (mode 0600) and asks the host to start the VPN; `Select` bakes the choice into `tunnel.json`.
- **`Tunnel`**: `StartTunnel(dir, platform)` runs `core/singbox` with a platform interface and serves `remote.Handler` on `l.sock`.
- **The compiler's mobile output**: only a `tun` inbound, no local proxy ports, no `TUNDNS`, no Clash API.
- **The daemon's mobile switch**: no system proxy, no Linker Helper, no updates, no migration and no `exec`. I checked that `mobile/...`, `internal/daemon`, `internal/compile` and `internal/core/...` on the `claude/ios-linkerkit` branch already build for `GOOS=android GOARCH=arm64` with the iOS tags. On Android, `_linux.go` files are compiled too, so the switch must also cover `sysproxy_linux.go`, `netinfo/current.go`, `update/install_linux.go` and `helper/install_linux.go`, the Linux files that run commands. The iOS switch already bypasses those paths at run time.

### What Android adds to linkerkit

The Android-only parts are small and sit beside the iOS ones:

```
mobile/linkerkit/
  platform.go            shared adapter to sing-box's adapter.PlatformInterface
  platform_android.go    Android hooks: protect, connection owner, interface list, local DNS
  tun_darwin.go          utun name (iOS)
  tun_linux.go           TUNGETIFF name, dup (Android; also builds for Linux tests)
```

The `Platform` interface the native side implements stays the same for both. Android needs a few more methods, which I proposed to cloud-667gaqsv as an **optional interface** that Go detects with a type assertion, so the iOS side does not change:

```go
// AndroidPlatform is what an Android VpnService adds to Platform.
type AndroidPlatform interface {
    Platform
    // Protect is VpnService.protect: the socket bypasses the tunnel.
    Protect(fd int32) error
    // ConnectionOwnerJSON finds the app behind a connection:
    // {"uid": 10123, "packages": ["org.telegram.messenger"]}.
    ConnectionOwnerJSON(proto int32, src string, srcPort int32, dst string, dstPort int32) (string, error)
    // InterfacesJSON lists networks (ConnectivityManager), since apps may not read netlink.
    InterfacesJSON() (string, error)
    // LookupJSON resolves a name with DnsResolver on the underlying network.
    LookupJSON(network, name string) (string, error)
}
```

`TunOptions` (OpenTun's JSON) gains `include_package`, `exclude_package` and an optional `http_proxy` with host, port and bypass list. On iOS these stay empty; iOS already refuses per-package options.

Naming: `compile.Options.Platform` and `daemon.Config.Platform` take `"ios"` or `"android"`. Checks that apply to both (no proxy ports, no helper, no exec) become `mobile()` rather than `ios()`. Only the real differences stay per platform:

- process rules
- protect
- DNS
- the 50 MiB memory limit, which Android does not have

## 3. Architecture

```
┌──────────────────── Linker app process (Kotlin, Compose) ─────────────────────┐
│ UI (Compose) ─ ViewModels ─ LinkerApi.kt (typed client for internal/api)      │
│                     │ Linkerkit.Manager.call(method, path, body)  in process  │
│ linkerkit.aar ── mobile/linkerkit: Manager = daemon.Service + in-memory HTTP  │
│                   Core = vpnCore (remote.Client) ──────────┐                  │
│ LinkerHost.kt: startVPN()/stopVPN() → startForegroundService(LinkerVpnService)│
│ QS tile, boot receiver, notification actions → same LinkerHost               │
└────────────────────────────────────────────────────────────┼──────────────────┘
        filesDir: linker/ (profile, subscriptions, rule sets)  │ unix socket filesDir/l.sock
                  tunnel.json (0600), cache.db                 │ (internal/core/remote)
┌───────────── LinkerVpnService (:vpn process, foreground) ────┼──────────────────┐
│ LinkerVpnService.kt: Builder → establish() → fd; protect(); network callback;  │
│   connection owner; notification with speed and Stop; onRevoke                │
│ linkerkit.aar (same) ── Tunnel: core/singbox + remote.Handler on l.sock        │
│   starts from tunnel.json: works for Always-on, boot and the tile without UI   │
└───────────────────────────────────────────────────────────────────────────────┘
```

### Two processes, like iOS

I recommend running the VpnService in its own process (`android:process=":vpn"`), as CMFA and v2rayNG do.

- **The same split as iOS and the desktop.** The daemon drives a core in another process through `core/remote`. It is the same code path as the iOS Packet Tunnel and the desktop's Linker Helper, and it is already tested. A single-process Android would be a third configuration to keep working.
- **The VPN survives the UI.** When Android kills the UI process for memory, or a Compose or daemon bug crashes it, the tunnel keeps running. When the VPN process dies, the UI can show why and restart it.
- **Lean VPN process.** The VPN process runs only sing-box: no subscription parsing, no rule set conversion, no request history. Its memory stays small on cheap phones.
- **Starts without the UI.** Always-on VPN, boot and the tile start the service directly. It reads `tunnel.json`, as the iOS extension does.

The cost is one JVM and one Go runtime per process, about 20–30 MB more RSS. That is acceptable on Android, which has no hard 50 MiB limit for VPN services. If measurements say otherwise, the same code also runs in one process: point `vpnCore` at a `Tunnel` in the same process. That is a switch, not a rewrite.

### Communication

| What | How |
|---|---|
| UI → daemon | `Manager.call` in process: the daemon's HTTP handler on an in-memory request. No port, so other apps cannot reach it (Android apps can connect to any localhost port, so a port would need a token) |
| Daemon → VPN process | `core/remote` over `filesDir/l.sock`: start (reload), select, URL test, totals, connections, close, DNS query, fetch. `filesDir` is private to the app, and the socket is mode 0600. Path length is no problem (`/data/user/0/<pkg>/files/l.sock`) |
| Start and stop the VPN | `vpnCore.Start` writes `tunnel.json` and calls `Host.startVPN()`. Kotlin runs `VpnService.prepare` (asking the activity for consent if needed) and then `startForegroundService(Intent(ACTION_START))`. Stop is an Intent `ACTION_STOP`, or the notification action |
| VPN → UI events | revoked by another VPN, start failure, consent missing: a broadcast restricted to this app's package. The UI otherwise polls `/v1/status` and `/v1/traffic` at 1 s on Home and Requests while visible, as on iOS |

### Android-specific behaviour

**Per-app VPN (Android only)**
- Profile: `android.apps: {mode: off | include | exclude, packages: [...]}`. It compiles into the tun inbound's `include_package` or `exclude_package`, and Kotlin turns those into `addAllowedApplication` and `addDisallowedApplication`.
- Linker's own package is always left out of the tunnel, as SFA does.
- This is "which apps use the VPN at all". Apps outside the VPN never reach the core.

**Per-app routes (shared with desktop)**
- The desktop's Apps page and `POST /v1/apps/route` write `PROCESS-NAME` rules. On Android the compiler maps a value that looks like a package name to `package_name`, and anything else to `process_name`.
- The connection owner finder fills in the package name. `GET /v1/apps` then lists Android apps with their labels and icons; Kotlin supplies the icons through `PackageManager`.

**DNS**
- The core's "system" resolver is `LookupJSON` (`DnsResolver` on the underlying network).
- DNS inside the tunnel is hijacked as on the desktop.
- `Builder.addDnsServer` points at the tun address.

**Process rules**
- Unlike iOS, these are not dropped: `find_process` stays on.

**HTTP proxy hint**
- `Builder.setHttpProxy` (Android 10+) is offered as an advanced switch. Some apps that ignore VPN routes still honour it.

**Always-on and lockdown**
- `SUPPORTS_ALWAYS_ON` is declared. The service starts from `tunnel.json` when the system brings it up.
- The Settings page links to the system's VPN settings for "Always-on" and "Block connections without VPN".

**Boot**
- A `BOOT_COMPLETED` and `MY_PACKAGE_REPLACED` receiver restarts the VPN if it was on and the user enabled "Start on boot". Always-on VPN is the recommended way.
- `tunnel.json` lives in credential-encrypted storage, so the tunnel can start only after the first unlock. Same as iOS.

**Quick Settings tile**
- `TileService` with `TOGGLEABLE_TILE`. It shows on or off and the current line, and a tap toggles the VPN.
- When consent is missing, it opens the app.

**Notification**
- An ongoing notification shows: connected · line · ↑/↓ speed, with Stop and Switch mode actions.
- Speed updates every 2 s only while the screen is on.

**Battery**
- An optional prompt for `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS`, for vendors that kill foreground services (Xiaomi, Huawei, Oppo).
- The "start the VPN" help page explains the per-vendor settings.

## 4. Scope

### v0.1: aligned with iOS v0.1

These are the same as iOS v0.1 (§4 there):

1. **Onboarding and import**: a subscription URL, a share link, a QR code (CameraX + ML Kit, or ZXing for F-Droid), the clipboard, a file (Storage Access Framework), and `linker://` links.
2. **Connect switch**, with the system consent dialog the first time.
3. **Mode**: Rule / Global / Direct.
4. **Lines**: pick one, or "Auto (fastest)"; latency test; all policy groups under Advanced.
5. **Subscriptions**: update now and on a schedule (WorkManager); usage and expiry.
6. **Requests**: active and recent connections with the app (package label and icon), rule and policy chain; close; "Add rule for this host".
7. **Rules**: read-only, plus the rules added from Requests.
8. **Settings**: language, latency test URL, log level, export diagnostics, about and licenses.

Android adds:

9. **Per-app VPN**: an allow list or a deny list, with app search and a "show system apps" toggle.
10. **Quick Settings tile.**
11. **Ongoing notification** with speed and Stop.
12. **Always-on VPN** support and **start on boot**.

### v0.2

- Per-app routes: the desktop's Apps page, where an app goes to Direct, a node or a country.
- Home-screen widget.
- App shortcuts: Connect, Disconnect, Toggle.
- Modules on/off.
- Rule editing.
- Data usage.
- HTTP proxy hint.
- Network policies on Wi-Fi SSID. Reading the SSID needs location permission on Android, so this is opt-in.

### v0.3 and later

- Same as iOS: profile sync and pairing with the desktop, and remote control of a desktop Linker.
- Tablet and foldable layouts.
- Android TV (sing-box and v2rayNG ship one; it needs a D-pad UI).

### Not planned

- Root and iptables modes.
- Running a LAN gateway from the phone.
- MitM.

## 5. UI

The UI keeps the desktop's design and words.

**Tabs.** The same four tabs as iOS: **首页 Home · 线路 Lines · 请求 Requests · 设置 Settings**. On Android they sit in a Material 3 bottom `NavigationBar`. Per-app VPN, Subscriptions, Rules and Profile are under Settings, as on iOS.

**Words**
- They come from `docs/terminology.md` and `web/src/i18n.tsx`: 线路 / 节点 / 策略组 / 规则 / 订阅 / 配置文件 / 应用; 规则 / 全局 / 直连; 已连接 / 连接.
- Three languages, like the desktop: `values/strings.xml` (en), `values-zh-rCN`, `values-zh-rTW`.
- A small script generates the Android string resources from `i18n.tsx` keys we pick, so the wording cannot drift. Android-only strings live beside them.

**Beginner/advanced split.** It follows `web/src/simple.ts`: the main select group is "the line", and the rest sits under Advanced.

**Colours.** The desktop's latency colours (green, yellow, red) and the desktop's accent. On Android 12+, dynamic colour is off by default to keep the brand look; it can be a setting later.

**Layout.** Compose with Material 3, single activity, Navigation Compose, and edge-to-edge.

The iOS and Android screens show the same things in the same order, so a person switching phones finds everything in the same place.

## 6. Code layout, build and release

```
mobile/linkerkit/           shared Go (with iOS); + platform_android.go, tun_linux.go
internal/compile            + Platform "android": tun inbound with include/exclude_package, package_name rules
internal/daemon             mobile switch shared with iOS (Platform "android")
android/
  settings.gradle.kts, build.gradle.kts, gradle/libs.versions.toml, gradlew
  app/                      Compose UI, LinkerVpnService, TileService, BootReceiver, LinkerHost
  app/libs/linkerkit.aar    built by make android-aar (git-ignored)
  scripts/strings-from-i18n.mjs
Makefile                    android-aar, android-apk (debug), android-release
scripts/android-aar.sh      gomobile bind -target android/arm64,android/amd64 -androidapi 24 -tags "$(ANDROID_TAGS)"
```

### Versions and build

**Android versions**
- `minSdk 26` (Android 8.0). It has notification channels. Older phones are a small share in 2026.
- `targetSdk` and `compileSdk` 35 (Android 15).

**ABIs**
- `arm64-v8a` for phones and `x86_64` for emulators and CI.
- `armeabi-v7a` only if users ask; it adds about 30 MB to a universal APK.
- Release APKs are split per ABI, plus one universal APK.

**Go**
- Upstream gomobile, pinned in the same `go.mod` tools entry iOS uses.
- `ANDROID_TAGS` = the iOS tags without `with_low_memory`, plus `with_clash_api` if we use it in the VPN process (not planned).
- The Go side is about 25–35 MB per ABI in the aar.

**Toolchain**
- JDK 17, Android Gradle Plugin 8.x, Kotlin 2.x, the Compose BOM.
- NDK r27 (gomobile needs the NDK for cgo).
- Everything runs on Linux: this container can download the SDK, but it has no KVM, so it builds and runs unit tests but runs no emulator.

### CI: a new `android` job on `ubuntu-latest`

1. `setup-java`, `android-actions/setup-android`, then install the NDK.
2. Cache Gradle and Go.
3. `make android-aar`.
4. `./gradlew assembleDebug lint testDebugUnitTest`.
5. An emulator smoke test with `reactivecircus/android-emulator-runner`: API 34, x86_64, using the runner's KVM.
   - Install the debug APK.
   - Pre-grant VPN consent with `appops set <pkg> ACTIVATE_VPN allow`.
   - Start the VPN from an Intent with a test profile that points at a local SOCKS server inside the emulator.
   - `curl` through the tunnel.
6. Go tests for the Android compile target and the `mobile/linkerkit` Linux parts run in the existing matrix.
7. The debug APK is uploaded as a workflow artifact, so a person can install a build from any PR.

### Release

Proposal: **GitHub Release APKs first**, signed with our own key, in the same release as the desktop builds.
- Release files: `Linker-<version>-android-arm64-v8a.apk`, `...-x86_64.apk` and `...-universal.apk`.
- Users in mainland China, the main audience, cannot use Google Play anyway.
- An in-app update check can reuse `internal/update` against GitHub Releases, as the desktop does. It opens the download in the browser; Linker installs nothing itself.

Google Play later, if wanted. It needs:
- a Play Console account (US$25 once);
- the VpnService declaration form;
- a privacy policy URL;
- the "Data safety" form;
- for a new personal account, the 12-tester, 14-day closed test.

F-Droid is possible later: everything is GPL, but it needs a build without Google Play services (no ML Kit).

### What the owner must provide or decide

1. **Signing key.**
   - Who makes the release keystore: I can generate one, and the owner keeps the only copy outside the repository.
   - Four repository secrets: `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`.
   - Losing the key means users must uninstall to update. With Play App Signing, Google holds the app key.
2. **Application ID.** `dev.linker.android`, in line with `dev.linker.app` and `dev.linker.ios`. It cannot change after the first public release.
3. **Distribution.** GitHub Releases only for v0.1 (my recommendation), or Google Play as well. If Play: who owns the Play Console account (a personal or an organization account), and the privacy policy.
4. **A test phone.**
   - An Android phone with Android 10 or later, USB debugging on, and ideally one common Chinese-vendor ROM (Xiaomi HyperOS, ColorOS or HarmonyOS 4 with Android compatibility), because they handle background services in their own ways.
   - The myco node `laptop-3tr6gdmh-android-codex` ("Android 客户端") is on the Windows laptop. If a phone is plugged into that laptop, or an emulator with hardware acceleration runs there, it can do the device runs. Otherwise the owner installs CI APKs by hand.

### Device test flow

1. CI builds a debug APK for every push to `claude/android-*`. It is a workflow artifact, and a myco message links it.
2. The device agent, or the owner, runs `adb install -r app-debug.apk` and opens Linker.
   - Import a test subscription; the owner pastes it on the phone, never in chat.
   - Connect and accept the system VPN dialog.
3. A checklist, the same every time:
   - open a site through a proxied line, and check the exit IP on the Lines page;
   - Rule / Global / Direct;
   - switch lines while connected;
   - Wi-Fi ↔ mobile data handover;
   - screen off for 10 minutes;
   - the tile on and off;
   - reboot with Always-on;
   - per-app allow list;
   - force-stop the UI process, and the VPN keeps running.
4. Logs: export diagnostics from Settings, plus `adb logcat -s Linker:* GoLog:*`. Memory: `adb shell dumpsys meminfo dev.linker.android:vpn`.
5. Results go back over myco with the APK's commit.

## 7. Phases and effort

| Phase | Work | Estimate |
|---|---|---|
| 0 | This plan; interface alignment with iOS | done after approval |
| 1a | Shared with iOS 1a:<br>• Android hooks in `mobile/linkerkit` (`platform_android.go`, `tun_linux.go`)<br>• compiler `Platform "android"` with include/exclude_package and `package_name`<br>• daemon mobile switch for Android<br>• `make android-aar`<br>• Linux unit tests | 3–4 days, after iOS 1a lands |
| 1b | Minimal Android project:<br>• one Activity with a Connect button, `LinkerVpnService` in `:vpn` that loads `tunnel.json` and proxies<br>• CI `android` job with the emulator smoke test<br>• real phone: handover and memory | 4–5 days |
| 2 | v0.1 UI in Compose: Home, Lines, Requests, Settings, import (including QR), subscriptions, rules view, per-app VPN, tile, notification, boot; three languages | 3–4 weeks |
| 3 | Signed release APKs in `release.yml`, beta on a few phones, vendor-ROM fixes | 1 week |
| 4 | v0.2: per-app routes, widget, shortcuts, modules, rule editing, data usage | 2–3 weeks |

Phase 2 runs in parallel with iOS phase 2. Both UIs speak the same API, so a daemon fix helps both.

## 8. Risks

| Risk | Impact | Mitigation |
|---|---|---|
| Vendor ROMs kill the foreground service (Xiaomi, Huawei, Oppo, Vivo) | VPN drops in the background | `systemExempted` foreground service; battery-optimisation prompt; Always-on VPN recommended; help page per vendor; the VPN process is separate and lean |
| Routing loops (a socket not protected, DNS through the tunnel) | No connectivity, or high CPU | `protect` in `AutoDetectInterfaceControl` for every outbound socket; platform DNS on the underlying network; emulator smoke test in CI catches regressions |
| Two Go runtimes (app and VPN process) | About 25 MB more memory | Acceptable on Android; can fall back to one process with the same code |
| gomobile and NDK versions with Go 1.26 | Build breaks | Pin gomobile (shared with iOS) and the NDK version; CI job |
| Listing apps for per-app VPN needs `QUERY_ALL_PACKAGES` | Google Play reviews this permission | Declare it and justify it in the Play declaration (other VPN clients on Play do); not an issue for APK releases |
| APK sideloading in China: "unknown source" warnings, browsers flagging APKs | Fewer installs | Signed APK, checksums in the release notes; Play later |
| Conflicts with the iOS work in shared files | Merge pain | Optional `AndroidPlatform` interface; `mobile()` helper; I write only Android files in `mobile/linkerkit` and send small PRs after iOS 1a lands |
| No emulator in the cloud container | Slower feedback for me | CI emulator job; device runs by the Windows laptop agent or the owner |
