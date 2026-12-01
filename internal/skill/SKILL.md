---
name: linker
description: Control the user's Linker proxy app (Surge-like, sing-box core) with the `linker` CLI - check status and live traffic, see which app/site goes through which node, test latency, switch nodes, change routing rules, import nodes and subscriptions. Use when the user mentions Linker, proxies/VPN nodes, "which route does X take", making an app or site go through a node, or network routing on this computer.
---

# Linker: the user's proxy app

Linker routes this computer's traffic through proxy nodes by rules. The `linker` CLI talks to
the running Linker app (or `linker daemon run`). Every command is `linker <noun> <verb>`;
output is JSON when piped. `linker schema` lists every command, flag and exit code.

Exit codes: 0 ok · 2 bad usage · 3 not found · 4 auth · 5 invalid/conflict · 6 Linker not running
(ask the user to open the Linker app) · 7 unsupported · 10 dry run ok.
Errors are JSON on stderr with `message` and `suggestion`: follow the suggestion.

## Look before you change

```bash
linker status                    # on/off, mode, proxy address, groups and what each uses
linker traffic show              # speed, totals, open connections
linker conn list                 # live connections: host, app, rule, route (group → node)
linker group list                # policy groups and members
linker rule list                 # rules in match order (first match wins)
linker route explain --host api.openai.com [--process Cursor]   # which rule/node, and why
linker node test --group Proxy   # latency, fastest first (needs Linker on)
linker node speed                # real download speed; moves Auto groups to the fastest (~1 MB per node)
linker event list                # why traffic went where it did: speed picks, switches, app routes, reloads
linker net check                 # "it's slow": is it the Wi-Fi/mobile network or the node? (verdict: ok, local, line, offline)
linker node locate [--name N] [--force]   # real exit country/city per node, measured through the node (needs Linker on)
```

## Change things (preview with --dry-run first)

```bash
linker group select --group Proxy --member "Tokyo 02"           # switch node (live)
linker rule add --rule "DOMAIN-SUFFIX,openai.com,AI"            # site + subdomains → policy (added at top)
linker rule add --rule "PROCESS-NAME,Cursor,AI"                 # one app → policy
linker node nickname --name "<node>" --nickname "Home TW"   # display name only; rules keep the node name
linker app route --name ChatGPT --via US     # one app, all its processes: follow | auto | proxy | direct | country code
linker update check --force                                     # a newer Linker? (the app installs it from Settings)
linker tun on                                                   # enhanced mode: every app, even ones ignoring the system proxy (needs the Linker Helper)
linker tun off
linker site list                                                # kinds of sites, own sites, rule lists, everything else
linker site route --category ai --via US                        # ai google streaming social telegram github microsoft apple games ads cn
linker site route --domain openai.com --via auto                # one site and its subdomains; --via off removes it
linker site route --final --via proxy                           # everything no rule matches
linker rulelist add --url "https://.../OpenAI.list" --via US    # subscribe: Surge list, Clash rule-provider, sing-box rule set
linker rule move --from 5 --to 0                                # reorder
linker rule remove --rule "DOMAIN-SUFFIX,openai.com,AI"
linker mode set --mode rule|global|direct
linker node import --text "vless://...#US"                      # links, base64 list or Clash YAML
linker sub add --name airport --url "https://..." --group Proxy
linker settings set --listen 127.0.0.1:7890
linker core start --system-proxy | linker core stop
```

Rule format: `TYPE,VALUE,POLICY`. Types: DOMAIN, DOMAIN-SUFFIX, DOMAIN-KEYWORD, DOMAIN-REGEX,
IP-CIDR, SRC-IP-CIDR, GEOIP, GEOSITE, PROCESS-NAME, PROCESS-PATH, DST-PORT, NETWORK, RULE-SET,
IN-USER, MATCH. Policies are group names, node names, DIRECT or REJECT. A rule for the same
type and value replaces the old one.

## Working rules

- Read `linker status` first. If exit code 6, Linker is not running: ask the user to open it.
- Explain a route (`route explain`) before changing rules, and confirm after.
- Use `--dry-run` for anything you are unsure about.
- Do not stop Linker, close connections, turn off the system proxy or remove nodes and
  subscriptions unless the user asked: it cuts their network.
- Never print subscription URLs or node passwords; `linker node list` masks secrets by default.
- Per-app rules (PROCESS-NAME) see apps that use the system proxy.
