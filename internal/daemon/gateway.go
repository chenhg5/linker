package daemon

import (
	"os"
	"runtime"
)

// gatewayAllowed reports whether this daemon may capture a LAN (profile
// gateway): only on Linux, as root, where the core creates the interface
// and the nftables rules itself. Tests replace it.
var gatewayAllowed = func() bool { return runtime.GOOS == "linux" && os.Geteuid() == 0 }
