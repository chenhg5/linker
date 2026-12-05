package helper

import (
	"net"

	"github.com/chenhg5/linker/internal/localpipe"
)

func listenOwned(o Options) (net.Listener, func(), error) {
	ln, err := localpipe.Listen(o.Socket, o.OwnerSID)
	if err != nil {
		return nil, nil, err
	}
	if o.authenticatePipe {
		ln = newPeerListener(ln, localpipe.MaxConnections, func(c net.Conn) (net.Conn, error) {
			return authenticateWindowsPipe(c, o.OwnerSID)
		})
	}
	// Closing the listener releases the NPFS name; a pipe is not a file to remove.
	return ln, func() {}, nil
}
