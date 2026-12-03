# Design: service availability checks (LNK-80)

Status: approved plan, written down before the code. The implementation is split into the PRs at the end.

Many people pick a line for one service: a Netflix library, YouTube Premium in their country, ChatGPT or Claude that refuse some regions. Clash Verge Rev and similar clients have an "unlock test" that asks each service, through each node, whether it works there and in which region. Linker should answer the same question per line, without disturbing what the person is doing and without getting their nodes blocked by the services it asks.

## 1. What it does

- For chosen lines (one, a group's members, or the lines a filter shows) and chosen services, Linker asks each service through that line whether it is available, and in which region.
- Results are kept per line and service and shown on the Lines page; the CLI, API and MCP read and refresh them.
- Checks run only when asked. Nothing runs on its own: not after a subscription update, not on start.

Results per line and service:

| Status | Meaning |
| --- | --- |
| `available` | the service works through this line (with `region` when the service says which) |
| `partial` | it works but limited; Netflix: only Netflix's own titles |
| `blocked` | the service refuses this line or its region |
| `unknown` | the service answered in a way the check does not recognise |
| `error` | no answer: the line failed, timed out, or the service asked to slow down (`rate_limited`) |

## 2. How a check reaches a service

A new optional core interface, next to `core.Fetcher` and `core.Downloader`:

```go
// Prober is implemented by cores that can make one HTTP request through a
// named outbound (node or group) and report what came back.
type Prober interface {
	Probe(ctx context.Context, outbound string, req ProbeRequest) (ProbeResponse, error)
}

type ProbeRequest struct {
	Method          string            // GET or HEAD
	URL             string            // https only
	Header          map[string]string // allowed names only (section 4)
	FollowRedirects bool              // at most 5, https only
	MaxBody         int64             // at most 64 KB
}

type ProbeResponse struct {
	Status   int
	Header   map[string]string // the few the checks read: Location, Content-Type, ...
	FinalURL string
	Body     []byte // capped at MaxBody
}
```

- The request is dialled through the named outbound directly, as `Fetch` is today: it does not go through the person's rules, does not use or reuse their connections (no keep-alive, its own client per check), and changes nothing in the configuration. Open connections are not touched.
- sing-box implements it in `internal/core/singbox`; the dual core and the remote core (Linker Helper) pass it on, the latter over its existing control channel like `Fetch`.
- Linker must be on; otherwise the check answers `unavailable` ("turn Linker on first"), as locating nodes does.
- No cookies, no stored credentials, no authorisation: each request starts clean, and responses' cookies are dropped.

## 3. What to check: the target list

The services and how to read their answers are data, not code, so a service that changes its pages can be followed without a release.

A built-in list (`internal/unlock/targets.yaml`, embedded) holds the first services: **Netflix** (full library or own titles only), **Disney+**, **YouTube Premium**, **ChatGPT**, **Claude** and **Gemini**.

```yaml
version: 1
targets:
  - id: netflix
    name: Netflix
    category: streaming          # streaming | ai
    steps:                       # tried in order; the first step whose rules decide, decides
      - request: {url: "https://www.netflix.com/title/81280792"}   # a title licensed from others
        rules:
          - {status: [200], result: available, region: {from: final_url, pattern: "netflix\\.com/([a-z]{2})(?:-[a-z]{2})?/title"}}
          - {status: [404], next: true}                            # not licensed here: try an own title
          - {status: [403], result: blocked}
      - request: {url: "https://www.netflix.com/title/80018499"}   # a Netflix original
        rules:
          - {status: [200], result: partial}
          - {status: [403, 404], result: blocked}
    region:                      # when a rule above found none
      - {request: {url: "https://www.netflix.com/"}, from: body, pattern: "\"countryCode\":\"([A-Z]{2})\""}
```

- A rule matches on `status` (list), `body` (a regular expression on the first 64 KB), `header` (name and expression), `location` or `final_url` (expressions). It sets `result` and may take `region` from a capture, or says `next` to go on to the next step.
- AI services that answer the same page everywhere and refuse by region use `supported_regions`: the region comes from the service's own `/cdn-cgi/trace` (`loc=`), and a region outside the list is `blocked`.
- Whatever matches no rule is `unknown`; Linker never guesses.
- Regions are ISO 3166 codes in capitals.

**Updating the list.** `linker unlock update` (and the API) downloads a newer list:

- Default address: this repository's raw `internal/unlock/targets.yaml` on `main`. It can be set to another address, which must be `https`.
- At most 256 KB, read strictly: unknown keys, a different `version`, an invalid expression, or anything section 4 does not allow, and the whole list is refused, keeping the one in use.
- Kept in the Linker home (`unlock-targets.yaml`, 0600). When it is missing or unreadable, the built-in list is used. `linker unlock list` says which list is in use and its date.

## 4. Limits on what a list may make Linker do

A list from the network decides which addresses Linker visits through the person's lines, so it is held to what a check needs and no more:

- Methods: `GET` and `HEAD` only. No request bodies.
- URLs: `https` only, a host name (no IP addresses, no `localhost`, no private or link-local names), port 443. Redirects are followed only to `https` and at most 5 times.
- Headers: only `User-Agent`, `Accept`, `Accept-Language` and `Referer`. No `Cookie`, `Authorization` or any other.
- At most 8 steps per service, 3 requests per region lookup, 30 services per list, 64 KB read per answer, 10 s per request.
- Regular expressions are Go's (RE2: no catastrophic backtracking), at most 512 bytes each.

The built-in list obeys the same limits; a test checks it.

## 5. Not getting lines blocked

The services do not like many quick requests from one address. Linker spaces them out:

- At most 4 requests at once overall, and at most 2 at once to the same service, with 300–800 ms (random) between two requests to the same service.
- A service that answers `429` (or the target's own "slow down" rule) is not asked again in that run; its remaining checks report `error` with `rate_limited` ("try again later").
- A result is reused for 6 hours. Checking again before that needs `force`, and even then a line and service checked in the last 10 minutes are not asked again (the cached result comes back).
- One run checks at most 100 lines; more are refused with a clear error.

## 6. Results and cache

`unlock.json` in the Linker home (0600): for each line and service, `status`, `region`, `checked_at` and, for errors, a short `error` (the kind of failure; never an address or a secret). Results for lines that no longer exist are dropped when the file is next written. It survives restarts.

## 7. API, CLI, MCP

| | |
| --- | --- |
| `GET /v1/unlock` | the services (`id`, `name`, `category`), the list in use (`source`: `builtin` or the address, `updated`), and the cached results by line: `{line: {service: {status, region?, checked_at, error?}}}` |
| `POST /v1/unlock/check` | `{"nodes"?, "group"?, "targets"?, "force"?}` (nodes, or a group's members, else every line; targets default to all). Runs the checks and returns the results of those lines, plus `skipped` (cached and not due) and `rate_limited` services. `unavailable` when Linker is off, `invalid` for more than 100 lines |
| `POST /v1/unlock/update` | `{"url"?}`: download and switch to a newer list (section 3), or say why it was refused |

- CLI: `linker node unlock [--node X]… [--group G] [--target netflix]… [--force]`, `linker unlock list`, `linker unlock update [--url]`. Output: one line per node, its services and regions.
- MCP: `get_unlock` (cached results) and `check_unlock` (runs checks; the description says it asks third-party services through the chosen lines, and to check only what the person asked about).
- `GET /v1/nodes` does not change; the Lines page reads `GET /v1/unlock`.

## 8. Lines page

- Each line shows the services it was checked for as small tags: "Netflix US", "Netflix · own titles", "ChatGPT", with the same quiet style as the existing source tags. A blocked service is shown struck or dimmed ("Claude ✗"); hover gives the time of the check. Lines never checked show nothing.
- A **Check services** action in the toolbar checks the lines the current filter shows (all services), with progress, and can be stopped.
- The first time it is used, one line under the toolbar says that checking visits these services through the selected lines (no dialog). It is remembered on this device.
- The filters get "Works with: service", which keeps lines whose last result for that service is `available` or `partial`.

## 9. Privacy

- A check visits the services in the list (Netflix, Disney+, YouTube, OpenAI, Anthropic, Google) through the chosen lines. The services see the line's address and a plain browser-like request, nothing of the person's: no cookies, accounts or history.
- Updating the list contacts the list address (by default GitHub) directly, like updating a rule list.
- `docs/privacy.md` gets a section saying this, and the Lines page's one-line note links to it.

## 10. Tests

- Offline only. The engine is tested against `httptest` servers that answer as each service does in each case (available with region, own titles only, blocked, redirect to an "unavailable" page, `429`, a timeout, an unrecognised page). The built-in list runs against those fixtures.
- Daemon tests use a fake `Prober` that sends each request to those servers; they cover limits (concurrency, spacing, `429` stopping a service, cache and `force`, the 10-minute floor, 100 lines), the cache file mode, and that a refused list keeps the old one.
- `internal/core/singbox`: `Probe` through a direct outbound to a local server (headers allowed and dropped, redirects, body cap).
- The list loader: every limit in section 4, and the built-in list passing them.
- ui-smoke: tags shown from cached results, the first-use note once, the filter, and no sideways scrolling at 860 and 1100.

## 11. Implementation (one PR each)

1. This document.
2. `core.Prober` (sing-box, dual, remote), `internal/unlock` (list, loader, engine, limits, cache), the daemon service, API, CLI, MCP, docs (`api.md`, `privacy.md`, a user section), tests.
3. The Lines page: tags, Check services with progress and the first-use note, the filter, i18n, ui-smoke, screenshots.
