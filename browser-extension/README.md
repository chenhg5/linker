# Linker Profile Launcher (macOS prototype)

A Manifest V3 extension for Dia / Chromium. Each **independent browser profile** uses a fixed local proxy identity. Linker's existing `IN-USER` rules route that identity to one exact node. The launcher opens a website only after a fresh, fail-closed preflight succeeds.

## Install

1. Open Linker and leave its core in **rule** mode.
2. Run `python3 native/install.py`, or double-click `安装本机组件.command`. This copies the extension to `~/Library/Application Support/Linker Launcher/extension` and registers a restricted native messaging bridge for Dia and Chrome. It does not enable a route or change system proxy settings.
3. In the intended Dia profile, open the extension management page, enable **Developer mode**, and choose **Load unpacked**. Select the installed `extension` folder above.
4. Click the extension's toolbar button. Choose a node, name the profile, and enable its route. This adds/replaces one `IN-USER,dia_<profile-id>,<node>` rule at the top of Linker's rules. The rule operation reloads the core through Linker's normal CLI; use the button when ready for that change.
5. Add/edit website cards. Each binds an exact node and optionally a two-letter exit country. Use **Check and open** to launch.

Install the same extension in each genuinely independent Dia profile, then configure each separately. Storage is local to the profile, never `storage.sync`. Profile data-sharing options must not merge the underlying browser contexts. Dia profile integration still needs testing on the user's installation; Chromium tests are not a substitute for that acceptance check.

## What the gate checks

- The configured profile node equals the website's bound node. It never silently changes routes.
- Linker is running in rule mode, its authenticated browser entry is still the expected loopback address, and the profile's `IN-USER` rule precedes all other rule types. Other profile identities may precede it.
- A route explanation resolves to the exact bound node.
- Three to five fresh connections to the website succeed. Defaults: three samples, six seconds per sample, each at most 2500 ms, and max-minus-min latency at most 1000 ms. HTTP 4xx/5xx, timeouts, TLS errors and connection failures block launch. HEAD is used, with a small GET fallback for 405/501. Redirects are limited and retain proxy routing.
- A live Cloudflare trace through that proxy provides the exit IP/country. The real browser profile independently fetches its own trace. Both must agree, and the optional country constraint must match. Rotating-IP nodes may be conservatively rejected.
- The extension still controls the exact browser proxy, non-proxied WebRTC UDP is disabled, and speculative preconnections are disabled.
- Profile settings, Linker configuration and browser proxy are revalidated immediately before opening the tab. A final check older than ten seconds is rejected.

On browser startup or extension reload/update, a previously enabled profile reapplies its saved proxy and privacy settings only when the extension is allowed to control the proxy. It does not take over from a conflicting extension or enterprise policy. The launch gate still verifies the effective settings independently.

Only the final successful path calls `tabs.create` for the website. Errors do not fall back to DIRECT or another node. Native-messaging requests are restricted to snapshot, configure, validate and preflight; there is no arbitrary shell/API passthrough, and the daemon API token never enters browser storage.

## Boundaries

This is a **launcher gate**, not a continuous firewall. It does not intercept manually typed URLs, links opened elsewhere, existing tabs or later network changes. It checks transport availability and configured routing, not account entitlement, successful login, CAPTCHA completion, AI model availability, or every third-party API used after loading. A rejected health check can be caused by a website refusing HEAD/automation or returning 401/403/429; the UI reports that failure. A custom health URL must share the website's origin. Preflight sends read-only network requests before opening a tab, but does not execute page JavaScript.

The WebRTC setting limits non-proxied UDP; it is not a guarantee that every browser/native protocol is covered. Inspect worker, iframe, WebSocket, download, login redirects and restart behavior in the target Dia profiles before relying on them. No TLS interception or custom trust certificate is installed by this package.

**Restore original proxy** clears only settings owned by this extension. It leaves the namespaced Linker rule in place to avoid a global core reload on disconnect. To remove that unused rule later, use Linker's rule management. Disabling/removing the extension also releases its browser settings. The system proxy and its port (for example 10808) are independent of the authenticated `browser_listen` entry and must stay unchanged.

## Develop / verify

No build step or runtime npm dependency is needed. `npm test` runs JS gate and Python bridge checks. Add `LINKER_TEST_BINARY=/absolute/path/to/linker` to also run the real CLI/core integration test; it creates an independent `LINKER_HOME`, synthetic nodes and free ports, preserves the existing OS proxy, and shuts down only its own temporary daemon. Browser integration tests use `playwright-core` (set `PLAYWRIGHT_MODULE` to its module path and `CHROMIUM_EXECUTABLE` to a Chromium-for-Testing binary, or install it locally). Run `npm run test:e2e`. Tests use isolated user-data directories, local synthetic websites/proxies, synthetic credentials and mock Linker CLI state, never the user's real profile, nodes or system proxy.

From the repository root also run `make vet` and `make test` as required by the repository. The desktop app is not changed by this prototype.

Native messaging manifests are registered under the browsers' `User Data/NativeMessagingHosts` directory, following Chromium's user-data path convention. The extension ID is fixed by the public key in its manifest; no private signing key is distributed.
