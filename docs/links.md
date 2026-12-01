# linker:// links

The Linker app opens `linker://` links, so launchers, shortcuts and scripts can
switch the mode, choose a line or show a page with one click.

| Link | Does |
| --- | --- |
| `linker://mode/rule`, `linker://mode/global`, `linker://mode/direct` | Switches the mode |
| `linker://select?group=Proxy&member=Japan%2001` | Chooses a line in a policy group (names are URL-encoded) |
| `linker://open` or `linker://open?page=rules` | Shows the window, on a page: `home`, `locations`, `apps`, `devices`, `sites`, `agents`, `settings`, `policies`, `requests`, `stats`, `rules`, `subscriptions`, `overview`, `backups`, `profile`, `audit` |
| `linker://route?site=example.com&via=US&for=1h` | Reserved for temporary site routes; for now it only shows the window |

## Safety

Any program or web page can open a link, and the system does not say which one
did. So:

- **Only the actions above.** A link with another action, a parameter missing,
  repeated or unknown, or a value too long or malformed does nothing but bring
  the window up. Nothing from the link is written to logs.
- **Changes ask first.** Before a link switches the mode or chooses a line, the
  window shows what it wants ("A link from another program or web page wants
  to: Switch Linker to Global mode") with **Allow** and **Cancel**. The dialog
  does not name the sender because Linker cannot know it. Esc cancels; Enter
  does not allow. A pending link expires after two minutes, and a newer one
  replaces it.
- **Don't ask again** is per kind of action: mode changes, or line choices (any
  group and line, not just the one in that link). **Settings → Links that run
  without asking** lists them, and **Ask again** undoes it.
- `linker://open` changes nothing and never asks.

## Where it works

- **macOS**: the app registers the scheme in its `Info.plist`. Linker Preview
  uses `linker-preview://` so links never reach the wrong app.
- **Windows**: the app registers `linker://` for the current user each time it
  starts (`HKEY_CURRENT_USER\Software\Classes\linker`). Linker Preview does not.
- **Linux**: the `.deb` and AppImage desktop entries register
  `x-scheme-handler/linker`. Opening a link while Linker runs hands it to the
  running app; this needs a D-Bus session (any desktop session has one).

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
