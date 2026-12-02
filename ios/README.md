# Linker for iOS

The SwiftUI app and its Packet Tunnel. The Go side (daemon, compiler,
sing-box) is `mobile/linkerkit`, bound with gomobile into
`Frameworks/Linkerkit.xcframework`. Design: [docs/ios-plan.md](../docs/ios-plan.md).

Status: phase 1b skeleton. It builds for the simulator. The real tunnel has not run on a device yet.

## Layout

```
project.yml      XcodeGen spec (Linker.xcodeproj is generated, not committed)
App/             the app: SwiftUI screens, AppModel, LinkerClient (the API), VPNController (starts the tunnel)
Tunnel/          the Packet Tunnel: PacketTunnelProvider, TunnelPlatform (tunnel settings, utun fd, default network)
Shared/          code both targets use (App Group paths)
Frameworks/      Linkerkit.xcframework (built, not committed)
```

## Build (macOS with Xcode)

```bash
brew install xcodegen
make ios-framework   # mobile/linkerkit -> ios/Frameworks/Linkerkit.xcframework
make ios-build       # generate the project, build for the simulator, unsigned
open ios/Linker.xcodeproj
```

### Simulator

The iOS Simulator does not run Network Extensions. In the simulator the app runs the core in its own process (`LinkerkitNewInProcessManager`), with an HTTP and SOCKS proxy on `127.0.0.1:17890` where the VPN would be.

The screens work the same as on a device. To send traffic through Linker from the Mac, run:

```bash
curl -x http://127.0.0.1:17890 https://example.com
```

### Device

Running on a device needs an Apple Developer account with these capabilities on both bundle IDs (`dev.linker.ios` and `dev.linker.ios.tunnel`):

- Network Extension: Packet Tunnel
- App Groups: `group.dev.linker.ios`

Set the team, either in Xcode or with `xcodebuild DEVELOPMENT_TEAM=...`, and build with automatic signing. The first Connect asks the person to allow the VPN configuration.

## First run

With no lines yet, Home shows the getting-started guide, as the desktop does: add lines (a subscription, pasted links or a config, or whatever was copied), pick a line, turn on. A phone tests speed only while Linker is on (that is the VPN), so the guide picks a line without a test; the Lines page tests once Linker is on. Skip leaves it; Settings > Getting started guide opens it again. People who already have lines never see it unasked.

## Shortcuts

The app offers Shortcuts actions (App Intents, `App/Intents.swift`): **Turn On Linker**, **Turn Off Linker**, **Turn Linker On or Off**, **Set Linker Mode** (rule, global, direct) and **Choose Linker Line** (a member of a group picked by hand). They match the desktop's `linker://` links ([docs/links.md](../docs/links.md)) plus on and off, run without opening the app, and answer with what changed in the desktop's words. Turn on, turn off, set mode and choose line are also ready-made in Spotlight and Siri ("Turn on Linker").

The app's screens and its actions share one Linker in the app process (`LinkerClient.shared()`).

## Words

`App/<lang>.lproj/Localizable.strings` holds the app's own texts.

`App/<lang>.lproj/Shared.strings` holds the texts for what Linker reports by code: problems (`reason.*`), changes (`chg.*`) and latency failures. They are copied from the desktop app's `web/src/i18n.tsx`, so both apps say the same thing. `Words.swift` fills in the `{name}` placeholders.

After changing those words on the desktop, run `node ios/scripts/strings-from-i18n.mjs`. CI checks that the files are current.

## How the parts talk

- **App to daemon.** The app calls the daemon's HTTP API in process (`LinkerkitManager.call`), as JSON (docs/api.md).
- **Daemon to tunnel.** The daemon writes the compiled config to `tunnel.json` in the App Group container. It starts the tunnel through `VPNController` and then drives the tunnel over `l.sock`.
- **Starting without the app.** The tunnel starts from `tunnel.json`, so it can start even when the app is not running.
