# Service checks

Which of your lines work with Netflix, Disney+, YouTube Premium, ChatGPT, Claude and Gemini, and in which region? Linker can ask each service through each line. Checks run only when you ask, on Linker for macOS, Windows and Linux (not in the phone apps).

```bash
linker node unlock --node "JP 01"                     # every service through one line
linker node unlock --group Proxy --target chatgpt     # one service through a group's lines
linker node unlock --group Proxy --dry-run            # what would be asked, asking nothing
linker unlock list                                    # the last results, checking nothing
linker unlock cancel                                  # stop the check under way
```

Each line gets one result per service:

| Result | Meaning |
| --- | --- |
| `netflix JP` | works, in that region (when the service says which) |
| `netflix (own titles) US` | works but limited: Netflix shows only its own titles here |
| `claude ✗` | the service refuses this line or its region |
| `gemini ?` | the service answered in a way Linker does not recognise; Linker never guesses |
| `chatgpt ! timeout` | no answer: the line failed or timed out, or the service asked to slow down (`rate_limited`: try again later) |

## Not getting lines blocked

Services do not like many quick requests from one address, so Linker spaces the checks out: at most four requests at once, at most two to the same service, 300 to 800 ms apart. A service that answers "too many requests" is not asked again in that run. A result is reused for 6 hours (a failed one for 10 minutes); `--force` asks again, but never about a line and service checked in the last 10 minutes. One check covers at most 100 lines (pick lines with `--node` or `--group`) and runs for at most 10 minutes, one at a time, and Linker must be on. Checking many lines takes a few minutes. The check goes on if the command that started it is stopped or times out: `linker unlock list` shows the results as they come, and `linker unlock cancel` stops it. When a check is stopped or reaches its 10 minutes, what it had not checked yet is not kept.

Results belong to where a line goes: when a line's server, port, protocol or chain changes (even under the same name), its results are dropped. A new password keeps them.

## What a check sends

A check visits the services in the list (Netflix, Disney+, YouTube, OpenAI, Anthropic, Google) through the chosen line, directly: not through your rules and not on your open connections. The services see the line's address and a plain browser-like request, nothing of yours: no cookies, accounts or history. Only your nodes are checked, never `DIRECT`, so even a list address whose name points at a private address reaches the node's network, not your computer's or your LAN. See the [privacy policy](privacy.md#service-checks).

## The list of services

The services, and how to read their answers, are a list Linker carries (`internal/unlock/targets.yaml`), so a service that changes its pages can be followed without a new Linker:

```bash
linker unlock update --dry-run   # download Linker's newest list and check it
linker unlock update             # switch to it
linker unlock update --url https://example.com/my-targets.yaml
```

A downloaded list is kept in the Linker data folder (`unlock-targets.yaml`) and held to strict limits: GET or HEAD requests to `https` addresses on port 443 only, a few plain headers, no cookies, at most 30 services and 256 KB, and small regular expressions (no repeat above 100, at most 120 compiled steps each and 2000 for the whole list), so a list cannot make a check slow. A list that breaks them is refused and the one in use stays. `linker unlock list` says which list is in use. The format is described in the [design notes](design-service-unlock.md#3-what-to-check-the-target-list).

Agents use the MCP tools `get_unlock` (the last results) and `check_unlock` (asks the services), or `GET /v1/unlock` and `POST /v1/unlock/check` in the [HTTP API](api.md).
