# Profile reference

The profile is one YAML file (`profile.yaml` in the Linker home). Agents edit it with `linker profile get` / `linker profile set --revision <rev>`, or with the narrower commands (`node import`, `rule add`, `group select`, `sub add`, ...).

```yaml
mode: rule                 # rule | global | direct
global: Proxy              # policy for global mode (default: first group)
listen: 127.0.0.1:7890     # local HTTP + SOCKS5 proxy
allow_lan: false           # share the HTTP/SOCKS5 port with LAN clients; see docs/lan-devices.md
tun: false               # enhanced mode: a virtual network interface takes every app's traffic (needs the Linker Helper, see docs/enhanced-mode.md)
# fake_ip: false         # enhanced mode answers DNS with fake IPs (on by default) so lines resolve names themselves
browser_listen: 127.0.0.1:7891   # authenticated proxy for IN-USER rules
test_url: https://www.gstatic.com/generate_204

dns:
  remote: [https://1.1.1.1/dns-query]   # used for proxied traffic, via the final policy
  direct: [system]                      # system | udp/tcp/tls/https/quic/h3 addresses

proxies:
  - uri: "vless://uuid@host:443?security=reality&pbk=...&sid=...&sni=www.apple.com#US"
  - name: HK
    type: shadowsocks      # shadowsocks vmess vless trojan hysteria2 tuic socks http
    server: hk.example.com
    port: 8388
    method: 2022-blake3-aes-128-gcm
    password: "..."

subscriptions:
  - name: airport
    url: https://example.com/sub
    interval: 12h          # empty = update manually
    filter: "HK|JP|US"     # keep matching node names

rule_sets:
  - name: OpenAI
    url: https://example.com/OpenAI.list
    format: list           # Linker downloads and converts it: Surge list, Clash rule-provider or sing-box rule set
    interval: 24h          # how often (default 24h)
  - name: ads
    url: https://example.com/ads.srs
    format: binary         # binary (.srs) | source (.json): sing-box rule sets the core may fetch itself

groups:
  - {name: Proxy, type: select, proxies: [Auto, US, HK, DIRECT]}
  - {name: Auto, type: url-test, use: [airport], interval: 5m, tolerance: 50}
  - {name: US only, type: select, use: [airport], filter: "US"}

rules:
  - DOMAIN-SUFFIX,openai.com,US only
  - PROCESS-NAME,Telegram,Proxy
  - IN-USER,work,US only
  - RULE-SET,ads,REJECT
  - GEOSITE,cn,DIRECT
  - GEOIP,cn,DIRECT
  - MATCH,Proxy
```

## Rules

Rules are checked top to bottom; the first match wins. Format: `TYPE,VALUE,POLICY[,no-resolve]`. The last rule must be `MATCH,POLICY` (alias `FINAL`).

| Type | Value | Notes |
|---|---|---|
| `DOMAIN` | exact host | |
| `DOMAIN-SUFFIX` | `example.com` | matches the domain and its subdomains |
| `DOMAIN-KEYWORD` | substring | |
| `DOMAIN-REGEX` | Go regular expression | |
| `IP-CIDR` (`IP-CIDR6`) | prefix | resolves domains first unless `no-resolve` |
| `SRC-IP-CIDR` | prefix | client address (LAN devices) |
| `GEOIP` | country code, or `private` | uses SagerNet geoip rule sets |
| `GEOSITE` | category, e.g. `cn`, `google` | uses SagerNet geosite rule sets |
| `PROCESS-NAME` (`PROCESS`) | executable name, e.g. `Telegram`, `chrome.exe` | needs TUN (M1) to see every app; with the system proxy only apps that use it are seen |
| `PROCESS-PATH` | full path | |
| `DST-PORT` | `443` or `8000-9000` | |
| `NETWORK` | `tcp` or `udp` | |
| `RULE-SET` | a `rule_sets` name | IP entries in a list match without resolving domains (Surge `no-resolve`) |
| `IN-USER` | username on `browser_listen` | per-browser / per-profile routing: point a browser profile at `browser_listen` with that username and password |
| `AND`, `OR`, `NOT` | conditions in parentheses | see below |
| `MATCH` | — | final rule |

