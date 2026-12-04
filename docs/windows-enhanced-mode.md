# Windows enhanced mode: proposed release gates

Status: **review draft; implementation must wait for approval**. LNK-6 is P1.
This describes the remaining Windows work, not functionality available today.
The existing Windows Helper deliberately rejects core Check/Start, and the app
still reports enhanced mode unavailable. See [enhanced mode](enhanced-mode.md)
for the already shipped macOS/Linux behavior.

## Current state and blockers

| Area | Implemented | Still required before enabling |
|---|---|---|
| Service | LocalSystem, protected installation/data directories, owner metadata, SCM startup checkpoints, serialized install/rollback | Controlled install/upgrade/rollback/uninstall, interruption and slow-start acceptance on Windows |
| Transport | Local named pipe, installation-owner SID check, client validation of the SCM server process, bounded connections | Real ordinary-owner denial probes for token duplication and process memory access; impersonation/PID replacement attacks |
| Config | Shared filtering and Unix handle-to-private-copy inputs | Windows object-based path authorization and actual client-token AccessCheck; complete sing-box filesystem capability audit |
| TUN | sing-tun embeds architecture-specific Wintun and loads it from memory | Driver/signature/license verification, Windows routes/DNS/recovery and VPN coexistence acceptance |
| App | Ordinary unprivileged proxy core | Windows setup UI, safe handoff/fallback, recovery reporting; keep the activation gate closed meanwhile |

M2a audit work is checkpointed separately as `3aa07db` (WIP), not a completed
security boundary. It includes a pinned sing-box field/consumer inventory and
capability whitelist; the latest regressions and the full suite remain unrun.
No successful native service lifecycle or TUN acceptance is claimed.

## Identity and command boundary

“Current user” means the **user who installed this Helper**, recorded from the
authenticated installation token. Switching Windows users does not transfer
ownership. Changing ownership requires an explicit elevated reinstall after
stopping the old installation. Preview has separate service, pipe, files,
AppUserModelID and ports; neither flavor can control the other.

Keep the pipe local-only, first-instance protected, with an explicit owner/SYSTEM
DACL. On each accepted connection, obtain the kernel-reported client PID, hold
its process handle, verify its token SID, and retain the caller's effective
security context for the connection. Never authorize a SID/home supplied in
JSON. Checking a primary SID alone is insufficient for restricted or
impersonating callers: acquire a verified identification token from the actual
pipe context, or reject callers whose effective identity cannot be established.
Any temporary thread impersonation must be pinned to its OS thread, reverted on
every path, and must never span HTTP handler execution or privileged operations.
The client in turn verifies the protected SCM configuration, expected image and
RUNNING process identity before sending configuration. A pipe name or PID alone
does not authenticate the server.

The protocol permits only versioned, typed operations: status/health, validated
Check/Start/Stop, group selection, bounded connection/statistics queries and
explicitly audited network inspection. Establish method, schema, payload size,
deadline, concurrency and generation limits before dispatch. Reject unknown
methods/fields, stale generations and unsupported configuration features.
Privileged RPC must not expose arbitrary downloads, file access, shell commands,
DLL paths, service accounts, install destinations or raw sing-box configuration
outside the reviewed compiler subset. Existing remote routes must be audited
against this list; sharing a transport does not authorize every route.
Install/update/uninstall remain a separate elevated lifecycle entry point.

For file inputs, use the caller's verified token for AccessCheck, then validate
the opened object's volume/file identity, owner and anchored home ancestry.
Walk and hold directory handles; reject reparse points (including ancestors),
network homes, cloud placeholders and unsupported device/alternate-stream names.
Handle case aliases and 8.3 names by object identity, not lowercased strings.
Copy bounded input from the **same authorized handle** into a private generation
directory, then pass only the copies to the core. Never reopen the user's path
as SYSTEM. All path expansion and hidden plugin/file consumers must be covered
by the capability policy. Check generations are deleted after use; a running
generation remains until its core exits.

## Installation, upgrade, uninstall and rollback

1. Preflight service identity, disk, ports, owner, payload architecture/hash and
   protocol compatibility without changing networking. Use one UAC prompt for
   the fixed lifecycle action, preserve the original requesting owner, and reject
   ownership mismatches. Never use a caller-chosen elevated destination.
2. Stage immutable versioned payloads under a protected Program Files directory;
   keep private metadata and a durable transaction journal under ProgramData.
   Check signatures/release provenance before activation. Version-resource or
   entry-point checks alone do not establish publisher trust. Pin and verify
   embedded Wintun DLLs and ship the applicable license notices: the upstream
   signed binary license differs from the source GPL license. Do not extract a
   DLL beside a user-writable app or load a user-provided DLL.
3. Hold an installation lock; persist old/new versions and transaction phase
   before mutating SCM configuration. Report START_PENDING/STOP_PENDING with
   bounded deadlines/checkpoints; accept cancellation during preparation. Verify
   protocol **and functional proxy health**, not just SCM RUNNING.
4. Commit only after health succeeds. On failure, restore the prior protected
   generation/configuration and verify health; keep a failed transaction and
   actionable error if rollback also fails. Reboot/interruption recovery must
   resume or roll back the recorded phase idempotently. Never discard the last
   known-good payload because cleanup failed.
5. Uninstall first hands traffic to the authorized ordinary-core fallback, stops
   and waits for worker/service exit, restores only owned network changes, then
   deletes the fixed service and protected payloads. If recovery fails, retain
   the recovery journal/tool and report incomplete uninstall. Do not remove the
   user's profile, foreign services or foreign driver packages.

### What “upgrade without disconnect” can mean

