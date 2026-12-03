# Linker on OpenWrt

Linker runs on OpenWrt routers as a package: a background service that routes the traffic of every device on the LAN by your rules, with nothing to install on the devices. Phones, TVs and consoles just join the Wi-Fi.

Status: first version (command line). Linker's web UI on the LAN, with a login, comes next; until then you manage the router's Linker over SSH with the `linker` command, the same CLI as on a computer. See [the research](research-openwrt.md) for the design and measurements.

## Requirements

- OpenWrt 23.05 or 24.10 (opkg packages).
- 256 MB of RAM or more. 128 MB works with small rule lists.
- About 45 MB of free flash (the package is 15 MB; the program 43–45 MB once installed). Most routers with 128 MB or more of NAND flash have room; 16/32 MB NOR flash routers do not.
- arm64 (aarch64), armv7 or x86-64.
- Kernel modules `kmod-tun`, `kmod-nft-core` and `kmod-nft-nat`, which opkg installs with the package from OpenWrt's feed.

## Install

Download `linker_<version>_openwrt_<arch>.ipk` for your router's CPU from the release (`arm64` for aarch64 routers such as MediaTek Filogic or Qualcomm IPQ60xx, `armv7` for older ARM routers, `amd64` for x86 boxes) and check it against `SHA256SUMS`. Then either upload it in LuCI (System, Software, Upload Package) or:

```bash
opkg update
opkg install /tmp/linker_<version>_openwrt_arm64.ipk
```

The package installs on any CPU, so pick the right file: if it is for another CPU, the install stops with a message saying which file this router needs (remove it with `opkg remove linker` and install that one).

The service starts at once and at every boot. Its data, including the profile, is in `/etc/linker`; it is kept across package upgrades and sysupgrade.

## Set it up

Over SSH, use `linker` as on a computer (`linker --help`):

```bash
linker sub add --name my-subscription --url "https://..." --group Proxy
linker status
```

Then turn on router mode in `/etc/linker/profile.yaml` (`linker profile get` / `linker profile set`, see [Router mode](profile.md#router-mode-gateway)):

```yaml
gateway:
  enabled: true
  interfaces: [br-lan]
```

and let OpenWrt's DNS server forward the LAN's lookups to Linker while it runs:

```bash
uci set linker.main.lan_dns=1
uci commit linker
/etc/init.d/linker restart
```

From then on, every device on `br-lan` goes through Linker's rules. `linker request list` shows each device's requests by its LAN address.

## Settings (/etc/config/linker)

| Option | Default | |
|---|---|---|
| `enabled` | `1` | start at boot |
| `lan_dns` | `0` | dnsmasq forwards the LAN's DNS to Linker while it runs (a file in `/tmp`). When the daemon exits for any reason (stopped, crashed, or procd gave up restarting it) the file is removed and dnsmasq answers from its usual upstream again, so the LAN keeps DNS |
| `dns_server` | `127.0.0.1#1053` | where dnsmasq forwards; matches `gateway.dns_listen` |
| `memlimit` | empty | the daemon's `GOMEMLIMIT`; empty is a quarter of the RAM, between 32 and 256 MiB |

## Service

```bash
/etc/init.d/linker restart     # or stop, start
logread -e linker              # the daemon's log
```

If the daemon exits, procd starts it again and it resumes the core. Stopping the service removes the DNS forwarding, so the LAN falls back to plain DNS.

## Updates and removal

Install a newer `.ipk` the same way; the profile stays. Linker does not update itself on a router and does not look for new releases (the service runs `linker daemon run --no-updates`). `opkg remove linker` stops it and removes the program; `/etc/linker` and an edited `/etc/config/linker` remain until you delete them.
