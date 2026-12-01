// Package helper is the Linker Helper: a small service that runs the proxy
// core with administrator rights, which enhanced mode needs to create its
// virtual network interface. The user's Linker drives it over a Unix socket
// (see internal/core/remote).
//
// The helper runs as root, so it trusts nothing it is sent:
//   - only the user who installed it (and root) may connect: the socket is
//     theirs alone, and each connection's peer is checked by the kernel;
//   - every config is filtered before the core sees it: no log files, the
//     cache file in the helper's own directory, the controller on loopback
//     only, and any file the config names (rule sets, certificates, keys)
//     must lie inside the owner's home folder, so the helper cannot be used
//     to read or write other files as root.
package helper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/remote"
)

var errNotUnix = errors.New("not a Unix socket connection")

// Label names the helper's service; the preview app uses its own.
const (
	Label        = "dev.linker.helper"
	PreviewLabel = "dev.linker.helper.preview"
)

// Options configure Serve.
type Options struct {
	// Socket is where the helper listens (see SocketPath).
	Socket string
	// OwnerUID is the only user (besides root) allowed to connect.
	OwnerUID int
	// OwnerHome is the owner's home folder: files a config names must be in it.
	OwnerHome string
	// Dir is the helper's own folder (cache file).
	Dir string
	// Core runs the configs.
	Core core.Core
	// flush is overridden by isolated tests so they never flush the host DNS cache.
	flush func()
}

// Serve runs the helper until ctx ends; it stops the core on the way out.
func Serve(ctx context.Context, o Options) error {
	if o.Socket == "" || o.Dir == "" || o.OwnerHome == "" || o.Core == nil {
		return errors.New("helper: socket, dir, owner home and core are required")
	}
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(o.Socket), 0o755); err != nil {
		return err
	}
	_ = os.Remove(o.Socket)
	ln, err := net.Listen("unix", o.Socket)
	if err != nil {
		return err
	}
	if err := os.Chmod(o.Socket, 0o600); err != nil {
		ln.Close()
		return err
	}
	if os.Geteuid() == 0 && o.OwnerUID > 0 {
		if err := os.Chown(o.Socket, o.OwnerUID, -1); err != nil {
			ln.Close()
			return err
		}
	}
	// Routing rules left by a helper that was killed (Linux; the interface
	// and its routes went with it, its policy rules did not).
	if err := cleanupRoutes(o.Dir); err != nil {
		log.Printf("linker helper: removing leftover routing rules: %v", err)
	}
	// DNS settings left pointing at the interface by a helper that did not
	// stop cleanly (a crash, a power cut) go back to what they were.
	if err := restoreDNS(o.Dir); err != nil {
		log.Printf("linker helper: pending DNS recovery: %v", err)
	}
	if err := finishNetwork(o.Dir); err != nil {
		log.Printf("linker helper: network recovery audit: %v", err)
	}
	fc := &filtered{Core: o.Core, home: o.OwnerHome, dir: o.Dir, flush: o.flush}
	srv := &http.Server{Handler: remote.Handler(fc), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	log.Printf("linker helper: serving %s for uid %d", o.Socket, o.OwnerUID)
	err = srv.Serve(&ownerListener{Listener: ln, uid: o.OwnerUID})
	if stopErr := fc.Stop(); stopErr != nil {
		log.Printf("linker helper: shutdown recovery: %v", stopErr)
	}
	_ = os.Remove(o.Socket)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// ownerListener drops connections from anyone but the owner and root.
type ownerListener struct {
	net.Listener
	uid int
}

func (l *ownerListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		uid, err := peerUID(c)
		if err != nil || (uid != l.uid && uid != 0) {
			log.Printf("linker helper: refused a connection from uid %d (%v)", uid, err)
			c.Close()
			continue
		}
		return c, nil
	}
}

// filtered checks every config before the core sees it.
type filtered struct {
	core.Core
	home, dir string
	mu        sync.Mutex
	flush     func()
}

func (f *filtered) flushCache() {
	if f.flush != nil {
		f.flush()
	} else {
		flushDNS()
	}
}

func (f *filtered) Check(config []byte) error {
	b, err := Sanitize(config, f.home, f.dir)
	if err != nil {
		return err
	}
	return f.Core.Check(b)
}

