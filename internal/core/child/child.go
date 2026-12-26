// Package child runs the desktop core in a child process the daemon
// supervises (docs/design/core-child-process.md). A panic in the core then
// ends only the child: the daemon starts it again and replays the config
// and line choices, and the app, its window and its API stay up.
//
// The child serves the Linker Helper's protocol (remote.Handler) on a
// socket only this user can open; the parent drives it with the Helper's
// client. Both are the same build, so neither checks the other's version.
package child

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/remote"
)

// Serve is the child: it serves c on socket until parent (its standard
// input, a pipe from the app) ends, which is the app quitting or dying.
// An orphaned core would keep the proxy ports and a new Linker could not
// listen on them, so the child never outlives the app.
func Serve(socket string, c core.Core, parent io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
		return err
	}
	_ = os.Remove(socket) // left by a child that was killed
	ln, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	_ = os.Chmod(socket, 0o600)
	srv := &http.Server{Handler: remote.Handler(c), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	_, _ = io.Copy(io.Discard, parent)
	_ = c.Stop()
	_ = srv.Close()
	_ = os.Remove(socket)
	return nil
}

// Restart pacing: the wait before each start after a crash, and when to
// stop trying.
var (
	backoff     = []time.Duration{0, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second}
	maxCrashes  = 5
	crashWindow = 10 * time.Minute
	readyWithin = 10 * time.Second
)

// InProcess makes the core the fallback runs in the app's own process,
// when the child cannot start or keeps crashing. Nil: no fallback.
type InProcess func() core.Core

// Core is the core in a child process. The embedded client dials the
// socket for every call, so it keeps working across restarts of the child.
type Core struct {
	*remote.Client
	command func(socket string) *exec.Cmd // how to start the child
	socket  string

	mu       sync.Mutex
	proc     *exec.Cmd
	link     io.WriteCloser // the child's standard input
	stderr   *tail
	want     bool   // the core should run
	cfg      []byte // what it was last started with
	selected map[string]string
	crashes  []time.Time
	gaveUp   bool
	event    func(string)
	inProc   InProcess
	local    io.Closer // the in-process fallback, once in use
	sink     atomic.Pointer[func(core.LogLine)]
	sinkOnce sync.Once
}

// New is a core run by command(socket) in a child process.
func New(command func(socket string) *exec.Cmd, socket string) *Core {
	return &Core{Client: remote.Dial(socket), command: command, socket: socket}
}

// FallBackTo sets the core to run in this process instead, served on the
// same socket so nothing else changes, when the child does not answer
// within readyWithin or crashes too often.
func (c *Core) FallBackTo(fn InProcess) {
	c.mu.Lock()
	c.inProc = fn
	c.mu.Unlock()
}

// fallBackLocked serves the in-process core on the socket. c.mu is held.
func (c *Core) fallBackLocked() error {
	if c.local != nil {
		return nil
	}
	if c.inProc == nil {
		return errors.New("no core to fall back to")
	}
	r, w := io.Pipe()
	ready := make(chan error, 1)
	go func() { ready <- Serve(c.socket, c.inProc(), r) }()
	c.local = w
	ctx, cancel := context.WithTimeout(context.Background(), readyWithin)
	defer cancel()
	for c.Client.Ping(ctx) != nil {
		select {
		case err := <-ready:
			c.local = nil
			return fmt.Errorf("the in-process core: %v", err)
		case <-ctx.Done():
			return errors.New("the in-process core did not answer")
		case <-time.After(10 * time.Millisecond):
		}
	}
	return nil
}

// OnEvent sets where the core reports a crash and its restart.
func (c *Core) OnEvent(fn func(string)) {
	c.mu.Lock()
	c.event = fn
	c.mu.Unlock()
}

// spawnLocked starts a child and waits until it answers. c.mu is held.
func (c *Core) spawnLocked() error {
	if c.proc != nil || c.local != nil {
		return nil
	}
	err := c.startChildLocked()
	if err == nil || c.inProc == nil {
		return err
	}
	if ferr := c.fallBackLocked(); ferr != nil {
		return fmt.Errorf("%v; %v", err, ferr)
	}
	go c.say(fmt.Sprintf("the core process could not start (%v): the core runs inside Linker instead", err))
	return nil
}