Combine rules with `AND`, `OR` and `NOT`, as in Surge and Clash. Each condition is a rule without its policy, in its own parentheses; conditions can nest. `NOT` takes one condition.

```yaml
- AND,((DOMAIN-SUFFIX,example.com),(NETWORK,udp)),REJECT       # QUIC to example.com
- OR,((PROCESS-NAME,curl),(DST-PORT,8443)),DIRECT
- NOT,((OR,((GEOSITE,cn),(GEOIP,cn)))),Proxy                   # everything not Chinese
```

An `IP-CIDR` or `GEOIP` condition resolves the domain first unless it has `no-resolve`, as on its own. `linker route explain` evaluates combined rules too; a `GEOSITE` or `RULE-SET` condition it cannot check offline makes the rule uncertain only when it could change the result.

Policies are a group name, a node name, `DIRECT` or `REJECT`.

The app's Sites page and `linker site route` write ordinary rules: a category is a few `GEOSITE` lines (Telegram adds its `IP-CIDR` ranges), a site is a `DOMAIN-SUFFIX` rule, a subscribed list is a `RULE-SET` rule. Editing those lines by hand works; the page then shows the category as custom.

Clash `load-balance` groups import as `load-balance` with their strategy (Clash's default, `consistent-hashing`, when none is set; `sticky-sessions` becomes `consistent-hashing` with a warning). A proxy's `dialer-proxy` imports into `via`.

Clash names are accepted when importing (`REJECT-DROP`, `REJECT-TINYGIF` become `REJECT`). Clash-only rule types such as `IP-ASN` or `SCRIPT` are reported and dropped. HTTP `rule-providers` are imported as `format: list` rule sets (`mrs` ones are reported and dropped).

## Groups

- `select`: you or an agent pick the member (`linker group select`); the choice survives reloads and restarts.
- `url-test`: picks the fastest member automatically (`interval`, `tolerance` in ms, `url`).
- `fallback`: currently compiled as `url-test` (a warning says so); Linker's own selector replaces it in M2.
- `load-balance`: spreads connections over the members that pass their latency test (all of them until the first test, or when none passes). `strategy: round-robin` (the default) sends each new connection to the next member; `strategy: consistent-hashing` keeps each site on one member, by registrable domain (`www.example.co.uk` and `api.example.co.uk` share one) or IP, and moves a site only when its member goes down. `url` and `interval` tune the test as for `url-test`. Existing connections stay on their member.

```yaml
groups:
  - {name: Spread, type: load-balance, proxies: [HK 01, HK 02, JP 01]}
  - {name: Same site, type: load-balance, strategy: consistent-hashing, use: [airport], filter: "HK", interval: 5m}
```

sing-box has no load balancer of its own, so Linker adds one to its embedded core: `linker profile compile` shows these groups as type `linker-load-balance`, which stock sing-box cannot load. If enhanced mode runs the core in a Linker Helper of another version, the group runs as `url-test` until the Helper is updated (a warning says so). Linker's own tests and statistics see the load balancer. One limit: the connection list (the Requests page, `linker` connection views and the core's API) shows the load-balance group as the end of each connection's route, not the member that connection actually used.

Groups cannot contain themselves, directly or through other groups or proxy chains.

## Proxy chains

`via` makes a node connect through another node or group (Surge `underlying-proxy`, Clash `dialer-proxy`): Linker connects to the `via` policy, and through it to the node's server. It is set by node name, so it works for subscription nodes too and survives subscription updates; an entry for a node that is gone (for example, dropped from a subscription) is kept and does nothing until the node comes back.

```yaml
via:
  US Home: HK 01           # US Home's server is reached through HK 01
  "airport/JP 01": Spread  # or through a group
```

The value must be a node or group, not `DIRECT` or `REJECT` (remove the entry to connect directly). Loops are refused, including ones through groups: `A` via `G` where `G` contains `A`. Set it on the Policies page (the "Via" menu next to each node, which offers only choices without loops) or with `linker node via --name "US Home" --via "HK 01"` (empty `--via` removes it).

