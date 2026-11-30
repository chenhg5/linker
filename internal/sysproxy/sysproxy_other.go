//go:build !darwin && !windows

package sysproxy

func enable(string, int) error { return ErrUnsupported }
func disable() error           { return ErrUnsupported }
func get() (Status, error)     { return Status{}, ErrUnsupported }
