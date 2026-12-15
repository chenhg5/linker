package api

// The LAN web UI (`linker daemon run --web-addr`, on a router): the daemon
// serves the UI and the same /v1 API on a second address, where a browser
// signs in with a password instead of sending the bearer token. These
// endpoints exist only there.

// WebState is GET /v1/web/state (no sign-in needed).
type WebState struct {
	// PasswordSet is false until `linker web password` sets one; nobody
	// can sign in before that.
	PasswordSet bool `json:"password_set"`
	SignedIn    bool `json:"signed_in"`
	// PasswordCommand is the command that sets the password for this
	// daemon (with --home when its data folder is not the CLI's default),
	// given while none is set.
	PasswordCommand string `json:"password_command,omitempty"`
	// Session is the new session's id, in the answer to a sign-in: a
	// browser behind a proxy that drops cookies (a myco page) sends it
	// back in the X-Linker-Session header instead.
	Session string `json:"session,omitempty"`
}

// WebLogin is POST /v1/web/login. A right password sets the session
// cookie; wrong ones are slowed down per client address.
type WebLogin struct {
	Password string `json:"password"`
}

// WebPasswordInfo is what `linker web password` reports. It never holds
// the password or its hash.
type WebPasswordInfo struct {
	PasswordSet bool   `json:"password_set"`
	File        string `json:"file"`
	DryRun      bool   `json:"dry_run,omitempty"`
}
