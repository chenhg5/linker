// Package core defines the proxy-core abstraction Linker drives. The
// sing-box implementation lives in core/singbox; other cores (mihomo,
// Xray) can be added behind the same interface.
package core

import (
	"context"
	"errors"
	"time"
)

// ErrNotRunning is returned by operations that need a running core.
var ErrNotRunning = errors.New("core is not running")

// Core is a running proxy engine.
type Core interface {
	// Name identifies the core implementation, e.g. "sing-box".
	Name() string
	// Version is the core library version.
	Version() string
	// Check validates a compiled config without starting it.
	Check(config []byte) error
	// Start runs the config. Starting a running core replaces its config.
	Start(config []byte) error
	// Stop shuts the core down. Stopping a stopped core is a no-op.
	Stop() error
	// Running reports whether the core is up.
	Running() bool
	// Groups returns the live state of every policy group.
	Groups() ([]GroupState, error)
	// Select switches a select group to member.
	Select(group, member string) error
	// Test measures latency through each named outbound (node or group).
	Test(ctx context.Context, names []string, url string, timeout time.Duration) ([]Delay, error)
}

// GroupState is the live state of one policy group.
type GroupState struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"` // select, url-test
	Members  []string `json:"members"`
	Selected string   `json:"selected"`
	// Now is the member traffic actually uses after following nested groups.
	Now string `json:"now,omitempty"`
}

// Delay is one latency measurement.
type Delay struct {
	Name  string `json:"name"`
	MS    int    `json:"ms,omitempty"`
	Error string `json:"error,omitempty"`
}
