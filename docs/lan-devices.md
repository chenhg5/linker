# LAN proxy devices

The **Devices** page lets another device use this Mac's HTTP or SOCKS5
proxy and shows the clients that have used it. Sharing the proxy port
needs no enhanced mode. For devices that cannot use a proxy (consoles,
TVs, apps that ignore it, UDP), [gateway mode](#gateway-mode) makes this
computer their gateway.

## Connect a device

1. Connect the Mac and the other device to the same trusted network.
2. Open **Devices** and turn on **Allow LAN access**. Start Linker on the
   Home page if the proxy is stopped.
3. Choose this Mac's IP address on that network. Enter that address and the
   displayed port in the other device's manual HTTP proxy settings, or
   SOCKS5 settings if supported. HTTP and SOCKS5 share the same port.
4. Keep the device's gateway and DNS settings unchanged.

The QR code contains only `IP:port` (IPv6 addresses are bracketed). It
helps copy the connection details; it is not an automatic configuration
profile and contains no credentials. Setup details are hidden until
`allow_lan` is enabled. Addresses are interface candidates, not a test of
reachability. If a device cannot connect, check the Mac firewall and
router client isolation. The Mac must remain awake and connected.

Only traffic sent to this proxy uses Linker. Games, consoles, and apps
that ignore manual proxies need [gateway mode](#gateway-mode), especially
for UDP.

## Profile and rules

```yaml
listen: 127.0.0.1:7890
allow_lan: true
tun: false
rules:
  - SRC-IP-CIDR,192.168.1.50/32,Proxy
  - MATCH,Proxy
```

`allow_lan: true` makes the existing mixed proxy listen on `::` at the
configured port. The shared listener currently requires no password;
only enable sharing on networks you trust. It does not expose Linker's
control API or its local authenticated browser proxy. Disabling sharing
restores the profile's `listen` host. If that host is already a wildcard
or LAN address, adjust it to loopback in Settings to restrict access.

A device choice writes an ordinary `SRC-IP-CIDR` rule, `/32` for IPv4 or
`/128` for IPv6, at the top of the rule list. This device choice takes
precedence over existing site, app, category and subnet rules, including
ad-blocking rules. Global and Direct modes set these rules aside. Choices affect
new connections; they do not forcibly close existing connections.
**Follow rules** removes only that device's exact source-address rules;
it leaves broader subnet and compound rules intact. Rules can also be
edited on the Rules page or in the profile; the Rules page shows device rules
in their own section at the top, and other rules cannot be placed above them.

```sh
linker device setup
linker device list
linker device route --ip 192.168.1.50 --via direct --dry-run
linker device route --ip 192.168.1.50 --via direct
linker device route --ip 192.168.1.50 --via follow
```

Routes also accept `proxy` (the Home page's proxy group), `auto`, `reject`,
a country code, or `node:<name>`, as on the Sites page.

## What the list measures

Clients are identified by their normalized source IP. IPv4-mapped IPv6
addresses are combined with their IPv4 address. Local, loopback, unknown,
and local enhanced-mode connections are excluded. This is a list of
proxy users and configured exact device rules, not a scan of the LAN.
If the core already supplies a device hostname, it is shown; otherwise
the IP is the name. Linker does not issue discovery scans or reverse DNS
queries to obtain names. When enhanced mode runs the core in the Helper,
source metadata requires a Helper built with this feature; an older Helper
may omit source addresses, in which case those clients cannot be listed.

Traffic is an additional **devices** dimension in the existing daily
`stats.json` usage, retained for 90 days with the same sampling, saving
and pruning schedule. Existing files without that dimension remain
readable. Data starts accumulating with this feature; older traffic has
no source attribution. Totals survive app restarts. As with app and line
usage, connections that overflow the core's closed-history buffer between
samples, or bytes after the last sample during an abrupt stop, may be
missed. Unsaved statistics can be lost after a crash.

Active counts, last seen, and up to five recent connections come from
live connections and the existing 1,000-closed-request ring. An inactive
device retained only by usage has no known last-seen time; it is marked
outside the recent request window. Device rules remain editable when
idle. DHCP address changes can split one physical device into multiple
entries, and a reused address can combine different physical devices.

## Gateway mode

Gateway mode makes this computer (macOS, Windows or a Linux desktop) the
gateway of other devices on the LAN. A device whose gateway and DNS are
this computer sends all its traffic, TCP and UDP, through Linker's
enhanced mode, with the same rules, per-device routes and statistics as
proxy clients. Nothing changes on the router: its DHCP keeps handing out
addresses, and only the devices you set up by hand use this computer.

**Only on a network you trust.** There is no password: once it is on,
any device on the same LAN that sets this computer as its gateway goes
through Linker, and through your lines. Turn it off on shared or public
networks.

Turn it on:

1. Turn on enhanced mode (Settings, or `linker tun on`).
2. `linker device gateway on` (`--dry-run` previews it), or the switch on
   the Devices page. `linker device gateway status` shows whether it works
   and the address devices set.
3. On the device, set the IP address manually (an unused address in the
   same subnet), the **router / gateway** and **DNS** to this computer's
   address shown by `status`, and the subnet mask it shows.

While it is on, Linker:

- turns IPv4 forwarding on (macOS `net.inet.ip.forwarding`, Linux
  `net.ipv4.ip_forward`, Windows forwarding on the LAN and Linker
  interfaces only), recording what it was before in
  `forwarding-backup.json`, and puts it back when gateway mode or enhanced
  mode turns off, the core stops or fails, or at the next start after a
  crash. A switch someone else turned off meanwhile is left as it is; a
  failed restore keeps the record so the next start tries again;
- listens for DNS on port 53 of this computer's LAN addresses only. When
  port 53 is taken (another DNS server, Internet Sharing), enhanced mode
  starts anyway, `status` says why DNS is not served, and devices can use
  another DNS server: their queries still pass through this computer;
- refuses traffic entering from non-private source addresses, so a
  computer with a public address never forwards for the internet; on a
  public network (this computer's address is not private) gateway mode
  does not start (`public_network`).

On macOS and Linux the Linker Helper turns forwarding on and off: it
accepts the request only together with a configuration that has a TUN
interface, and only changes the forwarding switch. On Windows the
elevated Linker app does it, per interface. On a Linux router use
[router mode](openwrt.md) (`linker gateway on`) instead; the two do not
mix.

Limits: IPv4 only (devices' IPv6 does not go through Linker; turn IPv6
off on the device or the router if it leaks). The computer must stay
awake and connected: when it sleeps, changes network or Linker stops,
the devices lose their internet until they get their router back. No
DHCP: devices keep their own settings until you change them back.

`status` reasons when it does not work: `needs_tun` (enhanced mode off),
`router_mode`, `offline`, `public_network`, `no_lan_address`,
`core_stopped`, `helper_outdated` (the Helper is too old to turn
forwarding on: `linker helper update`), `forwarding_failed`.

### Keeping the gateway awake

The gateway card has two independent settings, both **off by default**.
They are saved on this computer, outside imported profiles:

- **Keep this computer awake while it is the gateway** prevents idle system
  sleep only while the gateway status is active (core running, enhanced mode
  on, private LAN addresses and forwarding working). The display may sleep.
  macOS uses a process-bound `caffeinate -i -w` assertion, Windows a system
  power-request handle, Linux a logind `idle:sleep` inhibitor FD. Linux without
  logind reports unsupported; a denied inhibitor reports the error without
  stopping the gateway. This does not override an explicit user sleep request,
  the power button or a Mac's closed lid. OS policy, critical battery and
  thermal protection can still force sleep.
- **Keep this Mac awake with the lid closed while it is the gateway** is
  macOS-only and separate from idle sleep. It uses the system-wide
  `pmset disablesleep` switch, through a current Linker Helper. **It can make
  the Mac hotter and use more battery. Never put a running Mac in a bag.**
  The warning is shown next to the switch; enabling idle sleep prevention
  never enables closed-lid operation automatically.

The settings are preferences, not promises that an inhibitor was acquired:
`linker device gateway status` and the card show `enabled`, `held` and the
reason when not held. An older Helper reports `helper_outdated` for the
closed-lid feature; ordinary gateway and idle-sleep control keep working.

```sh
linker device gateway power --keep-awake true --dry-run
linker device gateway power --keep-awake true
linker device gateway power --keep-lid-awake true --dry-run # macOS warning
linker device gateway power --keep-lid-awake true
linker device gateway status
linker device gateway power --keep-lid-awake false --keep-awake false
```

Turning off the gateway or enhanced mode, stopping the core, or quitting
Linker releases the holds. The background watcher also releases a hold when
it notices a lost core or an inactive gateway (within five seconds, apart
from a bounded health check). Even the update handoff
that leaves the core running releases the quitting app's power holds.
Idle inhibitors are process/FD-owned, so a crash releases them as well.

Closed-lid control is an owner-only, connection-bound boolean Helper request.
The Helper checks that its TUN gateway is active; callers cannot supply a
command or a pmset setting. It records the original switch in private
`sleep-backup.json` **before** changing it, then restores it on disconnect,
turn-off, core/Helper stop, uninstall, or the next Helper start after a crash.
If another setting already disabled sleep, Linker leaves it alone and says
`already_disabled`; it does not claim to own that setting. An external change
back to normal sleep is preserved. A failed restore keeps the recovery record
and reports an error so it can be retried. As with any shared boolean system
setting, another program rewriting the same value while Linker owns it cannot
be distinguished from Linker's value. Do not operate competing sleep tools.

### Preview checks on a Mac

Use **Linker Preview and its Preview Helper only**; leave official Linker alone.

1. Record `pmset -g assertions` and `pmset -g | grep SleepDisabled`
   (an absent SleepDisabled key means the system default, 0).
2. With an active Preview gateway, enable only idle-sleep prevention.
   Check for a `caffeinate` **PreventUserIdleSystemSleep** assertion, then
   turn it off and check it disappears. Repeat by force-quitting Preview.
3. Reopen Preview and enable closed-lid control. If SleepDisabled was 0,
   check it becomes 1; disable it or force-quit Preview and check the
   original value returns. If it was already 1, Linker must say it left
   another setting alone. A killed Preview Helper must recover on its next start.
4. On a hard, ventilated surface, keep a phone browsing through Preview's
   gateway, close the Mac lid by hand and check connectivity. Reopen it,
   turn both switches off and confirm the original values. **Never put
   a running Mac in a bag.**

Power-control work runs outside the daemon mutex. Failed acquisition or
release backs off from 5 seconds to 5 minutes, reset by a preference,
gateway or Helper change. An outdated Helper is not asked to acquire again
until its identity changes. A hung sleep-control endpoint does not hold up
status requests or core stop. Sleep-recovery errors do not fail core start
or turn a successful core stop into an error; they remain visible in the
sleep hold's status.

An unreadable recovery record is set aside as `.bad-<time>`, logged and
reported as `recovery_unknown`, without guessing/changing the system setting.
It cannot permanently block the lid switch or uninstall. Check `pmset -g`:
if SleepDisabled is 1, confirm whether another program owns it before deciding
to restore normal sleep (`sudo pmset -a disablesleep 0`). A valid record whose
restore fails is retained for retry.

### Checking on a real device

macOS (Linker Preview) and Windows, with a phone on the same Wi-Fi:

1. Enhanced mode on, `linker device gateway on`; `status` shows active,
   the address and DNS served.
2. `sysctl net.inet.ip.forwarding` is 1 (macOS); `Get-NetIPInterface
   -AddressFamily IPv4 | ? Forwarding -eq Enabled` lists only the LAN and
   Linker interfaces (Windows).
3. Phone: manual IP, gateway and DNS = this computer. A site the rules
   proxy opens, `linker device list` shows the phone and its requests, and
   a per-device route (`linker device route`) takes effect.
4. A UDP app or game on the phone works (QUIC, voice).
5. `linker device gateway off`: forwarding is back to what it was, port 53
   is free (`lsof -i :53` / `netstat -ano | findstr :53`), the phone loses
   its internet until its settings are put back.
6. Gateway on, quit Linker by force (kill the process): at the next start
   forwarding is back to what it was.
7. Gateway on with port 53 taken: enhanced mode still starts and `status`
   gives the DNS error.

