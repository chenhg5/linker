# Core benchmark

`make bench` measures Linker's proxy core against three others on one Linux machine:

| Core | What runs | Version |
|---|---|---|
| Linker | `linker daemon run` (sing-box embedded), built from this checkout with the release tags | this checkout |
| mihomo | the official release binary | pinned in [scripts/bench/cores.json](../scripts/bench/cores.json) |
| Concord | the official release binary (the Rust core FlClash 0.9.6 and later use) | pinned |
| sing-box | the official release binary, running the config Linker compiles | pinned (the version Linker embeds) |

It is not part of `make test` or `make check`. A weekly workflow runs the quick set for Linker alone and fails when a number is more than 15% worse than the stored baseline ([below](#weekly-check)).

## Running it

```bash
make bench                 # the full set, 5 rounds: about 6 hours on 4 CPUs
make bench QUICK=1         # without the 15-minute memory-under-load test: about 1.5 hours
make bench SOAK=24h        # one core under steady traffic for 24 hours
```

It needs Linux, root (it uses `sudo` when not root), `iperf3`, `ip`, `nsenter`, `unshare` and `taskset`, and Go to build the driver. Variables, all optional:

| Variable | Meaning |
|---|---|
| `CLIENTS` | cores to measure, comma-separated (default `linker,mihomo,concord,sing-box`; `SOAK` takes the first) |
| `RUNS` | rounds (default 5) |
| `QUICK=1` | leave out the memory-under-load test |
| `TUN=0` | leave out the TUN-mode measurements |
| `BENCH_OUT` | results folder (default `bench-results/<UTC time>`, ignored by git) |
| `BENCH_CACHE` | where the downloaded cores are kept (default `~/.cache/linker-bench`) |
| `BENCH_FLAGS` | more driver flags: `--cpus core=0-1,server=2,load=3`, `--mem-load 5m`, `--mem-after 10m`, `--conns 1000` |
| `BENCH_KEEP=1` | keep the work folder with every core's log and config |

Before measuring, the third-party cores are downloaded from their projects' GitHub releases and checked against the SHA256 in `scripts/bench/cores.json`; nothing is downloaded while measuring, and no binary is committed. Concord's digest is the one its release's `SHA256SUMS` lists; mihomo and sing-box publish no checksum file for these assets, so theirs were taken from the first download. To move to a new version, change its `version`, `url` and `sha256` together.

The results folder holds `results.json` (every round's value of every number, plus the raw request times and memory series) and `results.md` (the table).

## Setup

Everything runs on the one machine, in two private network namespaces joined by a veth pair; the machine's own network is not touched and no packet leaves it.

```
client namespace (unshare -n)                           upstream namespace
  driver: load, SOCKS forwarder for iperf3     veth        official sing-box server: Shadowsocks 2022
  core under test (mixed port 127.0.0.1:17890) ------        (2022-blake3-aes-128-gcm) and VLESS + REALITY (Vision)
  iperf3 client                               192.0.2.1/30   origin 203.0.113.3: HTTP, TCP echo, iperf3 server,
  default route via 192.0.2.2                                 and the TLS 1.3 server REALITY hands unknown clients to
```

- The proxy server (203.0.113.2) and the origin (203.0.113.3) sit behind the client's default route, not on its connected subnet, so TUN mode captures traffic to them as it would on a real network. Anything else the client sends (a core looking for the internet) is answered at once with "network unreachable".
- The server, its keys and the origin are made afresh each run; the keys stay in the run's temporary folder.
- CPUs are pinned with `taskset` so the pieces do not take each other's time: on 4 or more CPUs the core under test gets CPUs 0-1, the upstream (server, origin, iperf3 server) CPU 2, and the load (driver, iperf3 client) CPU 3. On fewer CPUs nothing is pinned. Both Go and Rust cores size their worker threads to the CPUs they are allowed.
- Each round starts every core afresh, in an order that rotates from round to round. Each profile below gets a fresh process. A test that fails is recorded in the results' errors and the others go on.
- The open-file limit is raised to 65536 for everything started, so 1,000 connections fit every core.

### One profile, four cores

There is one source, a Clash YAML profile:

- mihomo and Concord read it as it is.
- Linker imports it with `linker profile import-clash`, the way a user would.
- The official sing-box runs the config Linker compiles from it (`linker profile compile`), with its own log and cache file. The one Linker-only piece, the DNS server that falls back through a list in TUN mode (`linker-dns-fallback`), becomes the first server of its list; the test traffic uses addresses, not names.

So the sing-box column is Linker's configuration on the upstream core: where Linker and sing-box agree, the cost is in the configuration (what Linker compiles); where they differ, it is in Linker's daemon or its build.

Each core's defaults are kept, apart from what the profile says (mixed port, `ipv6: false`, rule mode) and what the test needs (mihomo's controller, used only to reload it). In particular Linker's compiled config sniffs every connection (sing-box's `sniff` action, 300 ms timeout) and turns on `find_process` (the Connections view names the app behind each connection); mihomo's and Concord's sniffing and process lookup stay at their defaults.

Profiles:

- **small**: 1 node and 10 rules (9 that never match the test traffic, then `MATCH,Proxy`).
- **large**: 200 nodes (all on the one server, half Shadowsocks 2022, half VLESS), 9 selector groups, and 30,001 rules: 45% `DOMAIN-SUFFIX`, 20% `DOMAIN`, 5% `DOMAIN-KEYWORD`, 30% `IP-CIDR` with `no-resolve`, spread over DIRECT, REJECT and the groups, then `MATCH,Proxy`. The rules are generated from a fixed seed, the same lines every run, rather than stored (a megabyte of text); `go run ./scripts/bench rules` prints them. None matches the test traffic, so every request walks the whole list.

Requests "by name" ask the core for `origin.bench.test`, which only the server can resolve, so name rules are checked; the rest ask for the origin's address.

## What is measured

| Number | How |
|---|---|
| Cold start | from launching the core to the first request through it that succeeds (polled every 5 ms). Linker is relaunched as the app opens it: `linker daemon run` with the core running when it last stopped, so the daemon starts and resumes the core. |
| Idle memory | resident memory (VmRSS) 15 s after the first request, small and large profile. For Linker in TUN mode, the daemon and the Linker Helper (which runs the core in enhanced mode) together. |
| Throughput | iperf3 through the core's SOCKS5 port, 10 s after 2 s warm-up: TCP download with 1 and 8 streams, TCP upload with 1, UDP download offered at 1 Gbit/s (1200-byte datagrams). iperf3 speaks no SOCKS, so the driver forwards its TCP (CONNECT) and UDP (UDP ASSOCIATE); every core gets the same forwarder. The "share of direct" rows divide by the same test without a proxy in the same round. |
| Peak memory under throughput | the highest RSS sampled every 200 ms during the 8-stream download. |
| CPU at 200 Mbit/s | a 15 s download capped at 200 Mbit/s; the core's CPU time (user + system) over the steady middle, 100% = one CPU. |
| Latency | 500 HTTP requests, one at a time, each on a new connection (dial, SOCKS5 handshake, proxy handshake, a 1 KB answer), by name. "Added" is the proxied p50/p99 minus a direct request's in the same round. |
| Large vs small profile | the same latency test with the large profile, minus the small profile's. |
| New connections per second | 16 workers for 10 s, each opening a connection through the core, making one HTTP request (1 KB answer) and closing it. |
| Server speaks first | 50 connections, one after another, to a server that sends a greeting as soon as it accepts (as SSH, SMTP, IMAP and FTP servers do, so the client sends nothing first): the time from dialling until the greeting arrives, p50. A core that waits for the client's first bytes (to sniff the protocol) before it connects onwards waits out its timeout here. |
| Reload | the rule change `IP-CIDR,203.0.113.3/32,DIRECT` is added before the others, and the time measured until the origin's `/ip` page shows the client's own address (the request went DIRECT). Linker: `linker rule add`; mihomo: rewritten profile and `PUT /configs`; Concord and sing-box: rewritten file and SIGHUP. |
| Memory under load | 1,000 connections opened through the core to the echo server, each sending 64 bytes a second and reading them back for 5 minutes, then closed; RSS every 5 s, its peak and last value under load, and the RSS 10 minutes after they closed. Failed exchanges are counted. Left out with `QUICK=1`. |
| TUN mode | each core's TUN with auto-route (stack `mixed` where the core has one), the small profile: idle memory, throughput, CPU at 200 Mbit/s and latency, with traffic sent straight to the origin's address and captured by the TUN interface. A session first checks that the origin sees the proxy server, not this machine. Linker runs it as the app does on Linux: enhanced mode through the Linker Helper (a private label, as in `make tun-e2e`). Interfaces, policy rules or nftables tables a core leaves behind after it stops are removed and reported in the errors. |
| VLESS + REALITY | the TCP downloads, CPU at 200 Mbit/s and latency again with the small profile's node on VLESS + REALITY (Vision). UDP is only measured over Shadowsocks 2022. |

Every number is given as the median of the rounds, with the lowest and highest round.

### Soak

`make bench SOAK=24h` runs one core (the first in `CLIENTS`, default Linker) with the large profile under steady traffic: 20 HTTP requests a second (each on a new connection) and a 20 Mbit/s iperf3 download, taking the link down for 10 seconds every 15 minutes. It records crashes (the core is started again and the soak goes on), failed requests outside the link's down time and the 20 seconds after, failed iperf3 runs, and RSS every minute, with its slope (least squares, MB per hour) after the first hour. Results: `soak.json` and `soak.md`. It is not run in CI.

## Limits

- One machine and loopback-speed links: these numbers compare cores with each other on the same machine, not what a user sees over the internet, where the link is the limit.
- The upstream server and the origin share one CPU, so at the top of the throughput tests the server may be what limits, the same for every core.
- iperf3's UDP and TCP go through the driver's SOCKS forwarder, which costs the same in every column but takes CPU from the load side.
- The large profile's rules are inline; profiles that keep their rules in rule sets or providers are not measured.
- Only Linux and x86_64 (cores.json pins those builds). macOS, Windows and the phones are not measured here; for the desktop apps, `bench profile` gives the same profile to measure them by hand ([below](#desktop-apps-macos-windows)).

## Desktop apps (macOS, Windows)

The measuring itself runs only on Linux. To compare the desktop apps by hand on a Mac or a Windows PC, give every app the same profile: `bench profile` writes the benchmark's Clash profile (the same nodes, groups and 30,001 rules, generated the same way) pointed at a real server, and runs on every platform.

1. Run a server the test machine can reach: any Shadowsocks 2022 server with the method `2022-blake3-aes-128-gcm` and, for the VLESS half of the large profile, a VLESS + REALITY (Vision) server.
2. Put the secrets in the environment, or in a `KEY=VALUE` file passed with `--secrets`. They are never taken from flags (other users can read those in the process list) and never printed:

   ```bash
   export BENCH_SS_KEY=...              # the server's key, base64 of 16 bytes
   export BENCH_VLESS_UUID=...          # with --vless-server
   export BENCH_REALITY_PUBLIC_KEY=...  # with --vless-server
   export BENCH_REALITY_SHORT_ID=...    # with --vless-server
   ```

3. Write the profiles:

   ```bash
   go run ./scripts/bench profile --size small --server ss.example:8388 --out bench-small.yaml
   go run ./scripts/bench profile --size large --server ss.example:8388 \
     --vless-server vless.example:8443 --reality-sni www.example.com --out bench-large.yaml
   ```

   `--proto vless` makes the node in use the VLESS one, and `--tun` turns TUN on in the profile. Without `--vless-server` the large profile's 200 nodes are all Shadowsocks. The file holds the secrets and is written with mode 0600; do not commit or share it.

4. Import that one file into every app: in Linker with `linker profile import-clash --file bench-large.yaml` (or the app's Clash import), and in mihomo-based clients and Concord (FlClash) as a local profile. The profile's mixed port is 17890 on 127.0.0.1; Linker keeps its own listen address on import, so point the load at each app's own port.

On Windows, `go run ./scripts/bench` needs Go; or build it once with `go build -o bench.exe ./scripts/bench`. `bench rules` prints the large profile's rules on every platform too.

## Weekly check

[.github/workflows/bench.yml](../.github/workflows/bench.yml) runs `make bench QUICK=1` with `CLIENTS=linker` and 5 rounds every Monday, and whenever a pull request changes the benchmark. It then runs

```bash
go run ./scripts/bench compare --baseline scripts/bench/baseline.json --result results.json
```

which fails when a gated number's median is more than 15% worse than the baseline's, and also worse by more than that number's floor (so a few hundredths of a millisecond on a shared runner do not fail it), or when a test failed. The gated numbers, with their floors, are marked `gate` in `metrics` in [report.go](../scripts/bench/report.go): cold start, idle memory, throughput as a share of direct, peak memory, CPU at 200 Mbit/s, added p50 latency, new connections as a share of direct, the server-speaks-first time, and reload time.

GitHub's hosted runners are not all the same machine, and the numbers differ more between them than between two runs of the same Linker. On the same code, an Intel Xeon 8370C runner measured 2.5 ms added latency and 69% of direct UDP, and an AMD EPYC 7763 runner measured 4.3 ms and 23%. So `scripts/bench/baseline.json` holds one baseline per kind of machine (CPU model and number of CPUs), and a run is compared only with the baseline of its own kind. On a kind with no baseline it compares nothing and says so in the job summary.

Each baseline is the `results.json` of a run on GitHub's runners (the artifact `bench-results`), not of a developer's machine. To add one for a new kind of runner, or to replace one after a change that moves the numbers on purpose, run the workflow by hand, download its `results.json`, and run

```bash
go run ./scripts/bench compare --update --result results.json
```

which stores it under its kind of machine (Linker's column and the direct reference, without the raw request times). Then commit `scripts/bench/baseline.json`.
