# Windows helper transport foundation (LNK-6 M1a)

The helper RPC transport supports local Windows named pipes through pinned
Microsoft/go-winio v0.6.2. The HTTP protocol and core interfaces are shared
with the Unix helper.

The pipe has a protected DACL granting access to its configured owner SID
and LocalSystem. Each accepted connection is checked again using the
kernel-reported client PID and its process-token SID. Credential-query
failures close the connection. Pipe names are restricted to the local,
flat ASCII namespace; the dependency creates the first instance exclusively
and rejects remote clients. The byte-stream listener accepts at most eight
active owner connections and releases capacity when each connection closes.
Clients use anonymous SQOS and the helper does not impersonate them.

Windows tests exercise actual pipe handles, DACL entries, client/server
process identities, a mismatched owner, malformed SID/name input, name
squatting, byte-stream I/O, cancellation and connection limits. The shared
helper HTTP server is tested with a fake core and a temporary home.
Existing Unix sockets and peer-UID checks retain their behavior.

This stage supplies the transport building blocks. Product activation is
in the following SCM/service-installation stage: Windows service paths and
App installer flags are not enabled by this change. In particular, current
CLI callers cannot supply the required Windows owner SID. Before product
clients send private configs, service integration must validate both the
server's LocalSystem token and its SCM process identity. The generic remote
transport alone is not that service-identity policy.

The approved service design keeps one App executable, copies it into a
protected Program Files location and dispatches `--helper-run` before Wails
initialization. Installation/UAC, protected persistent owner configuration,
Windows config-path security and TUN/DNS activation are separate stages;
this transport PR performs no service/driver installation or network changes.