func (f *filtered) Start(config []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, err := Sanitize(config, f.home, f.dir)
	if err != nil {
		return err
	}
	if err := f.Core.Check(b); err != nil {
		return err
	}
	if tunDNS(b) != "" {
		if err := beginNetwork(f.dir); err != nil {
			return err
		}
		if err := prepareDNSAt(f.dir, tunDNS(b)); err != nil {
			if !f.Core.Running() {
				_ = finishNetwork(f.dir)
			}
			return err
		}
	}
	if err := f.Core.Start(b); err != nil {
		if f.Core.Running() {
			return err
		} // a failed validation may leave the previous core intact
		recoveryErr := restoreDNS(f.dir)
		journalErr := finishNetwork(f.dir)
		f.flushCache()
		return errors.Join(err, recoveryErr, journalErr)
	}
	if addr := tunDNS(b); addr != "" {
		if err := pointDNSAt(f.dir, addr); err != nil {
			stopErr := f.Core.Stop()
			restoreErr := restoreDNS(f.dir)
			f.flushCache()
			return errors.Join(err, stopErr, restoreErr, finishNetwork(f.dir))
		}
	} else {
		if err := errors.Join(restoreDNS(f.dir), finishNetwork(f.dir)); err != nil {
			f.flushCache()
			return err
		} // normal mode
	}
	if tunDNS(b) != "" {
		if err := activeNetwork(f.dir); err != nil {
			log.Printf("linker helper: active network audit: %v", err)
		}
	}
	// Answers the system cached before (on a censored network, poisoned
	// ones) would keep apps from asking the interface: start afresh.
	f.flushCache()
	return nil
}

func (f *filtered) Stop() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	err := errors.Join(f.Core.Stop(), restoreDNS(f.dir), finishNetwork(f.dir))
	f.flushCache()
	return err
}

// tunDNS is where the system's DNS should point while config runs: the
// loopback DNS listener of an enhanced-mode config (compile.TagDNSIn), or ""
// when the config has none.
func tunDNS(config []byte) string {
	var cfg struct {
		Inbounds []struct {
			Type   string `json:"type"`
			Tag    string `json:"tag"`
			Listen string `json:"listen"`
			Port   int    `json:"listen_port"`
		} `json:"inbounds"`
	}
	if json.Unmarshal(config, &cfg) != nil {
		return ""
	}
	hasTUN := false
	for _, in := range cfg.Inbounds {
		hasTUN = hasTUN || in.Type == "tun"
	}
	for _, in := range cfg.Inbounds {
		if !hasTUN || in.Tag != "dns-in" || in.Port != 53 {
			continue
		}
		if a, err := netip.ParseAddr(in.Listen); err == nil && a.IsLoopback() && a.Is4() {
			return a.String()
		}
	}
	return ""
}

// The wrapped core's optional interfaces, passed through.
func (f *filtered) Totals() (int64, int64, error) {
	if s, ok := f.Core.(core.Stats); ok {
		return s.Totals()
	}
	return 0, 0, errors.New("core has no stats")
}

func (f *filtered) Connections() ([]core.Connection, error) {
	if s, ok := f.Core.(core.Stats); ok {
		return s.Connections()
	}
	return nil, errors.New("core has no stats")
}

func (f *filtered) ClosedConnections(since uint64) ([]core.Connection, uint64, error) {
	if h, ok := f.Core.(core.History); ok {
		return h.ClosedConnections(since)
	}
	return nil, since, errors.New("core keeps no connection history")
}

func (f *filtered) CloseConnection(id string) error {
	if s, ok := f.Core.(core.Stats); ok {
		return s.CloseConnection(id)
	}
	return errors.New("core has no stats")
}

func (f *filtered) Fetch(ctx context.Context, outbound, url string) ([]byte, error) {
	if x, ok := f.Core.(core.Fetcher); ok {
		return x.Fetch(ctx, outbound, url)
	}
	return nil, errors.New("core cannot fetch")
}

func (f *filtered) Download(ctx context.Context, outbound, url string, max int64) (int64, time.Duration, error) {
	if x, ok := f.Core.(core.Downloader); ok {
		return x.Download(ctx, outbound, url, max)
	}
	return 0, 0, errors.New("core cannot measure downloads")
}