An **App-only update** must leave its compatible Helper/core running and let the
new App reconnect. This is a release acceptance requirement.

A **Helper/core update** cannot meet that requirement by the current single-exe
stop/replace/start sequence. Proposed next architecture: a small stable service
supervisor plus protected, versioned core workers and generation-based control.
Stage and validate the replacement while keeping the old worker alive. A failed
candidate must leave the current worker untouched. Updating the supervisor
itself is a distinct maintenance operation.

For the first release, propose continuous service for **new system-proxy-aware
requests** through an already healthy ordinary core during worker maintenance;
existing TUN TCP/UDP sessions may reconnect. This fallback requires the user's
stored authorization to use system-proxy mode and does not cover apps that ignore
it. A stable local listener/relay is needed to preserve the configured proxy
endpoint while workers change; simply running two cores on the same port is not
a handoff. Prove listener ownership and switchover before relying on it.

This is **not yet a design for uninterrupted arbitrary TUN flows**. That stronger
guarantee needs a stable TUN/route/DNS owner, flow-aware packet dispatch, shared
fake-IP mapping ownership and draining old flows across worker generations.
The current embedded core has no verified connection-state migration contract.
If zero dropped TUN sessions is mandatory, prototype and accept that architecture
before opening the Windows gate; do not market the fallback as seamless TUN
upgrade. Approval must select this stronger scope or the bounded fallback above.

## Failure recovery and DNS

Use a supervisor for worker death and an App health watchdog for protocol hangs;
both use a single serialized recovery state machine. Prefer a prewarmed ordinary
core on an isolated listener, with a functional loopback probe before switching.
On failure: freeze new enhanced-mode activation, remove the failed worker's
owned TUN/routes/WFP rules, verify DNS reachability, then activate ordinary
system-proxy mode **only when previously authorized**. Report the cause and the
resulting mode; use bounded restart/backoff rather than an offline restart loop.
Persist recovery ownership so service restart/reboot can finish interrupted
cleanup even when the App is gone. If no healthy fallback or safe cleanup is
available, report degraded/recovery-required; never claim recovery succeeded.

Initially prefer DNS on the TUN interface plus core DNS hijacking. Validate
Windows resolver behavior with strict routing and WFP; do not assume a vanished
adapter removes every filter. Avoid changing physical-adapter DNS. If native
testing proves it necessary, separately review per-interface durable backup and
compare-and-restore before implementing it. Track adapters by GUID/LUID, not a
friendly name or reusable interface index. Restore only values/rules still
matching this installation's recorded changes; preserve external changes and
retain failed recovery records. Never globally reset networking, flush foreign
routes/WFP filters, or disable another proxy/VPN to recover Linker.

## Tailscale and other VPNs

Preflight current adapters, routes, DNS ownership and default-route conflicts.
Preserve tailnet/advertised subnet routes and split DNS, including IPv6. Derive
VPN endpoint exclusions from the active configuration and verified underlay
route; do not assume one fixed CGNAT range covers every VPN. Make Tailscale bypass
explicit, consistent with [network audit](network-audit.md). Exit-node/full-tunnel
and corporate kill-switch conflicts need separate acceptance; when safe ownership
or routing cannot be established, leave enhanced mode off with a specific reason.
Do not lower a foreign interface's metric, stop its service or remove its filters.
Revalidate after VPN reconnect, network changes, sleep/resume and worker upgrade.

## Implementation and acceptance sequence

1. **M2a, gate closed:** complete capability audit and Windows handle/token input
   authorization (`inputs_windows.go` and focused tests; shared policy and remote
   dispatch whitelist). Verify ordinary-owner TOKEN_DUPLICATE and PROCESS_VM_READ
   denials against the real SYSTEM service, plus spoofed server/client tests.
2. **M2b, gate closed:** supervisor/worker maintenance prototype, Windows
   `dns_windows.go`/network ownership recovery, `core/dual` fallback and App setup
   flow. Resolve the upgrade guarantee above before implementation.
3. **Preview acceptance:** approve a dedicated machine window and each required
   UAC action. Use only Linker Preview, a fresh LINKER_HOME, test API/proxy ports
   and its separate AppUserModelID. Snapshot/hash proxy/DNS/routes privately;
   never print credentials. No official Linker or port 10808 changes.

Acceptance covers fresh install, denied UAC, same-version reinstall, upgrade and
rollback failures, reboot between transaction phases, uninstall, slow preparation,
stop during start, token/ACL/path races, worker kill/hang and App-only update.
Measure new-request failures and existing TCP/UDP loss separately, including
fake-IP cache continuity. Test ordinary Tailscale, subnet routes, exit node and
a second VPN, with reconnect/sleep/reboot; verify only Preview-owned state changes
and recovery is repeatable. Run tagged `make vet`/`make test` on all platforms;
GUI/SCM/native-network results remain separate from CI unit results. Keep the
feature unavailable until security, recovery and selected upgrade gates pass.

## Reference contracts

- [Microsoft: named pipe access rights](https://learn.microsoft.com/en-us/windows/win32/ipc/named-pipe-security-and-access-rights)
  and [client impersonation](https://learn.microsoft.com/en-us/windows/win32/ipc/impersonating-a-named-pipe-client)
  explain why an explicit DACL and effective peer identity are separate concerns.
- [Wintun distribution](https://www.wintun.net/) distinguishes the signed DLL
  distribution and its binary license from the source license.
- [Tailscale VPN coexistence](https://tailscale.com/docs/reference/faq/other-vpns)
  describes routing/DNS conflicts and why coexistence must be tested per topology.