`use` pulls in every node of the listed subscriptions; `filter` keeps only names matching a regular expression. A subscription node whose name collides with another node is renamed `<subscription>/<name>`.

`include_all: true` adds every node, from the profile and all subscriptions, so the group keeps up with subscription updates. `country: US` adds every node whose traffic exits in that country, as Linker measures it through the node (`linker node locate`), whatever the node is called; with no such node the group rejects traffic rather than sending it out directly. The Apps page and `linker app route` create these groups for you:

`pick: speed` has Linker keep the group on the member that downloads fastest: it tests latency of every member, downloads about 1 MB through the quickest few, and selects the winner, after the core starts or reloads and then hourly (`linker node speed` runs it now). Lowest latency alone often picks a line that answers quickly but loads pages slowly. The groups Linker makes for apps are speed-picked; older latency-only ones are converted when Linker starts.

```yaml
groups:
  - {name: Auto, type: select, include_all: true, pick: speed}     # fastest of everything
  - {name: Auto US, type: select, country: US, pick: speed}        # fastest node that exits in the US
  - name: "App: ChatGPT"                                   # made by the Apps page
    type: select
    include_all: true
    proxies: [DIRECT, Proxy, Auto, Auto US]
rules:
  - "PROCESS-NAME,ChatGPT,App: ChatGPT"
  - "PROCESS-NAME,ChatGPT Helper,App: ChatGPT"
```

Each app with its own route gets a select group `App: <name>`; its member is the app's choice (here `Auto US`), so changing the choice later is a switch, not a profile edit.

## Nicknames

`nicknames` maps node names to the names people see in the app. Rules and groups keep using node names, so renaming never changes routing. Set them on the Locations page or with `linker node nickname --name <node> --nickname <text>`.

```yaml
nicknames:
  "台湾HiNet[M][Trojan][测试][倍率:0.5]": 台湾家宽
```

`tun_preserve_tailscale: true` opts in to tailnet-range and known-process bypass only while `tun: true`. It defaults to false, applies in Global mode too, and does not support Tailscale exit-node coexistence. See [network audit](network-audit.md).

## Network policies

`network_policies` switch the mode or lines by the network the computer is on, like Surge's SSID policies: home Wi-Fi direct, the office through one line, everything else as usual. The first policy whose `match` matches applies; any one listed condition is enough.

```yaml
network_policies:
  - name: Home
    match:
      router: ["a4:2b:b0:01:02:03"]   # the router's MAC (recommended)
    mode: direct
  - name: Office
    match:
      cidr: [10.20.0.0/16]            # this computer's address is in this range
    select: {Proxy: hk-03}            # group -> member
```

Conditions:

| Key | Matches | Notes |
|---|---|---|
| `router` | the gateway's MAC address | Works without any permission. `linker netpolicy set --name Home --here --mode direct` fills it in for the network you are on. |
| `gateway` | the gateway's IP address | Many home routers share 192.168.1.1, so prefer `router`. |
| `cidr` | this computer's address on the network | Good for offices with their own address range. |
| `ssid` | the Wi-Fi name, `*` and `?` wildcards | macOS 14 and later hide the Wi-Fi name from programs without Location permission; Windows 11 24H2 does too. A hidden name never matches. |
| `type` | `wifi`, `ethernet` or `other` | |

A policy sets `mode`, `select` or both. What it sets is applied on top of your own settings and never saved: leaving the network brings back your own mode and the lines you picked. A choice you make by hand on that network wins until the network changes. Changing lines takes effect at once without restarting connections that do not use the group; changing the mode reloads the core once. With enhanced mode or a VPN on, the network is the one under the tunnel.

Linker looks at the network every few seconds, and again right after the computer wakes from sleep; `linker network show` shows what it sees and which policy applies, and the event log (`linker event list`) records each switch.

## LAN devices

The Devices page shares the existing `listen` port with `allow_lan`, and writes
ordinary exact-host `SRC-IP-CIDR` rules at the top of the list, before existing
site, app, category and subnet rules. No gateway profile fields are added. See [LAN proxy devices](lan-devices.md)
for device setup, QR details and retained traffic semantics.
