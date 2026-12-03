# Configuration backup and restore

Open **Settings → Backup & restore** to download one `.linker-backup.json`
file, preview a file, or return to a local recovery point. The file contains
profile settings, nodes, subscription definitions, site/app/device rules,
groups, nicknames, network policies and your personal group choices.
It does not contain downloaded subscription/rule-set caches, `cache.db`,
logs, traffic, tokens, Helper recovery journals, or the update handoff state.

## Export

**Include node credentials, subscription and module addresses** is off by default.
A public export normalizes share links to structured nodes and omits their
credentials (passwords, UUIDs, SSH private keys and passphrases, WireGuard
private and pre-shared keys, ShadowTLS passwords), transport authentication
parameters, REALITY key/ID fields, the same secrets in the nodes an override
adds and the `transport.headers` values of override patches,
subscription/rule-set URLs, module addresses, DNS policy server addresses and other configured URLs. URLs can contain access
credentials in paths as well as queries. The file still contains configuration
names, server addresses, rules and network-policy matches.

Selecting the option creates an **unencrypted sensitive file** containing
credentials and URLs. Store it privately. Full local recovery points can also
be downloaded; they use the same export option, which defaults to public.

CLI exports create a new file with mode `0600` and refuse an existing path
or stdout. Browser downloads use the browser's file-saving and OS permissions;
Linker's local recovery-point files are always created with mode `0600`.

```sh
linker profile backup --file ./public.linker-backup.json
linker profile backup --file ./private.linker-backup.json --include-secrets
linker profile backup --file ./test.json --dry-run
```

## Preview and apply

Choose a file or **Preview restore** on a recovery point. The preview shows
added, removed, modified and reordered configuration, with credential/URL
values hidden. Rule differences use a longest common subsequence to show only
added/deleted lines with their original/target line numbers, including moves
as a deletion and an addition. Merely previewing changes no configuration or cache files.
When subscription metadata is unavailable or a subscription's address changed,
preview makes bounded read-only requests to validate the saved group choices.
It holds those results only in memory until confirmation. Offline or unusable
required subscriptions are named and block application.

A public file intentionally cannot restore missing credentials. Omitted node
fields can only be filled from a matching current public node identity;
changed servers/transport identities do not receive another node's credentials.
Override secrets are filled from the current override of the same name (an
added node by name and identity, patch headers by position and match). Public
files made before SSH, WireGuard and ShadowTLS keys were left out still
restore; they carry those keys in the clear.
Subscription and other URLs are filled only when their omission fingerprint
matches a current value. Missing entries are listed by name. Export again on
the source device with **Include credentials** selected, or resolve the missing
resources and preview again. Empty strings or `***` are never installed as
replacement credentials.

**Confirm and apply** requires the exact preview, which expires after ten
minutes. A profile or personal group-choice change invalidates it. The daemon
revalidates, durably saves a full recovery point, and only then saves the
configuration and reloads an already running core. A stopped core remains
stopped. Rebuilt subscription metadata is saved only after confirmation; it
is not part of the backup document.

The system-proxy on/off state, enhanced-mode on/off state, login item, current
network overlay and update handoff fields are not restored from the file.
The current network's policies continue to apply over your restored personal
settings. If the enabled system proxy's configured listener changes, its
address follows that listener; the switch is not toggled. Browser-local
appearance and language preferences are also outside this configuration file.

If the configuration was saved but a core reload failed, the result explicitly
reports that partial outcome and retains the recovery point. Use the recovery
history after correcting the cause. A failed recovery-point write blocks the
configuration change.

```sh
linker profile restore --file ./private.linker-backup.json
# Review the redacted changes and the preview ID printed by that command.
linker profile restore --apply --preview <preview-id> --dry-run
linker profile restore --apply --preview <preview-id>
```

Do not pass a file again in the apply call: the reviewed candidate is held by
the daemon, and configuration-version checks prevent applying a stale preview.

## Automatic recovery history

