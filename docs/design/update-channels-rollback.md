# Update channels and going back a version

Status: design for review. No code yet.

Two features, for one goal: an update must never leave someone worse off.

1. **Channels.** Stable, the default, gets only releases. Beta also gets beta builds, a few days earlier.
2. **Going back.** After an update, one click goes back to the version before it. The previous copy is kept on disk, so going back works even when the new version cannot get online.

## How updates work today

- **Finding a release** (`internal/update`): Linker asks GitHub's `releases/latest`. That endpoint never returns prereleases or drafts, and `latestAPI` refuses them as well. When the API fails, Linker reads `releases/latest/download/SHA256SUMS` and takes the newest tag named in it.
- **Issue test builds:** `prerelease-mac.yml` publishes these with `--prerelease --latest=false` and a suffix (`v0.7.14-tailnet.1`). `Newer` treats a suffixed version as coming before its release, so `v0.7.14` replaces `v0.7.14-tailnet.1`.
- **Installing** (`POST /v1/update/install`): Linker downloads one file to `<home>/updates`, verifies it against `SHA256SUMS`, then the app swaps itself and restarts:
  - **macOS:** `InstallMac` checks the DMG's signature, notarization and bundle ID. A script then moves the old bundle to `Linker.app.old`, copies the new one in and deletes `.old` once the copy works.
  - **Windows:** a single `.exe`, no installer and no service. The new exe, started with `FinishUpdateArg`, waits for the old one to exit, copies itself over it (`swapExe`, which restores the old one on failure) and removes older downloads (`PruneUpdates`).
  - **Linux AppImage:** `InstallAppImage` renames the new file over the old one. A `.deb` or `.rpm` is left to the package manager (`AssetName` returns `""`).
  - **Android:** APKs are on the release page. There is no in-app updater.
  - **iOS:** TestFlight and the App Store. Out of scope here.
- **The Helper** (macOS; Linux with systemd) is reinstalled when its revision (`internal/helperrev`) *differs* from the app's, not only when it is older. Windows has no Helper: enhanced mode restarts the app elevated.

So today the old copy is deleted right after the swap. A bad update can only be undone by downloading an older release by hand, which may be impossible if the update broke the connection.

## Channels

### Marking a beta

- A beta is a GitHub release with `prerelease: true` and a tag `vX.Y.Z-beta.N`, e.g. `v0.8.0-beta.1`.
- Only the `-beta.N` suffix counts. Issue test builds (`-tailnet.1` and the like) stay out of every channel, as now.
- `release.yml` already runs on any `v*` tag. When the tag matches `-beta.[0-9]+$`, it:
  - creates the release with `--prerelease --latest=false`, so `releases/latest` and the stable fallback keep pointing at the last stable release;
  - takes the notes from a `## vX.Y.Z-beta.N` section of `CHANGELOG.md`, or from `## Unreleased` when there is none.
- Every platform is built, signed and notarized exactly as for a release, so a beta can be installed like one.
- Promoting a beta: tag the same commit `vX.Y.Z` and run the normal release. The beta release stays as it is.

### Setting

- **Stored in** `state.json` as `update_channel`: `stable` (default) or `beta`. It belongs to this computer, not the profile, so a restored backup or a synced profile never moves someone to beta.
- **Changed through:**
  - Settings > Version, as a "Get beta versions" switch under the update row. Its note: "Beta versions come a few days before a release and may have bugs. You can go back at any time."
  - `linker settings set --update-channel beta|stable`, and the `update_channel` field in `GET/PUT/PATCH /v1/settings`.
- **Hidden** on Linker Preview (`noUpdates`) and on phones, as the update row is now.

### Choosing a release (`internal/daemon/update.go`, `internal/update`)

