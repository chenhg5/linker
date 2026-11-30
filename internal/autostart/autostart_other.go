//go:build !darwin && !windows

package autostart

func enabled() (bool, error) { return false, nil }
func set(bool, string) error { return ErrUnsupported }