`<Linker home>/backups/` belongs to that home, including `--home`, Preview and
test homes. The directory is `0700`, and the ten newest complete snapshots
are `0600`. These **full local snapshots contain credentials** so rollback can
recover the old configuration. Lists show only metadata. Only completed files
enter the list; failed writes never cause existing recovery points to be
removed. A newly saved point is finalized before the oldest are pruned.

Recovery points precede Surge and Clash imports, whole-profile replacement, backup
imports, rollback itself, and bulk rule edits. Rule mutations involving at
least two logical edits are also detected at the common apply boundary using
line-based LCS. Single additions, removals, replacements and moves do not
consume the recovery history merely because later line positions shift. Invalid
or unchanged configuration and dry runs do not create points. Small routine
settings changes and transient group/network selections are not a separate
backup collector.

```sh
linker profile list-backups
linker profile restore --backup <backup-id>
linker profile restore --apply --preview <preview-id>
linker profile backup --backup <backup-id> --file ./point.json
```

Bulk editors should call
`Service.ChangeProfileWithBackup(reason, dryRun, change)` with a non-sensitive
reason label and a callback that mutates only the supplied profile clone.
The helper holds the service lock across clone, validation, snapshot and apply.
The callback must not call another Service method or acquire its lock.

## Format and API

The version-1 JSON envelope has `format: "linker-backup"`, `version`, creation
time, `includes_secrets`, a random omission salt, the typed `profile`, personal
`selected` choices, `modules` (each module's name, switch, address, interval,
via, content and skipped parts, in list order) and an omission manifest. A
public export leaves module addresses out (omission kind `module`); a restore
on the same computer fills them in again, elsewhere the module is restored
without its address (warning code `module_no_address`) and is no longer
updated. A file without `modules` (made before modules were kept) leaves the
current modules as they are. The restore preview lists modules added,
removed, changed and reordered (section `modules`). Backups made by v0.3.7 or later include
modules, and Linker versions before v0.3.7 cannot read them. It has no filesystem paths or
runtime-state import fields. Unknown envelope fields/versions and files over
8 MiB are rejected. This is a configuration backup, not a filesystem archive.

API endpoints use the existing authenticated loopback contract:

- `POST /v1/profile/backup`: `{include_secrets?:false, backup_id?:string}` →
  `{data,filename,includes_secrets}`. The caller saves `data` to a file;
  CLI tools return only safe path/option metadata to their terminal.
- `GET /v1/profile/backups` → `{backups:[{id,created_at,reason,includes_secrets,size}]}`.
- `POST /v1/profile/restore/preview`: `{data}` or `{backup_id}` →
  `{preview_id,base_revision,expires_at,changes,issues,warnings,can_apply,includes_secrets}`.
  Differences contain only redacted `before`/`after` text.
- `POST /v1/profile/restore`: `{preview_id,dry_run?:false}` → the usual Change,
  plus `backup_id` and optional `reload_error`. Applied-but-reload-failed is
  distinguished from a rejected restore. Requests accept IDs, never server paths.

MCP exposes `export_profile_backup`, `list_profile_backups`,
`preview_profile_restore` and `restore_profile` with the same fields.

Preview responses also include `issue_details` and `warning_details` arrays of
`{code,params?}` for localized clients. `params.name` identifies a missing
resource without copying credentials. The legacy English `issues`/`warnings`
remain for CLI/MCP compatibility. Restore results include `warning_details` too.
UI clients suppress codes already explained beside their controls (`preserve`,
`missing_hint`, `subscription_checked`, `reload_failed`). Rule differences carry
`line`; section/kind/line and setting keys are presentation-independent labels.

## Migrate from another application

Use **Migrate from Surge / Clash** on this page, in Home's first-run guide, or on Home's welcome screen. Detection
is read-only and returns metadata rather than source contents. Preview before
importing; the existing Surge/Clash import transaction saves one recovery point
first. Dry runs, invalid previews and unchanged imports do not create recovery
points. A changed source file requires another preview. See
[local application migration](profile.md#migrate-from-an-installed-proxy-application).