- **Stable:** unchanged. `releases/latest`, then the `SHA256SUMS` fallback.
- **Beta:**
  - Linker asks `GET /repos/chenhg5/linker/releases?per_page=20`. It drops drafts and any prerelease whose tag is not `-beta.N`, and takes the newest by version.
  - The fallback, for when the API is blocked: `releases/latest/download/SHA256SUMS` can't see a beta. A small `channels.json` asset on each release lists the newest beta tag (`{"beta": "v0.8.0-beta.2"}`). Linker reads it from `releases/latest/download/channels.json`, then fetches `releases/download/<tag>/SHA256SUMS`. With neither, a beta user still gets stable releases, which is safe.
- **Comparing versions:** `Newer` needs one change. Today two suffixed builds of the same `X.Y.Z` are never newer than each other. The change: `-beta.N` compares by `N`, and the plain `vX.Y.Z` is newer than any of its betas. So a beta user moves `beta.1 → beta.2 → v0.8.0` and then on to `v0.8.1-beta.1`.
- **Switching back to stable** never installs anything by itself. If the running beta is ahead of the latest release, Linker says so ("You have v0.8.0-beta.2; the next release replaces it") and offers going back (below). An update never goes to a lower version unless someone asks.

## Going back

### What is kept

- **What:** one previous version, the one that ran before the last update. "Previous" means the version that was installed, not the newest older release.
- **Where:** `<home>/updates/previous.noindex/`, holding the copy, with `updates/previous.json` beside it. The folder name ends in `.noindex` so Spotlight skips it. On macOS the copy is named `Linker.app.previous`: without the `.app` suffix, LaunchServices doesn't register it, so `linker://` links, Open With, Spotlight, login items and SMAppService never pick the old copy by its bundle ID. Going back renames it to `Linker.app`, which keeps the code signature valid. `previous.json` records:
  - the version, the file name and its SHA-256;
  - the time the update was installed;
  - the id of the backup made just before it.

| Platform | Kept | How | Size |
|---|---|---|---|
| macOS | the old `Linker.app`, as `Linker.app.previous` | `install.sh` moves `Linker.app.old` into `previous.noindex/` instead of deleting it (a rename on the same volume; a copy otherwise) | a universal bundle; measure on a Mac (the DMG is 59 MB) |
| Windows | the old `.exe` | `swapExe` moves the old exe to `previous.noindex/` instead of deleting it | the exe size |
| Linux AppImage | the old AppImage | a hard link (else a copy) made before the new one is renamed in, moved to `previous.noindex/` once it is | 38 MB |
| Linux .deb/.rpm | nothing | the package manager owns the files | none |

- **Disk budget:** only one previous copy. It is replaced by each update and removed 30 days after the update, or at once with "Remove the previous version" in Settings or `linker update rollback --forget`. When the disk has less than about 3× its size free, Linker doesn't keep it and says so in the update's result.
- **Not kept:** the Helper. It is inside the app bundle (macOS SMAppService) or is the same binary (Linux), so it comes back with the app.

### Going back

