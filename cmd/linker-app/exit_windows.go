package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// exitApp ends the process once the app has quit. Returning from main
// would call ExitProcess, whose DLL teardown can make WebView2 call back
// into Go after the runtime has begun exiting ("exitsyscall: syscall frame
// is no longer valid", #213), so a quit or an update could crash or hang.
// The app's own cleanup is done by now: end the process without that
// teardown.
func exitApp(code int) {
	if logOut != nil {
		logOut.Sync()
	}
	os.Stderr.Sync()
	windows.TerminateProcess(windows.CurrentProcess(), uint32(code))
	os.Exit(code) // not reached
}
