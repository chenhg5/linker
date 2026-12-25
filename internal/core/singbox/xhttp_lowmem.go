//go:build with_xhttp && with_low_memory

package singbox

// The iOS Packet Tunnel (with_low_memory, ~50 MiB): XHTTP's buffers are
// capped. Xray's packet-up mode otherwise sends (and holds) uploads of up
// to 1 MB per connection, and its pipes buffer up to 512 KiB each way.
const (
	xhttpLowMemory = true
	// xhttpLowMemoryPost is the largest upload a packet-up post carries
	// (scMaxEachPostBytes, unless the line sets it).
	xhttpLowMemoryPost = 128 << 10
	// xhttpLowMemoryBuffer is each connection's pipe buffer in Xray.
	xhttpLowMemoryBuffer = 64 << 10
)
