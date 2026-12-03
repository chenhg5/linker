# linker:// links

The Linker app opens `linker://` links, so launchers, shortcuts and scripts can
switch the mode, choose a line or show a page with one click.

| Link | Does |
| --- | --- |
| `linker://mode/rule`, `linker://mode/global`, `linker://mode/direct` | Switches the mode |
| `linker://select?group=Proxy&member=Japan%2001` | Chooses a line in a policy group (names are URL-encoded) |
| `linker://open` or `linker://open?page=rules` | Shows the window, on a page: `home`, `locations`, `apps`, `devices`, `sites`, `agents`, `settings`, `policies`, `requests`, `stats`, `rules`, `subscriptions`, `overview`, `backups`, `profile`, `audit` |
| `linker://route?site=example.com&via=US&for=1h` | Sends a site through a line for a while, without changing your rules: a [temporary rule](profile.md) that ends by itself. `for` is `1h`, `4h` or `tonight` (until 23:59 local time); `via` is `proxy` (the line chosen on Home), `auto` (the fastest), `direct`, a country code such as `US`, or `node:<line>`. Links cannot remove rules or block sites (`off` and `reject` are not accepted) |
| `linker://install-config?url=<subscription address>&name=<name>` | Adds a subscription: the "one-click import" button of a provider's website (the same form as `clash://install-config`). The address should be URL-encoded; an unencoded one works too (its own `?…&…` parameters after `url` stay part of it). `name` is optional: without it, the address's `#name` or `name=`, else its host. An address you already added is updated instead; a name in use gets a number; it is read every 12 hours. `http` addresses are accepted with a warning that they are not encrypted. The dialog shows the domain as punycode (`xn--…`) when it has non-Latin letters, so a look-alike domain does not pass for a familiar one. An unencoded address cannot carry its own `url=` or `name=` parameter: those are read as the link's (as in Clash Verge Rev) |

## Safety

Any program or web page can open a link, and the system does not say which one
did. So:

- **Only the actions above.** A link with another action, a parameter missing,
  repeated or unknown, or a value too long or malformed does nothing but bring
  the window up. A link may be up to 4096 characters (a subscription address
  in it up to 2048), each other value up to 200. Nothing from the link is written to logs.
- **Changes ask first.** Before a link switches the mode, chooses a line or
  routes a site, the window shows what it wants ("A link from another program
  or web page wants to: Send chat.openai.com through United States until
  21:30") with **Allow** and **Cancel**. The end of a temporary route is fixed
  when the link arrives, so it ends when the dialog said. The dialog
  does not name the sender because Linker cannot know it. Esc cancels; Enter
  does not allow. A pending link expires after two minutes, and a newer one
  replaces it.
- **Don't ask again** is per kind of action, each on its own: mode changes,
  line choices (any group and line, not just the one in that link), or
  temporary routes. **Settings → Links that run
  without asking** lists them, and **Ask again** undoes it.
- **Adding a subscription always asks**, with no **Don't ask again**. The
  dialog shows the subscription's name and the provider's domain, never the
  whole address: it carries the provider's token. The address stays in the
  app (it is not shown in the window, logs or events) and is read only once
  you allow it. Only `http` and `https` addresses up to 2048 characters are
  accepted, without a user name or password in them; names and addresses
  with control or invisible characters (such as U+202E, which reverses the
  text after it) are refused. **Allow** waits a second after the dialog
  changes, so a newer link that replaces the pending one is not approved by
  a click meant for the old one.
- `linker://open` changes nothing and never asks.

## Where it works

- **macOS**: the app registers the scheme in its `Info.plist`. Linker Preview
  uses `linker-preview://` so links never reach the wrong app.
- **Windows**: the app registers `linker://` for the current user each time it
  starts (`HKEY_CURRENT_USER\Software\Classes\linker`). Linker Preview does not.
- **Linux**: the `.deb`, `.rpm` and AppImage desktop entries register
  `x-scheme-handler/linker`. Opening a link while Linker runs hands it to the
  running app; this needs a D-Bus session (any desktop session has one).

### clash:// links

Providers' "one-click import" buttons open `clash://install-config?url=…`.
**Settings → Open clash:// links** (off by default, desktop app only) makes
Linker take them: they work exactly like `linker://install-config` (the
same checks, always asking first), and every other `clash://` action only
brings the window up. Linker never claims `clash://` when it is installed,
so a client already set up keeps its links until you turn this on; turning it
off gives them back to the app that had them.

- **Windows**: `HKEY_CURRENT_USER\Software\Classes\clash` points at Linker
  while it is on; the command registered there before is put back when it is
  turned off (a machine-wide handler comes back by itself).
- **Linux**: `xdg-mime default dev.linker.app.desktop x-scheme-handler/clash`;
  the previous default is put back. The `.desktop` file does not list
  `clash`, so Linker is not offered for these links while it is off. Not
  available when the `.desktop` file is not installed (an AppImage not
  integrated with the desktop).
- **macOS**: Linker asks Launch Services to make it the handler and puts the
  previous app back when it is turned off. `Info.plist` does not declare
  `clash`. If no app had the links before, macOS keeps Linker as their
  handler after it is turned off; Linker then only brings its window up for
  them.
- Linker Preview does not offer it.

The CLI daemon (`linker daemon run`) does not open links; use the CLI there
(`linker mode set --mode global`).

## Examples

### Terminal

```sh
open "linker://mode/global"            # macOS
xdg-open "linker://mode/rule"          # Linux
start "" "linker://open?page=requests" # Windows (cmd)
```

### macOS Shortcuts and AppleScript

Linker takes these links rather than its own Shortcuts actions or an AppleScript
dictionary: the same short list of actions, the same confirmation, on every
supported macOS version.

- **Shortcuts**: add **Open URLs** with `linker://mode/global`. Pin the shortcut
  to the menu bar or give it a keyboard shortcut.
- **AppleScript**:

  ```applescript
  open location "linker://select?group=Proxy&member=Japan%2001"
  ```

A temporary route for the next hour, from a terminal or a launcher:

```sh
open "linker://route?site=chat.openai.com&via=US&for=1h"
```

### Raycast

Create a **Quicklink** (Raycast → Create Quicklink): name it "Linker: Global",
link `linker://mode/global`. With a query, one Quicklink chooses any line:
`linker://select?group=Proxy&member={Query}`.

### Alfred

Create a **Web Search** (Alfred Preferences → Features → Web Search → Add Custom
Search) with the URL `linker://select?group=Proxy&member={query}` and a keyword
such as `line`, or a workflow with a keyword input connected to **Open URL**
`linker://mode/{query}`.

The first time, Linker asks before the change; tick **Don't ask again** if you
use the shortcut often.
