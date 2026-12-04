# Privileged Helper configuration subset

The Helper accepts an explicit subset of sing-box **v1.14.6**, defined in
`internal/helper/config_policy.go`. This policy applies to macOS/Linux Helpers
and to Windows config sanitization. **Windows core Check/Start remains disabled**;
this policy alone does not authorize enabling it.

Every config object and array is checked before any referenced input is opened.
Unknown fields, noncanonical field aliases, unsupported component types and
nested objects in scalar/listable data are rejected, rather than silently
removed. Recursive logical rules have a bounded nesting depth. The core still
checks exact scalar types, required fields and network semantics afterward.

The subset covers Linker's desktop/TUN/gateway compiler output: its local
listeners, supported proxy protocols and groups, WireGuard endpoints, DNS and
route rules. The isolated Linux TUN acceptance server's basic Shadowsocks
inbound is also explicitly supported. Arbitrary upstream options are not an extension mechanism. ACME,
certificate providers/directories, Tailscale/Tor state, NTP/system-clock writes,
network namespaces, external executables, unreviewed services and other disk
writers are unsupported, including fields without a `_path` suffix.

Known compatibility fields remain explicitly managed: log output is removed,
cache storage is forced into the Helper directory, and external dashboard paths
and downloads are removed. Unknown experimental components are rejected.
Core-managed system-proxy changes are forbidden. HTTP transport headers are
scalar/listable application data, so keys such as `certificate_path` do not
become filesystem inputs. TLS/SSH/certificate and rule-set input paths still
pass through the existing input authorization/private-copy machinery; remote
rule sets' `initial_path` is an input too.

Shadowsocks accepts only the built-in `obfs-local` and `v2ray-plugin` options
reviewed here. SIP003 options have an independent key allow-list and a 64 KiB
limit, including escaped key/separator handling. In particular `cert` becomes
a hidden TLS file input in v2ray-plugin and is rejected; inline `certRaw` remains
available. Errors do not include option values.

Changing the embedded sing-box version must fail the policy pin test until the
subset and its consumers have been reviewed. Compiler/core contract tests run
default and rich protocol/TUN fixtures through this filter as well as the core.
Negative tests inject an unknown field at every options object in a nested
fixture and verify rejection before the input reader is called.

Remaining Windows M2a gates include pre-I/O path rejection, verified client-token
AccessCheck, handle-based identity/ancestry and private copies, IPC identity and
strict RPC dispatch. The broader filesystem-consumer inventory and bounded
HTTP(S)-only test/download policy remain separate review work. This config
subset is not a general filesystem sandbox or a completed Windows authorization
boundary; implicit OS trust-store/resolver/process reads still exist.
