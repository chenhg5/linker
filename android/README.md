# Linker for Android

The Android app: Kotlin and Jetpack Compose, with the Go side
(`mobile/linkerkit`, shared with iOS) built into `app/libs/linkerkit.aar`.
Design and roadmap: [docs/android-plan.md](../docs/android-plan.md).

## Build

Needs JDK 17, Go (the version in `go.mod`), and the Android SDK with
platform 35 and NDK r27:

```bash
export ANDROID_HOME=~/Android/Sdk
sdkmanager "platforms;android-35" "build-tools;35.0.1" "ndk;27.3.13750724"

make android-aar                    # from the repository root: app/libs/linkerkit.aar
cd android && ./gradlew assembleDebug   # app/build/outputs/apk/debug/app-debug.apk
```

`make android-aar` builds arm64 (phones) and x86_64 (emulators). Set
`ANDROID_TARGETS=android/arm64` to build only for phones, which is faster.

Words shared with the desktop app come from `web/src/i18n.tsx`. After
changing them there, or adding a key to `scripts/strings-from-i18n.mjs`, run
`node android/scripts/strings-from-i18n.mjs`; CI checks the generated files
are current. Android-only texts are in `res/values*/strings.xml`.

## Layout

| File | What it does |
|---|---|
| `LinkerApplication.kt` | The app process: creates the daemon (`Linkerkit.newManager`) on first use |
| `LinkerApi.kt` | Calls the daemon's HTTP API in process (`Manager.call`), see `docs/api.md` |
| `LinkerHost.kt` | What the daemon asks of the app: start and stop the VPN service |
| `LinkerVpnService.kt` | The VPN, in its own `:vpn` process: runs the core (`Linkerkit.startTunnel`) from `tunnel.json` and implements `Platform` (tun, `protect`, connection owner, network monitor) |
| `MainActivity.kt` | Phase 1 screen: one Connect button |

## Release signing

Release APKs are signed only in CI, from repository secrets the owner sets
(`docs/android-plan.md` §6). Never commit a keystore or put its password in
a file in this repository.
