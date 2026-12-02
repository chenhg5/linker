// Package linkerkit is the Go side of Linker for iOS, bound with gomobile
// into Linkerkit.xcframework (make ios-framework) and linked into both the
// app and its Packet Tunnel extension. See docs/ios-plan.md.
//
// In the app, NewManager runs the daemon (internal/daemon) in process and
// Manager.Call serves its HTTP API without a port; the Swift UI speaks the
// API documented in docs/api.md. The daemon's core is the Packet Tunnel,
// driven over a unix socket in the App Group container with the same
// protocol the desktop uses for the Linker Helper (internal/core/remote).
//
// In the Packet Tunnel, StartTunnel runs only the core (sing-box) with a
// Platform the extension implements: it opens the tunnel interface and
// reports the default network. The tunnel starts from the config the app
// last saved (ConfigFile), so it can start without the app.
//
// The bound API keeps to gomobile's types; structured values cross the
// boundary as JSON.
package linkerkit
