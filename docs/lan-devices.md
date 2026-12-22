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

A device choice uses an ordinary `SRC-MAC` rule when Linker knows the
MAC from the operating system's neighbor cache. It follows the device across
address changes and combines its IPv4 and IPv6 traffic. Without a MAC, a
choice uses `SRC-IP-CIDR` (`/32` or `/128`). Device rules come before site,
app, category and subnet rules, including ad blocking. Global and Direct
modes set these rules aside. Choices affect new connections.

Existing IP rules keep their original meaning. The page offers **Tie rule to
this device** when that address currently has a known MAC. This explicit
conversion preserves the chosen policy; it refuses if the neighbor identity
has changed since the page was read. No existing rule is converted silently.
**Follow rules** removes that MAC's rules (or the exact IP rules when no MAC
is known), leaving subnet and compound rules intact.

Use the name button beside a device to save a personal label. A label follows
the MAC; without one, it belongs only to the IP address. Clearing the label
restores the name supplied by the core or DHCP, or the address. Naming does
not restart the core.

```sh
linker device setup
linker device list
linker device route --ip 192.168.1.50 --via direct --dry-run
linker device route --mac 02:00:00:00:00:01 --via direct
linker device route --ip 192.168.1.50 --mac 02:00:00:00:00:01 --bind --via direct
linker device route --mac 02:00:00:00:00:01 --via follow
linker device name --mac 02:00:00:00:00:01 --name TV --dry-run
linker device name --mac 02:00:00:00:00:01 --name TV
linker device name --mac 02:00:00:00:00:01 --name ""
```

Routes also accept `proxy`, `auto`, `reject`, a country code, `node:<name>`
or `group:<name>`, as on the Sites page. An explicit MAC works while offline.

## Identity and its limits

Linker reads existing neighbor entries on macOS, Windows and Linux. It sends
no discovery scans, ARP/NDP probes or reverse DNS queries. Only unambiguous
six-byte unicast MAC addresses are used. Snapshots are shared for about one second, with one OS reader at a time.
This computer’s own interface addresses (including TUN) skip client lookup.
A read failure clears identity instead of retaining an older success.
Another subnet, an expired or
incomplete entry, a conflicting address on overlapping networks, or an OS
read failure means **unknown**. A MAC rule then matches nobody; it never
falls back to that device's last IP address. The OS cache itself can lag
network changes, so this is convenient routing, not an authentication or
access-control boundary. A client can spoof a MAC.

Phones often use a private Wi-Fi MAC. It is normally stable per network on
iOS, but can rotate or change with privacy settings. A new MAC is a new
identity: rename it and choose its route again. Linker cannot safely infer
that two different MACs are the same physical device.

The core captures identity when routing a connection, including when it runs
in the Helper. Windows supplies its own passive lookup before sing-box's
native MAC matcher because sing-box's Windows neighbor resolver is a stub.
The Helper advertises passive MAC identity capture independently of its
revision. An older Helper remains usable: the daemon compiles MAC predicates
(including nested conditions and sub-rule tables) to that device's current
neighbor addresses, with a warning to update the Helper. With no known or
retained address, the MAC predicate matches nothing. The daemon checks
relevant bindings every second.
An entry merely expiring or temporarily becoming unreadable keeps its last
known binding on that network, so cache expiration does not cut connections.
New addresses are batched into at most one reload every 30 seconds; an
observed IP takeover by another MAC or a network change removes old bindings
immediately. Unrelated neighbor changes do not reload it. These old-Helper
reloads can briefly interrupt connections. An updated Helper matches MACs
directly and needs no such reload. Cached evidence can lag a change by about
a second (plus one refresh tick for the old Helper); a new address on an old
Helper may wait 30 seconds. Retained addresses rely on observing a takeover
or network change; neither mode is an authentication boundary.

Older Helpers omit MAC traffic metadata, so their statistics remain IP-based.
They may also omit source addresses if they predate the original Devices
feature. The Devices page shows an exact IP rule that currently decides for
a MAC's address as **Address rule**, with its policy and an explicit bind
action; choosing Follow on the MAC does not remove that address rule. If a
device's current addresses have different policies, the page shows Custom and
lists the address-specific choices.

## What the list measures

The list includes clients with traffic, saved names and device rules, plus
DHCP leases in router mode. It does not list every neighbor in the cache.
Local and loopback connections are excluded. IPv4-mapped IPv6 addresses are
normalized. A MAC entry shows its currently known addresses; an offline MAC
entry remains editable without claiming its previous address.

Traffic uses stable `mac:<address>` keys in the existing daily `stats.json`
**devices** dimension. Unknown identities and older usage keep their original
IP keys. Old IP-only totals stay readable as separate address history; they
are never retroactively attributed to today's owner of that address. Thus
new traffic follows one MAC across addresses, while legacy address history
can still appear beside it. An active connection's accounting identity does
not change midway through sampling.

Usage is retained for 90 days with the existing sampling, saving and pruning
schedule and survives app restarts. Old files remain readable. As with app
and line usage, overflowing the closed-history buffer between samples or
stopping abruptly can lose unsampled bytes; a crash can lose unsaved data.

Active counts, last seen and up to five recent connections use live
connections and the existing 1,000-closed-request ring. A device retained
only in usage has no known last-seen time and is marked outside that window.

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

