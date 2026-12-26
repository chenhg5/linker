# The desktop core in a child process

Status: proposal, for review before a prototype is merged.

## Why

The desktop app runs the daemon and sing-box in one process. A panic in any goroutine ends the whole process, and sing-box starts goroutines per connection where Linker can't `recover()` them. One bad packet in an obscure protocol path takes down the window, the tray and the API. The guardian (#497) brings the app back after a crash, but:
- every app connection drops for the time it takes to start again;
- the window closes;
- until the guardian's 60 s minimum uptime is met, nothing restarts it.

With the core in a child process, a core crash costs only the core: the app keeps running, restarts the core within a second and says so in the event log.

Not in scope:
- **Enhanced mode on macOS and Linux:** the Linker Helper already runs the core in its own process.
- **The phone apps:** the system's VPN process is already separate.
- **The Linux server (`linker daemon run` under systemd):** systemd restarts it.

## Shape

```
Linker.app (daemon, UI, tray)                     child: linker-app --core-child
  daemon.Service                                    remote.Handler(singbox.New())
    core = dual.Core{Local: supervised, Remote: Helper}    listens on <home>/run/core.sock
      supervised ── remote.Client ── unix socket / named pipe ──┘
```

- **The child:** the app's own executable with `--core-child <socket>`, dispatched first in `main` (as `--crash-guard` is), before Wails or the daemon. It serves `remote.Handler(singbox.New())`, the handler the Helper uses, on a socket only this user can open. The directory is mode 0700 and the socket 0600. On Windows it's a named pipe with a DACL for the current user, the code the Windows Helper transport already has.
- **The parent:** `supervised` implements `core.Core` and the optional interfaces by forwarding to a `remote.Client`, as `dual.Core` does for the Helper. It owns the child process:
  - It starts the child lazily, on the first `Check`/`Start`.
  - It keeps the last `Start` config, and the selections the daemon already re-applies through `reselect`.
  - When `cmd.Wait` returns while the core should run, it starts a new child and replays the config. It waits 0 s, 1 s, 2 s, 4 s … up to 30 s. After 5 crashes in 10 minutes it stops, logs an event and falls back to the in-process core, so Linker never ends up with no core.
- **The child dies with its parent:** its standard input is a pipe from the app, the same trick as the guardian, and EOF exits it. On Linux, `PR_SET_PDEATHSIG` is added on top. Without this, an orphaned core would keep the ports and the relaunched app couldn't listen.
- **Same build, no version skew:** the child is always the binary the app runs, so the Helper's revision and feature negotiation isn't needed between them.

## Protocol: reuse the Helper's, nearly unchanged

`remote.Client` already implements, over the socket, every interface the daemon uses with the Helper: `Core`, `Stats`, `History`, `ConnCounter`, `Fetcher`, `Prober`, `Downloader`, `DNSQuerier`, `DNSHealth`, `GroupProber`, `NetworkState`, plus #493's `ResetNetwork` (falls back to closing connections). Three in-process methods of `singbox.Core` have no endpoint yet:

| Method | Today | In the child |
|---|---|---|
| `SetLogSink` / `SetLogLevel` | the core pushes lines to the daemon's log ring | new streaming endpoint `/logs/stream` (chunked JSON lines); the level is sent with it. The Helper's polling `Logs(since)` also works as a first step |
| `URLTestAlive` | read in process | new endpoint `/urltest-alive`, small |
| `CheckRules` | read in process | new endpoint, or run `CheckRules` in the parent's own in-process `singbox.Core` (it builds no listeners) |

Device identity (`bindDeviceIdentity`, MAC lookup) and process names already run inside the core, so they move with it.

## Costs, measured or to be measured

- **Memory:** a second Go runtime. This binary parked right after package init holds 6.3 MB private and 34 MB shared file-backed (measured on Linux). The core's heap, the bulk of Linker's memory under load, moves out of the app rather than being duplicated. Expected net: +6 to 10 MB. Two smaller heaps also GC more evenly. *Prototype: measure RSS of both processes against today's one, idle and under the bench's load.*
- **Startup:** fork and exec plus Go init, about 30 to 80 ms, before sing-box starts as today. The parent waits for the socket. *Prototype: time `core start` both ways.*
- **Per call:** stats and connections cross a local socket as JSON. Helper users already live with it; the UI polls `Connections` every 1 to 2 s. *Prototype: CPU of the parent and child with 2,000 open connections and the Connections page open.*
- **During a restart:** the proxy port refuses connections for the restart time, about 0.3 to 1 s, instead of the app vanishing. Later, if worth it: the parent opens the listeners and passes them to the child (fd passing, or handle inheritance on Windows), so nothing is refused.