- **Where people find it:**
  - Settings > Version: "Go back to v0.7.23", shown while a previous copy exists.
  - A Home notice in the first 3 days after an update, when Linker had trouble since the update: the core failed to start, the watchdog restarted it, or the app crashed (#497's guardian relaunched it). The notice offers the same button.
  - `linker update rollback [--dry-run]` and `POST /v1/update/rollback {"dry_run"?}`. The dry run returns the version it would go back to and what would happen to the profile.
- **What it does:** the same install path as an update, with the kept copy as the file:
  - **macOS:** `InstallMac` gains a variant that takes a `.app` instead of a DMG. It runs the same `codesign --verify` and `spctl --assess` checks and the bundle ID check, then the same swap script. The current bundle becomes the new "previous", so going back can itself be undone.
  - **Windows:** `InstallWindows(previous.exe)` as now. It needs a kept exe that understands `FinishUpdateArg`, which every version since #242 does. A previous copy older than that isn't kept, so the button doesn't show.
  - **AppImage:** `InstallAppImage` from `previous.noindex/`.
  - **.deb/.rpm:** no button. Settings links to the previous version's release page and names the command (`sudo apt install ./Linker_v0.7.23_linux_amd64.deb`).
- **Checking the copy:** the kept copy's SHA-256 must match `previous.json`. A copy that fails is removed, and Linker says the previous version is no longer available.
- **No reminders after going back:** Linker records the newer version as `UpdateDismissed`, so the person isn't reminded of it again. A later release still shows up.

### The profile and state

Linker loads `profile.yaml` and `state.json` with plain `yaml.Unmarshal`/`json.Unmarshal`, so an older Linker reads a newer file without error. It ignores fields it doesn't know, but drops them the next time it saves. Linker has no data migrations today: new fields are additions with defaults. Three steps keep that safe:

1. **A backup before every update.** `InstallUpdate` saves a backup with the reason "before updating to vX.Y.Z" (the existing backup store), and its id goes into `previous.json`. This is cheap and also helps when an update goes well.
2. **When going back,** the dry run compares the current profile with that backup:
   - unchanged since the update: nothing to do;
   - changed: the person chooses between "keep my changes" (the older version may drop settings it doesn't know; the list comes from the fields the older version's schema lacks) and "restore the profile from before the update".
   - The CLI takes `--restore-profile` or `--keep-profile`.
   - `state.json` is kept, because it only holds this computer's choices.
3. **A format number for the future.** The profile gets `format: N` (absent means 1). A Linker that finds a higher format refuses to *save* it and asks for the newer version, but still runs it. This guards against future migrations; versions already shipped can't honour it, which is why step 2 exists.

### The Helper after going back

Because the revision check is "differs", not "older", going back is already handled:
- the older app sees the newer Helper as `outdated`;
- with enhanced mode on, `helper_stale` shows and Home offers to update the Helper (`POST /v1/helper/install`), which installs the older app's own Helper.

What changes:
- **The older version handles the Helper when it starts,** as after any update: the newer app quits before the older one runs, so it can't do it itself. On macOS 13+ SMAppService re-registers the bundled Helper; otherwise `helper_stale` offers the update on Home.
- **Password prompts:** on macOS 13+ this needs no password, because SMAppService re-registers the bundled Helper. On macOS 12 and Linux it asks once for the administrator password, as an update of the Helper does today.
- **Windows:** no Helper, nothing to do.

## Phones

- **Android:** no in-app updater. Channels and going back don't apply to it.
- **iOS:** TestFlight is its beta channel, and the App Store controls versions. Out of scope.

## Tests

In CI, on all three systems:
- `internal/update`:
  - `Newer` with betas: `beta.1 < beta.2 < release < next beta`, with tailnet-style builds excluded;
  - picking from a fake `/releases` list: drafts, test builds and betas, in both channels;
  - the `channels.json` fallback;
  - `previous.json` read and write, and the checksum check.
- `internal/daemon`: an httptest GitHub with releases and betas, checking that each channel gets its release.
  - A rollback dry run with a profile changed since the update, and one unchanged.
  - The pre-update backup is made.
  - No previous copy: `not_found`.
  - Low disk: nothing is kept, and the result says why.
- `InstallAppImage` and the Windows `swapExe` keep the previous file. Both are testable with temp files, as `install_linux_test.go` and `install_windows_test.go` do now. The macOS script keeps `Linker.app.old` as `previous.noindex/Linker.app.previous`, checked by running the generated `install.sh` on fake bundles on every system (`TestMacInstallScript`).
- `internal/integration`: `linker update rollback --dry-run` end to end against the fake GitHub, and the CLI schema.
- `ui-smoke`: the Settings channel switch, the "Go back" button with and without a previous copy, and the profile choice.

By hand, before the first beta:
- **macOS:** a real update then a rollback with enhanced mode on, checking the Helper is re-registered with no password on 13+.
- **Windows:** the same, elevated and not.
- **Linux:** an AppImage update and rollback.

## Order of work

Each step is one PR; the first two are useful on their own.

1. Keep the previous copy, and the pre-update backup.
2. `rollback`: API, CLI, Settings and the dry run with the profile choice.
3. The Home notice after trouble.
4. Channels: `Newer`, picking a beta, `channels.json`, the release workflow and the setting.
5. The profile format number.