// Sanitize rewrites a sing-box config so running it as root cannot touch
// files outside home (the owner's) or dir (the helper's). See the package
// comment.
func Sanitize(config []byte, home, dir string) ([]byte, error) {
	var cfg map[string]any
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	// Compare real paths on both sides: a home reached through a symlink
	// (/tmp is /private/tmp on macOS; short names on Windows) is still home.
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		realHome = home
	}
	realHome = filepath.Clean(realHome)
	inside := func(p string) error {
		if p == "" {
			return nil
		}
		if !filepath.IsAbs(p) {
			return fmt.Errorf("file %q: the Linker Helper only reads absolute paths in your home folder", p)
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			if !os.IsNotExist(err) {
				return fmt.Errorf("file %q: %v", p, err)
			}
			real = filepath.Clean(p)
		}
		rel, err := filepath.Rel(realHome, real)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("file %q is outside your home folder; the Linker Helper will not read it", p)
		}
		return nil
	}

	// Logs go to the helper's standard output, never to a file.
	if l, ok := cfg["log"].(map[string]any); ok {
		delete(l, "output")
	}
	exp, _ := cfg["experimental"].(map[string]any)
	if exp == nil {
		exp = map[string]any{}
		cfg["experimental"] = exp
	}
	cf := map[string]any{"enabled": true, "path": filepath.Join(dir, "cache.db")}
	if old, ok := exp["cache_file"].(map[string]any); ok && old["store_fakeip"] == true {
		cf["store_fakeip"] = true // fake-IP mappings survive reloads
	}
	exp["cache_file"] = cf
	if api, ok := exp["clash_api"].(map[string]any); ok {
		for _, k := range []string{"external_ui", "external_ui_download_url", "external_ui_download_detour"} {
			delete(api, k)
		}
		if addr, _ := api["external_controller"].(string); addr != "" {
			host, _, err := net.SplitHostPort(addr)
			if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
				return nil, fmt.Errorf("controller %q: the Linker Helper only listens on loopback", addr)
			}
		}
	}
	for k := range exp {
		if k != "cache_file" && k != "clash_api" {
			delete(exp, k) // e.g. v2ray_api: nothing Linker uses
		}
	}
	// Enhanced mode on Linux: this helper's own routing table and rule
	// priorities, so after a crash it can remove exactly what it added
	// (see cleanupRoutes) without touching other programs' rules.
	table, rule := routeRange(dir)
	ins, _ := cfg["inbounds"].([]any)
	for _, in := range ins {
		if m, ok := in.(map[string]any); ok && m["type"] == "tun" {
			m["iproute2_table_index"], m["iproute2_rule_index"] = table, rule
		}
	}
	if route, ok := cfg["route"].(map[string]any); ok {
		sets, _ := route["rule_set"].([]any)
		for _, s := range sets {
			if m, ok := s.(map[string]any); ok && m["type"] == "local" {
				p, _ := m["path"].(string)
				if err := inside(p); err != nil {
					return nil, err
				}
			}
		}
	}
	// Any other file the config names (certificates, keys, ...): *_path keys.
	var walk func(v any) error
	walk = func(v any) error {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				// process_path and process_path_regex match an app's path in
				// route rules; nothing is read from them.
				if strings.HasSuffix(k, "_path") && k != "process_path" {
					if s, ok := val.(string); ok {
						if err := inside(s); err != nil {
							return err
						}
					}
				}
				if err := walk(val); err != nil {
					return err
				}
			}
		case []any:
			for _, e := range x {
				if err := walk(e); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(cfg); err != nil {
		return nil, err
	}
	return json.Marshal(cfg)
}

// routeRange is the routing table and first rule priority a helper keeping
// its state in dir gives enhanced mode on Linux. They differ per helper (the
// official and preview helpers can be installed together) and stay clear of
// sing-box's defaults (table 2022, rules from 9000) used by other programs.
func routeRange(dir string) (table, rule int) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(filepath.Clean(dir)))
	n := int(h.Sum32() % 200)
	return 24000 + n, 20000 + n*ruleSpan
}

// ruleSpan is how many rule priorities enhanced mode may use from its first.
const ruleSpan = 20
