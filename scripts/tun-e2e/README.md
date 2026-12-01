# Enhanced mode end to end (Linux)

`run.sh` tests enhanced mode for real: a TUN interface, the Linker Helper,
the daemon and Fake IP DNS. It runs inside a private network namespace
(`unshare -n`) that has only `lo` and Linker's TUN interface, so it never
changes the host's routes or DNS, and it needs no internet access.

```bash
make tun-e2e                                   # builds bin/linker, then runs it (sudo if not root)
sudo unshare -n sh scripts/tun-e2e/run.sh      # same, with an existing bin/linker
make tun-e2e TUN_E2E_DIR=/tmp/tun-e2e          # keep logs in a known folder
```

It needs Linux, root (for the namespace and `/dev/net/tun`), `curl` and
`python3`. It refuses to run outside a namespace that has only `lo`.

Environment:

- `LINKER_BIN`: the binary to test (default `bin/linker`).
- `TUN_E2E_DIR`: work and log folder (default: a new `mktemp -d`). It is kept
  after the run; `helper.log`, `daemon.log` and `ss.log` are there.

Output is one `PASS` or `FAIL` line per check and a final
`RESULT pass=N fail=M`. The exit code is 0 when every check passes, 1 when
any fails and 2 when the environment is unsuitable. CI runs it in the
`tun-e2e` job on ubuntu and uploads the logs when it fails.

## Setup

Only loopback and reserved addresses are used: `127.0.0.1` and
`203.0.113.0/24` (TEST-NET-3, routed nowhere).

- A web server on `127.0.0.1:18080`.
- A DNS server on `127.0.0.1:5353` (`dnssrv.py`): `*.real.test` answers
  `127.0.0.1`, other names `10.9.9.9`. It is the profile's direct DNS.
- The "remote server": a second `linker helper run` on its own socket, with a
  Shadowsocks inbound on `127.0.0.1:28388` (`ss-server.json`, started by
  `start_core.py`) whose outbound is pinned to `127.0.0.1`.
- The Linker Helper under test, on a label of its own
  (`dev.linker.helper.e2e<pid>`), and the daemon with a profile whose rules
  send `203.0.113.0/24` and `*.fake.test` through the `SS` node.

## Checks (26)

1. The SS server core starts through its helper.
2. `core start` in normal mode.
3. Normal mode: `203.0.113.5` is unreachable (no TUN).
4. `status` shows the helper ready.
5. `tun on` applies.
6. `status` shows `tun: true`.
7. Enhanced mode: curl to `203.0.113.5` is captured by TUN, goes through SS and gets 200.
8. Fake IP: a name whose real address hits an IP rule keeps its real answer.
9. Fake IP: other names get fake addresses (198.18.0.0/15).
10. Fake IP: DNS through the interface answers a fake address for `*.fake.test`.
11. The fake address maps back to the name: the `DOMAIN-SUFFIX` rule sends it through SS.
12. Connections name the app (curl) in enhanced mode.
13. Request history works in enhanced mode (through the helper).
14. Traffic totals come from the helper.
15. Switching the group to DIRECT in enhanced mode takes effect (DIRECT cannot reach it).
16. Switching back to SS works.
17. With the direct DNS server down, names still get fake addresses.
18. `tun off` applies.
19. After `tun off`, nothing is captured.
20. Normal mode through the proxy port still works.
21. After off, the core stays in the helper (no port handover).
22. `tun on` again from the helper's normal-mode core.
23. `tun off` again.
24. `core stop` and `core start`: the core is back inside Linker and the proxy port works.
25. The event log says the core moved back into Linker.
26. The helper refuses a config that names a file outside the owner's home.

Files: `dnsq.py` (one DNS A query), `dnssrv.py` (the fake DNS server),
`lo_up.py` (brings `lo` up), `start_core.py` (posts a config to a helper
socket), `ss-server.json`, `bad-path.json`.
