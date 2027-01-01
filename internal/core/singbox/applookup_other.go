//go:build !windows

package singbox

// newTCPTable: only Windows reads its table this way. sing-box's lookups
// on macOS and Linux share their reads already.
func newTCPTable() (tcpTableReader, func(uint32) string) { return nil, nil }
