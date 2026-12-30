package singbox

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const (
	tcpTableOwnerPIDConnections = 4  // TCP_TABLE_OWNER_PID_CONNECTIONS
	tcpRowSize                  = 24 // MIB_TCPROW_OWNER_PID: six DWORDs
)

// newTCPTable reads the IPv4 TCP connections with their processes. The
// buffer is kept between reads and grows as needed, so a read is one system
// call: asking for the size first takes as long as reading the rows (#627).
func newTCPTable() (tcpTableReader, func(uint32) string) {
	if procGetExtendedTCPTable.Find() != nil {
		return nil, nil
	}
	buf := make([]byte, 64<<10)
	return func(each func(tcpRow)) error {
		for range 8 {
			size := uint32(len(buf))
			r, _, _ := procGetExtendedTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)),
				0, windows.AF_INET, tcpTableOwnerPIDConnections, 0)
			switch windows.Errno(r) {
			case windows.ERROR_SUCCESS:
				parseTCPTable(buf, each)
				return nil
			case windows.ERROR_INSUFFICIENT_BUFFER:
				// Room to spare: the table grows between the calls.
				buf = make([]byte, max(int(size), len(buf))*3/2)
			default:
				return os.NewSyscallError("GetExtendedTcpTable", windows.Errno(r))
			}
		}
		return errors.New("GetExtendedTcpTable: the table keeps growing")
	}, processPath
}

// parseTCPTable reads a MIB_TCPTABLE_OWNER_PID: a count, then rows of
// state, local address and port, remote address and port, and process.
// Addresses and ports are in network byte order.
func parseTCPTable(b []byte, each func(tcpRow)) {
	n := int(binary.LittleEndian.Uint32(b))
	b = b[4:]
	for i := 0; i < n && len(b) >= tcpRowSize; i++ {
		addr := func(at int) netip.AddrPort {
			return netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[at:at+4])), binary.BigEndian.Uint16(b[at+4:]))
		}
		each(tcpRow{local: addr(4), remote: addr(12), pid: binary.LittleEndian.Uint32(b[20:])})
		b = b[tcpRowSize:]
	}
}

// processPath is a process's executable as sing-box names it
// (common/process/searcher_windows.go), or "".
func processPath(pid uint32) string {
	if pid == 4 {
		return ":System"
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}
