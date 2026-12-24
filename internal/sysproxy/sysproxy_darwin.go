package sysproxy

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

var system = networkSetup{run: networksetup}

func networksetup(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/networksetup", args...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	}
	if err != nil && adminRequired(code, text) {
		return "", fmt.Errorf("networksetup %s: %w: %s", args[0], ErrAdminRequired, text)
	}
	if err != nil {
		return "", fmt.Errorf("networksetup %s: %v: %s", args[0], err, text)
	}
	return string(out), nil
}

func enable(host string, port int) error { return system.enable(host, port) }
func disable() error                     { return system.disable() }
func disableAt(servers ...string) error  { return system.disableAt(servers...) }
func get() (Status, error)               { return system.get() }
