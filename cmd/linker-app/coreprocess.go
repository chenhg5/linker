package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/child"
	"github.com/chenhg5/linker/internal/core/singbox"
)

// coreChildArg runs this executable as the core process.
const coreChildArg = "--core-child"

// coreProcessEnv turns the core process on: a prototype, off by default
// until it has been measured and reviewed (docs/design/core-child-process.md).
const coreProcessEnv = "LINKER_CORE_PROCESS"

// coreProcess is the core in its own process when that is on.
var coreProcess core.Core

// localCore is the core Linker runs itself (not the Helper's): in this
// process, or, with LINKER_CORE_PROCESS=1, in a child it supervises.
func localCore(exe, home string) core.Core {
	if os.Getenv(coreProcessEnv) != "1" {
		return singbox.New()
	}
	sock := filepath.Join(home, "run", "core.sock")
	if len(sock) > 100 { // unix sockets take about 104 bytes
		sock = filepath.Join(os.TempDir(), fmt.Sprintf("linker-core-%d.sock", os.Getuid()))
	}
	c := child.New(func(sock string) *exec.Cmd { return exec.Command(exe, coreChildArg, sock) }, sock)
	// A child that cannot start, or keeps crashing: the core runs here.
	c.FallBackTo(func() core.Core { return singbox.New() })
	coreProcess = c
	return c
}
