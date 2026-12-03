# Appearance

Settings → **Appearance** sets light, dark or the computer's choice, and the
**Accent colour**: the one colour on top of black, white and grey. It colours
primary buttons, links, switches, the current item and the keyboard focus
ring.

## Accent colours

| Accent | Light mode (RGB) | Dark mode (RGB) |
| --- | --- | --- |
| Mist blue (`mist`, default) | 95 115 134 | 152 174 198 |
| Sage (`sage`) | 94 118 101 | 150 182 158 |
| Mint (`mint`) | 84 120 117 | 142 186 180 |
| Clay (`clay`) | 138 105 88 | 212 170 148 |
| Black and white only (`mono`) | the text colour, 18 18 20 | the text colour, 236 236 238 |

Each accent also has a second tone, `--accent2`: darker than the accent in
light mode, lighter in dark mode. Text drawn on an accent tint (a badge or
chip with `bg-accent/10`, `/15` or `/20`) uses it, because the accent itself
falls just short of 4.5:1 there in light mode.

Before LNK-84 the light accents were lighter (mist 116 140 164, sage 118 148
126, mint 104 148 144, clay 182 138 116) and light text on an accent button
reached only about 3:1. Dark mode and mono are unchanged.

## Contrast

WCAG 2 contrast ratios, rounded down. Normal text needs 4.5:1 (AA), the focus
ring 3:1 against what is around it. The page is `--bg` (light 246 246 247,
dark 10 10 11), the panel (cards, dialogs) `--panel` (light 255 255 255, dark
22 22 24). Button text is `--bg` on the accent. The focus ring is the accent
at 85% opacity over the panel or the page. The tint is the accent at 15% over
the panel (selected states such as the Logs page's level badge). The column
in brackets is for reference only: the UI does not put `text-accent` on a
tint.

| Accent | Theme | Button text on accent | Accent text on panel | Accent text on page | accent2 text on panel | accent2 text on page | accent2 text on tint | (accent text on tint) | Focus ring vs panel | Focus ring vs page |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| mist | light | 4.53 | 4.90 | 4.53 | 6.66 | 6.17 | 5.51 | 4.05 | 3.64 | 3.43 |
| mist | dark | 8.67 | 7.92 | 8.67 | 10.13 | 11.10 | 7.77 | 6.07 | 6.04 | 6.46 |
| sage | light | 4.56 | 4.93 | 4.56 | 6.66 | 6.17 | 5.51 | 4.08 | 3.66 | 3.45 |
| sage | dark | 8.93 | 8.15 | 8.93 | 10.46 | 11.45 | 7.98 | 6.22 | 6.21 | 6.65 |
| mint | light | 4.50 | 4.86 | 4.50 | 6.62 | 6.13 | 5.48 | 4.02 | 3.62 | 3.41 |
| mint | dark | 9.26 | 8.46 | 9.26 | 10.64 | 11.65 | 8.07 | 6.41 | 6.42 | 6.88 |
| clay | light | 4.58 | 4.95 | 4.58 | 6.71 | 6.21 | 5.55 | 4.09 | 3.68 | 3.47 |
| clay | dark | 9.40 | 8.58 | 9.40 | 10.65 | 11.67 | 8.06 | 6.49 | 6.51 | 6.97 |
| mono | light | 17.32 | 18.71 | 17.32 | 18.71 | 17.32 | 13.57 | 13.57 | 12.14 | 11.46 |
| mono | dark | 16.77 | 15.31 | 16.77 | 15.31 | 16.77 | 10.20 | 10.20 | 11.25 | 12.10 |

`internal/webui/contrast_test.go` reads the colours from `web/src/index.css`,
fails when a pair drops below its threshold and prints this table with
`go test -v -run TestAccentContrast ./internal/webui`. It also fails when a
component puts `text-accent` on an accent tint.

## Where the choice is kept

The accent colour is a preference of this computer, so Linker keeps it in its
state (`state.json` in Linker's folder, mode 0600), not in the profile: a
profile shared or restored on another computer does not change it. The
desktop app's window and the LAN web UI (a router's web page) read it from
Linker, so they show the same colour. A change made in one window shows in
every other open window on its next status poll, within about 2 seconds (a
hidden browser tab may wait until it is shown again).

Each browser or window also caches the colour, only to paint it before
Linker first answers, so the page does not flash the default.

The first time a window of this version starts, a colour chosen earlier in
that browser (older versions kept it only there) is handed to Linker once,
if Linker has none yet. If Linker already has one, Linker's wins and the
browser's old choice is dropped.

Not affected: the tray or menu-bar icon and menu, and the native parts of the
window (title bar, system dialogs) follow the operating system, not the
accent colour. The phone apps have their own appearance.

Light, dark or system stays a choice of each browser or window: a phone
using the LAN web UI can follow its own dark mode while the computer stays
light.

From the command line and for AI agents:

```bash
linker settings show                 # "accent": "mist", "accent_chosen": false
linker settings set --accent sage --dry-run
linker settings set --accent sage    # mist, sage, mint, clay or mono
```

MCP: `get_settings` and `set_settings` with `accent`. API: `accent` in
`GET /v1/status` and GET/PUT/PATCH `/v1/settings` ([api.md](api.md)).
