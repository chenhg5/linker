//go:build !linux

// Command bench measures Linker's proxy core against other cores; it runs
// only on Linux (network namespaces). See docs/benchmark.md.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "bench: Linux only (it runs the cores in network namespaces); see docs/benchmark.md")
	os.Exit(2)
}
