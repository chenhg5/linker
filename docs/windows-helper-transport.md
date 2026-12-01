# Windows helper foundation (LNK-6 M1)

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

Product endpoints additionally require the SCM configuration to specify the
fixed Program Files executable, the exact helper-run arguments, an isolated
service process and LocalSystem. Before writing HTTP bytes, the client checks
the connected pipe server PID against the running SCM process PID and holds
a process handle while checking its protected image path. The service grants
its owner only `PROCESS_QUERY_LIMITED_INFORMATION` for this check, without
token, memory, duplication or termination rights. SCM queries use read-only
rights. The generic transport used by isolated tests is not this
service identity policy.

The single App executable dispatches `--helper-run`, `--install-helper` and
`--uninstall-helper` before app-home/profile/logging, singleton checks or Wails.
Service mode only accepts SCM launch as SYSTEM from the protected path. Normal
App operation does not request elevation in M1; the UAC user flow follows in M3.

An administrator terminal can explicitly run the App with `--install-helper`.
It copies itself to `%ProgramFiles%\Linker\LinkerHelper.exe` and registers
`LinkerHelper` with automatic startup and five-second restart recovery.
The preview build uses `LinkerHelperPreview.exe`, service `LinkerHelperPreview`,
its own pipe and `%ProgramData%\Linker\HelperPreview`. The stable data leaf is
`%ProgramData%\Linker\Helper`. Windows known-folder APIs supply these roots;
environment overrides, custom labels and owner-home arguments are rejected.

The installer takes the SID and profile directory from its account token;
an optional `--owner-sid` must match that account after elevation. Standard
accounts cannot install. Owner configuration, cache and logs are private to
SYSTEM and Administrators. Installed objects are owned by Administrators
rather than the installing account, preventing its normal token from changing
their DACL. Users can read/execute the App copy. Existing writable objects or
reparse points are rejected. The service object itself is also owned by
Administrators and gives normal Users only query/read-control rights.
Directory handles exclude delete sharing during
install/use. `install.lock` serializes installation; after an interrupted
installer, an administrator must inspect/clear the lock and `.previous`/`.new`
artifacts before retrying. The installer does not silently erase recovery files.

An upgrade waits for SCM STOPPED and process exit, stages the executable and owner config,
keeps protected rollback files and checks pipe/version health after starting.
Failure restores the old files and restarts a previously running service.
Uninstall stops/deletes only the selected service and removes its executable
and private leaf; shared parents, the other flavor and user profiles remain.
The App image/GUI/version-resource checks establish consistency, not publisher
trust; code signing is covered in [windows-build.md](windows-build.md).

`linker helper status` reports installation, answering, core state and Linker
version. **M1 refuses every core Check/Start before sanitization**: there is no
SYSTEM proxy/TUN execution yet. The service starts idle and only exposes the
existing status protocol. Windows path authorization and TUN/DNS are M2;
the normal App keeps reporting enhanced mode unavailable. No physical adapter
DNS, system proxy, driver installation or user proxy profile is changed by
this milestone. `helper run/install` in the separate CLI remains Unix-oriented;
the Windows payload must be the App, not the CLI.

Tests also cover protected DACL decisions, junction rejection, owner config,
stable/preview isolation, environment spoofing, service account/path/argument
rejection, the stopped-before-replace requirement and the M1 config gate.
Windows CI runs these tests. Administrative lifecycle and TUN tests on the
owner's machine are separate, supervised checks; cross compilation alone
does not validate service installation or recovery.

Security references: Microsoft's [service access rights](https://learn.microsoft.com/en-us/windows/win32/services/service-security-and-access-rights)
and [QueryServiceStatusEx PID validity rules](https://learn.microsoft.com/en-us/windows/win32/api/winsvc/nf-winsvc-queryservicestatusex).
