//go:build !windows

package main

import "github.com/chenhg5/linker/internal/elevation"

// elevatedTUN is only set by the Windows elevated copy.
var elevatedTUN bool

func applyElevatedArgs(args []string) ([]string, error) { return args, nil }

func installHelperWindows() error { return elevation.ErrUnsupported }

func restartAsAdmin() error { return elevation.ErrUnsupported }