## How stats, logs and events flow

- **Traffic totals, connections and closed-connection history:** the parent's samplers call `Totals`/`Connections`/`ClosedConnections` on `supervised`, which asks the child. History restarts with a new child, as with a Helper restart. The cursor already handles "everything the current core remembers".
- **Logs:** the child streams lines, and `supervised` feeds them to the same sink `coreLogSink`. A crash's panic text goes to the child's stderr, which the parent captures into `crash.log`, as the desktop app's `crash.log` does today. Diagnostics then include it.
- **Events:** `supervised` emits `core` events: "the core stopped unexpectedly (exit 2, panic: …); started again in 0.4 s".

## Prototype (this branch)

- **What's here:**
  - `internal/core/child`: `Serve` (the child), and `Core`, the supervised core. It embeds the Helper's `remote.Client`, which dials the socket on each call, so one client lives across restarts. It also:
    - remembers the last config and the lines chosen by hand, and replays both after a crash;
    - restarts with backoff and gives up after 5 crashes in 10 minutes;
    - polls the child's log ring once a second into the daemon's log sink;
    - reports crashes as `core` events, with the exit status and the first `panic:` line.
  - `cmd/linker-app`: `--core-child <socket>` dispatched first in `main`.
  - `LINKER_CORE_PROCESS=1` turns the core process on. Off by default, so both ways can be measured.
- **Fallback:** if the child does not answer within 10 s, it is killed so it can't take the socket later, and the core runs inside the app instead. The same happens after 5 crashes in 10 minutes. The in-process core is served on the same socket, so the client and everything above it don't change.
- **Not yet:**
  - `URLTestAlive` and `CheckRules` endpoints;
  - a named pipe on Windows (AF_UNIX sockets, Windows 10 1803 and later, are used for now);
  - `PR_SET_PDEATHSIG`;
  - measurements in the real app.
- **Tests:** `TestSupervisedRestartsACrashedCore` runs a real sing-box core in a child that panics in a goroutine:
  - the proxy answers again;
  - the line chosen by hand is back;
  - the event names the panic;
  - `Close` ends the child.

  `TestSupervisedGivesUp`: after the sixth crash in 10 minutes it stops trying and says so.

**Measured** on Linux with a minimal harness (one mixed inbound, direct outbound, 200 SOCKS greetings, after GC), not the full app:

| | In process | Child process |
|---|---|---|
| `Start` to the port answering, first start | 3–4 ms | 26 ms (includes starting the child) |
| Private memory (RssAnon) | 6.0–7.3 MB | 5.0 MB app + 6.9 MB core = 11.9 MB |
| Crash to the port answering again | the app is gone | 50–60 ms (under `-race`) |
| `Connections()` with 2,000 open connections | 1.4–2.5 ms | 12 ms; 9.6 ms of it the app's CPU (mostly JSON decoding) |

So the cost is:
- about +22 ms on the first start;
- about +5 MB private memory, below the +6 to 10 MB estimated;
- with the Connections page open on 2,000 connections, under 1% of a CPU core at its 1–2 s polling.

If that matters, a diff endpoint (connections changed since a cursor) would cut it. A large profile and the real app on macOS and Windows still need measuring.

## Platform checks (from review)

- **macOS Dock and Activity Monitor:** the child is the app's own binary. The release build links AppKit (Wails' cgo variant), but the child returns from `main` before any `NSApplication` exists. Linking a framework connects nothing to the window server, so the child should get no Dock icon and should not show among Activity Monitor's apps. **Needs a check on a Mac.** If it does show, the child can instead be the bundled CLI (`Contents/Resources/linker`, no AppKit). The catch: the macOS application firewall identifies programs by code signature, so a different binary could prompt again for allow-LAN users.
- **Windows firewall:** rules follow the program path. The child is the same `.exe`, so a rule the user already allowed for Linker covers it, and loopback-only listening never prompts. **Needs a check on Windows with allow-LAN on.**
- **Windows elevation:** `CreateProcess` gives the child the caller's token. An elevated Linker (enhanced mode) gets an elevated child, and an ordinary one an ordinary child.

## Plan

1. Prototype on this branch:
   - `--core-child`
   - `supervised` with restart and replay
   - the log stream
   - `URLTestAlive`
   - a `TestSupervisedRestartsACrashedCore` test (the child panics on a test-only signal; the proxy answers again within 2 s)
   - integration tests running the daemon over a child
2. Measure the four costs above on Linux, and on a Mac with `make preview-app`.
3. Review, then ship in the preview build first. There's no setting; the in-process core stays as the fallback.

Size: L (about a week with measurements). Nothing here changes the UI or adds a setting.