// startChildLocked starts a child and waits until it answers.
func (c *Core) startChildLocked() error {
	cmd := c.command(c.socket)
	link, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	t := &tail{max: 64 << 10}
	cmd.Stderr = t
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start the core process: %w", err)
	}
	c.proc, c.link, c.stderr = cmd, link, t
	go c.watch(cmd, t)
	ctx, cancel := context.WithTimeout(context.Background(), readyWithin)
	defer cancel()
	for {
		if err := c.Client.Ping(ctx); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			// Not answering: end it, so it cannot take the socket later.
			_ = cmd.Process.Kill()
			c.proc, c.link = nil, nil
			return errors.New("the core process did not answer")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// watch waits for the child to end and starts it again when the core
// should run.
func (c *Core) watch(cmd *exec.Cmd, t *tail) {
	err := cmd.Wait()
	c.mu.Lock()
	if c.proc != cmd {
		c.mu.Unlock()
		return // replaced or closed on purpose
	}
	c.proc, c.link = nil, nil
	why := describeExit(err, t.String())
	if !c.want {
		c.mu.Unlock()
		c.say("the core process ended (" + why + "); it starts again when needed")
		return
	}
	now := time.Now()
	kept := c.crashes[:0]
	for _, at := range c.crashes {
		if now.Sub(at) < crashWindow {
			kept = append(kept, at)
		}
	}
	c.crashes = append(kept, now)
	if len(c.crashes) > maxCrashes {
		c.gaveUp = true
		if c.inProc != nil {
			err := c.fallBackLocked()
			if err == nil {
				err = c.replayLocked()
			}
			c.mu.Unlock()
			if err != nil {
				c.say(fmt.Sprintf("the core stopped unexpectedly (%s), %d times in %s; running it inside Linker instead failed: %v", why, len(c.crashes), crashWindow, err))
				return
			}
			c.say(fmt.Sprintf("the core stopped unexpectedly (%s), %d times in %s: it runs inside Linker from now on", why, len(c.crashes), crashWindow))
			return
		}
		c.mu.Unlock()
		c.say(fmt.Sprintf("the core stopped unexpectedly (%s), %d times in %s: not starting it again; turn Linker off and on to try again", why, len(c.crashes), crashWindow))
		return
	}
	wait := backoff[min(len(c.crashes)-1, len(backoff)-1)]
	c.mu.Unlock()
	time.Sleep(wait)
	start := time.Now()
	c.mu.Lock()
	if !c.want || c.proc != nil {
		c.mu.Unlock()
		return
	}
	err = c.replayLocked()
	c.mu.Unlock()
	if err != nil {
		c.say(fmt.Sprintf("the core stopped unexpectedly (%s); starting it again failed: %v", why, err))
		return
	}
	c.say(fmt.Sprintf("the core stopped unexpectedly (%s); started again in %s", why, (wait + time.Since(start)).Round(10*time.Millisecond)))
}

// replayLocked starts a new child with the last config and line choices.
func (c *Core) replayLocked() error {
	if err := c.spawnLocked(); err != nil {
		return err
	}
	if err := c.Client.Start(c.cfg); err != nil {
		return err
	}
	for g, m := range c.selected {
		_ = c.Client.Select(g, m)
	}
	return nil
}

func (c *Core) say(msg string) {
	c.mu.Lock()
	fn := c.event
	c.mu.Unlock()
	if fn != nil {
		fn(msg)
	}
}

// Check implements core.Core in the child.
func (c *Core) Check(cfg []byte) error {
	c.mu.Lock()
	err := c.spawnLocked()
	c.mu.Unlock()
	if err != nil {
		return err
	}
	return c.Client.Check(cfg)
}

// Start implements core.Core: the child runs cfg, and runs it again after
// a crash.
func (c *Core) Start(cfg []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.spawnLocked(); err != nil {
		return err
	}
	c.want, c.gaveUp, c.crashes = true, false, nil
	c.cfg, c.selected = append([]byte(nil), cfg...), map[string]string{}
	return c.Client.Start(cfg)
}

// Stop implements core.Core. The child stays, idle, for the next start.
func (c *Core) Stop() error {
	c.mu.Lock()
	c.want = false
	up := c.proc != nil || c.local != nil
	c.mu.Unlock()
	if !up {
		return nil
	}
	return c.Client.Stop()
}

// Running implements core.Core.
func (c *Core) Running() bool {
	c.mu.Lock()
	up := c.proc != nil || c.local != nil
	c.mu.Unlock()
	return up && c.Client.Running()
}

// Select implements core.Core and remembers the choice for a restart.
func (c *Core) Select(group, member string) error {
	if err := c.Client.Select(group, member); err != nil {
		return err
	}
	c.mu.Lock()
	if c.selected != nil {
		c.selected[group] = member
	}
	c.mu.Unlock()
	return nil
}

// SetLogSink implements core.LogSource: the child keeps its lines in the
// Helper's log ring; they are read from it every second.
func (c *Core) SetLogSink(fn func(core.LogLine)) {
	if fn == nil {
		c.sink.Store(nil)
		return
	}
	c.sink.Store(&fn)
	c.sinkOnce.Do(func() {
		go func() {
			var since int64
			boot := ""
			for range time.Tick(time.Second) {
				c.mu.Lock()
				up := c.proc != nil || c.local != nil
				c.mu.Unlock()
				if !up {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				lines, next, b, err := c.Client.Logs(ctx, since, "")
				cancel()
				if err != nil {
					continue
				}
				if b != boot { // a new child numbers from the start
					boot, since = b, 0
					if lines, next, _, err = c.Client.Logs(context.Background(), 0, ""); err != nil {
						continue
					}
				}
				if p := c.sink.Load(); p != nil {
					for _, l := range lines {
						(*p)(l.LogLine)
					}
				}
				since = next
			}
		}()
	})
}

// Close ends the child (the app quits).
func (c *Core) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.want = false
	if c.link != nil {
		_ = c.link.Close() // the child sees its input end and exits
	}
	if c.local != nil {
		_ = c.local.Close() // so does the in-process fallback
	}
	c.proc, c.link, c.local = nil, nil, nil
}

func describeExit(err error, stderr string) string {
	s := "exit 0"
	if err != nil {
		s = err.Error()
	}
	if i := strings.Index(stderr, "panic: "); i >= 0 {
		line := stderr[i:]
		if j := strings.IndexByte(line, '\n'); j >= 0 {
			line = line[:j]
		}
		s += ", " + line
	} else if strings.Contains(stderr, "fatal error: ") {
		i := strings.Index(stderr, "fatal error: ")
		line := stderr[i:]
		if j := strings.IndexByte(line, '\n'); j >= 0 {
			line = line[:j]
		}
		s += ", " + line
	}
	return s
}

// tail keeps the last max bytes written to it.
type tail struct {
	mu  sync.Mutex
	max int
	b   bytes.Buffer
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b.Write(p)
	if over := t.b.Len() - t.max; over > 0 {
		t.b.Next(over)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.b.String()
}
