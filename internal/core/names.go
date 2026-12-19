package core

// Names the compiler (internal/compile) writes into sing-box configs and
// the embedded core and the Linker Helper read back. They live here, not
// in internal/compile, so the Helper does not depend on the compiler: the
// Helper's revision (internal/helperrev) covers only code that runs in it.
// internal/compile defines its names as these (TestSharedNames).
const (
	TagDNSIn     = "dns-in"
	TagDNSDirect = "dns-direct"

	// TUNIPv4Address and TUNIPv6Address identify Linker's own tunnel.
	TUNIPv4Address = "172.19.0.1"
	TUNIPv6Address = "fdfe:dcba:9876::1"

	// DNS servers a DHCP server falls back to in enhanced mode (#290):
	// AliDNS answers fast in mainland China, Cloudflare elsewhere; both
	// are asked at once, so the nearer one wins.
	FallbackDNS1 = "223.5.5.5"
	FallbackDNS2 = "1.1.1.1"

	// Linker's own sing-box outbound types, which only the embedded core
	// registers.
	TypeLoadBalance  = "linker-load-balance"
	TypeFallback     = "linker-fallback"
	TypeSmart        = "linker-smart"
	TypeTailscaleDNS = "linker-tailscale-dns"
	// TypeDNSFallback asks its first server, and its other servers when the
	// first does not answer in time (core/singbox dnsfallback.go).
	TypeDNSFallback     = "linker-dns-fallback"
	TypeTailscaleDirect = "linker-tailscale-direct"

	// Deferred DIRECT resolves only after the route matcher has chosen
	// DIRECT.
	TailscaleResolveDirect = "direct"
	TailscaleResolvePolicy = "policy"

	// Load-balance strategies, as the outbound takes them.
	StrategyRoundRobin        = "round-robin"
	StrategyConsistentHashing = "consistent-hashing"

	// PolicyDirect is the DIRECT policy's name.
	PolicyDirect = "DIRECT"
)
