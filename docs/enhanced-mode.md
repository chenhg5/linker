# Enhanced mode

Normally Linker sets itself as the system proxy. Apps that honour the system proxy (browsers, most desktop apps) go through it; apps that ignore it (games, many command-line tools, Docker, some chat apps) go straight out and never see Linker's rules.

Enhanced mode adds a virtual network interface (TUN) that takes every app's traffic. Linker then routes all of it with the same rules, groups and per-app choices, and names the app behind each connection.

Turn it on in the app (Home or Settings), or with the CLI and MCP:

```bash
linker tun on
```

```bash
linker tun off
```

## The Linker Helper

Creating a network interface needs administrator rights, while Linker itself runs as you. So a small service, the Linker Helper, runs the proxy core as root, and Linker drives it over a local socket. Everything else (profile, rules, the app, the API) stays in your user account.

The first time you turn enhanced mode on, the app installs the helper; macOS asks for your administrator password once. Installing again (after an update) replaces it. On macOS the helper is a launchd service:

| | |
|---|---|
| Binary | `/Library/PrivilegedHelperTools/dev.linker.helper` (root-owned, so other programs cannot replace it) |
| Service | `/Library/LaunchDaemons/dev.linker.helper.plist` (starts at boot, restarts if it exits) |
| Socket | `/var/run/dev.linker.helper.sock` |
| Folder and log | `/Library/Application Support/dev.linker.helper/` |

The preview app and its bundled `linker-preview` CLI use `dev.linker.helper.preview` instead, with a separate `linker-preview` data directory and API port 9098. Explicit `--home`, `LINKER_HOME`, and daemon/helper flags still override these defaults for isolated tests. A renamed symlink to an official CLI is not a preview build.

From a terminal:

```bash
sudo linker helper install
```

```bash
linker helper status
```

```bash
sudo linker helper uninstall
```

On Linux, run the helper as root yourself (for example from a systemd unit): `sudo linker helper run` (with `sudo`, `--owner-uid` defaults to your user). It runs in the foreground until stopped.

Where Linker cannot install the helper itself (the CLI daemon, and Linux), Settings says so up front and shows the command to run (`sudo linker helper run` on Linux, `sudo linker helper install` on macOS, with `--label` for a non-default helper); the switch turns on once the helper answers. `GET /v1/status` reports the same in `helper_setup`.

### What the helper accepts

The helper runs as root, so it trusts nothing it is sent:

- **Who may connect.** The socket belongs to the user who installed the helper (mode `0600`), and each connection's peer is checked by the kernel (`LOCAL_PEERCRED` on macOS, `SO_PEERCRED` on Linux): only that user and root are served.
- **What it runs.** Every config is filtered before the core sees it. Logs never go to a file. The cache file lives in the helper's own folder. The controller listens on loopback only. Any file the config names (local rule sets, certificates, keys: `*_path` fields) must lie inside the owner's home folder after resolving symlinks. So the helper cannot be used to read or write other files as root.

## How it behaves

- The interface gets `172.19.0.1/30` and `fdfe:dcba:9876::1/126` (IPv4 only where the system has no IPv6), with automatic and strict routes, so traffic cannot slip around it.
- Linker's own outgoing connections are bound to the real network interface, so they do not loop back in.
- DNS queries are answered by Linker's DNS settings. macOS's resolver sends its queries out of the real network interface, never into the virtual one, so on macOS the core also answers DNS on `127.0.0.1:53`, and while enhanced mode runs the helper points every network service's DNS server there (and flushes the DNS cache, so answers cached before, poisoned ones on a censored network, are not reused). The previous DNS settings are saved in the helper's folder. The updated helper restores them only while the current value still matches Linker's installed value, verifies the result, preserves external changes and keeps failed recovery records for retry. See [network audit](network-audit.md). A "system" DNS server in your DNS settings means the network's own server (DHCP) in enhanced mode, since the system's resolver now points at Linker.
- **Fake IP** (on by default; `fake_ip: false` in the profile turns it off): apps' DNS queries are answered with addresses from `198.18.0.0/15` (and `fc00::/18` where the system has IPv6), which Linker maps back to the names. A line then receives the name, not an address, and resolves it at its end, so poisoned answers no longer matter and apps do not wait for a real lookup. Names in `dns.hosts` get their mapped addresses and names in `dns.policy` their server's real answer (see [DNS](profile.md#dns)); names that rules send direct, and local names (`.lan`, `.local`, `.localdomain`, `.home.arpa`, Tailscale's `.ts.net`), still get real addresses. `linker dns query --name <domain>` shows which applies and what an app gets. Fake answers live 30 seconds, and the mappings are kept across reloads (in the helper's cache file), so apps holding one keep working while Linker reloads and stale ones are gone soon after enhanced mode stops.
- Updating Linker from inside the app keeps the proxy working when the Linker Helper is installed: the core moves into the helper (or is already there), keeps running while Linker is replaced, and the new Linker takes it over. Without the helper the proxy pauses for the few seconds Linker is away.
- Turning it off is quick: the core stays in the Linker Helper, without the virtual interface, and serves the proxy port as before. It moves back inside Linker the next time the core starts (Linker restarts, or `linker core stop` and `start`). Moving it at once would mean waiting about 30 seconds: macOS keeps a port that root's closed connections used from another user until they expire.
- If the core cannot start in the helper, Linker goes back to normal mode instead of leaving the computer offline, and says why (`linker event list`).
- The system proxy setting is independent: with both on, browsers use the proxy port and everything else goes through the interface.

See [Tunnel and route audit](network-audit.md) for read-only inspection, planned changes, optional Tailscale bypass, recovery records and verification limits.
