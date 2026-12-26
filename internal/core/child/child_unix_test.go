//go:build !windows

package child

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/singbox"
)

// The test binary is the child when this is set: a real sing-box core
// that panics in a goroutine on SIGUSR1, as a crash inside the core would.
const childEnv = "LINKER_TEST_CORE_CHILD"

func TestMain(m *testing.M) {
	if sock := os.Getenv(childEnv); sock != "" {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGUSR1)
		go func() {
			<-sig
			go panic("a test crash inside the core")
		}()
		if err := Serve(sock, singbox.New(), os.Stdin); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func answers(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(time.Second))
	if _, err := c.Write([]byte{5, 1, 0}); err != nil {
		return false
	}
	b := make([]byte, 2)
	_, err = c.Read(b)
	return err == nil && b[0] == 5
}

func eventually(d time.Duration, ok func() bool) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return true
		}
	}
	return ok()
}

// TestSupervisedRestartsACrashedCore: the core runs in a child; a panic
// there ends only the child, and the supervisor starts it again with the
// same config and the line chosen by hand, within a couple of seconds.
func TestSupervisedRestartsACrashedCore(t *testing.T) {
	dir, err := os.MkdirTemp("", "lc") // unix sockets want a short path
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	c := New(func(sock string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^$")
		cmd.Env = append(os.Environ(), childEnv+"="+sock)
		return cmd
	}, filepath.Join(dir, "core.sock"))
	var evMu sync.Mutex
	var events []string
	c.OnEvent(func(s string) { evMu.Lock(); events = append(events, s); evMu.Unlock() })
	t.Cleanup(c.Close)

	port := freePort(t)
	cfg := fmt.Sprintf(`{"log":{"level":"error"},
"inbounds":[{"type":"mixed","tag":"mixed-in","listen":"127.0.0.1","listen_port":%d}],
"outbounds":[{"type":"selector","tag":"Proxy","outbounds":["DIRECT","REJECT"],"default":"DIRECT"},{"type":"direct","tag":"DIRECT"},{"type":"block","tag":"REJECT"}],
"route":{"final":"Proxy"}}`, port)
	if err := c.Check([]byte(cfg)); err != nil {
		t.Fatal(err)
	}
	if err := c.Start([]byte(cfg)); err != nil {
		t.Fatal(err)
	}
	if !c.Running() || !answers(port) {
		t.Fatal("the core in the child does not answer")
	}
	if err := c.Select("Proxy", "REJECT"); err != nil {
		t.Fatal(err)
	}
	pid := func() int {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.proc == nil || c.proc.Process == nil {
			return 0
		}
		return c.proc.Process.Pid
	}
	first := pid()
	if err := syscall.Kill(first, syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	if !eventually(5*time.Second, func() bool { p := pid(); return p != 0 && p != first && c.Running() && answers(port) }) {
		t.Fatalf("the core did not come back: running=%v answers=%v", c.Running(), answers(port))
	}
	groups, err := c.Groups()
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.Name == "Proxy" && g.Selected != "REJECT" {
			t.Errorf("the line chosen by hand was not replayed: %s", g.Selected)
		}
	}
	evMu.Lock()
	ev := strings.Join(events, "\n")
	evMu.Unlock()
	t.Log(ev)
	if !strings.Contains(ev, "panic: a test crash inside the core") || !strings.Contains(ev, "started again in") {
		t.Errorf("events: %s", ev)
	}

	// Stopped on purpose, the child stays idle; closing ends it.
	if err := c.Stop(); err != nil || c.Running() {
		t.Fatalf("stop: %v running=%v", err, c.Running())
	}
	last := pid()
	c.Close()
	if !eventually(3*time.Second, func() bool { return syscall.Kill(last, 0) != nil }) {
		t.Fatal("the child outlived Close")
	}
}

// TestSupervisedGivesUp: a core that keeps crashing is not started over
// and over.
func TestSupervisedGivesUp(t *testing.T) {
	old := backoff
	backoff = []time.Duration{0}
	t.Cleanup(func() { backoff = old })
	dir, err := os.MkdirTemp("", "lc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	c := New(func(sock string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^$")
		cmd.Env = append(os.Environ(), childEnv+"="+sock)
		return cmd
	}, filepath.Join(dir, "core.sock"))
	var evMu sync.Mutex
	var events []string
	c.OnEvent(func(s string) { evMu.Lock(); events = append(events, s); evMu.Unlock() })
	t.Cleanup(c.Close)
	port := freePort(t)
	cfg := fmt.Sprintf(`{"log":{"level":"error"},"inbounds":[{"type":"mixed","tag":"mixed-in","listen":"127.0.0.1","listen_port":%d}],"outbounds":[{"type":"direct","tag":"DIRECT"}],"route":{"final":"DIRECT"}}`, port)
	if err := c.Start([]byte(cfg)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= maxCrashes; i++ {
		c.mu.Lock()
		p := c.proc
		c.mu.Unlock()
		if p == nil {
			t.Fatalf("no child at crash %d", i)
		}
		_ = p.Process.Signal(syscall.SIGUSR1)
		want := i + 1
		if !eventually(5*time.Second, func() bool {
			evMu.Lock()
			defer evMu.Unlock()
			return len(events) >= want
		}) {
			t.Fatalf("crash %d not reported", i)
		}
		if i < maxCrashes && !eventually(5*time.Second, c.Running) {
			t.Fatalf("not restarted after crash %d", i)
		}
	}
	evMu.Lock()
	lastEv := events[len(events)-1]
	evMu.Unlock()
	if !strings.Contains(lastEv, "not starting it again") || c.Running() {
		t.Fatalf("did not give up: %s (running %v)", lastEv, c.Running())
	}
}

// TestFallsBackWhenTheChildDoesNotAnswer: a child that never serves its
// socket is ended, and the core runs inside this process instead, on the
// same socket, so the proxy works all the same.
func TestFallsBackWhenTheChildDoesNotAnswer(t *testing.T) {
	old := readyWithin
	readyWithin = 500 * time.Millisecond
	t.Cleanup(func() { readyWithin = old })
	dir, err := os.MkdirTemp("", "lc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	var stuck *exec.Cmd
	c := New(func(string) *exec.Cmd { stuck = exec.Command("sleep", "30"); return stuck }, filepath.Join(dir, "core.sock"))
	c.FallBackTo(func() core.Core { return singbox.New() })
	var evMu sync.Mutex
	var events []string
	c.OnEvent(func(s string) { evMu.Lock(); events = append(events, s); evMu.Unlock() })
	t.Cleanup(c.Close)
	port := freePort(t)
	cfg := fmt.Sprintf(`{"log":{"level":"error"},"inbounds":[{"type":"mixed","tag":"mixed-in","listen":"127.0.0.1","listen_port":%d}],"outbounds":[{"type":"direct","tag":"DIRECT"}],"route":{"final":"DIRECT"}}`, port)
	if err := c.Start([]byte(cfg)); err != nil {
		t.Fatal(err)
	}
	if !c.Running() || !answers(port) {
		t.Fatal("the in-process core does not answer")
	}
	pid := stuck.Process.Pid
	if !eventually(3*time.Second, func() bool { return syscall.Kill(pid, 0) != nil }) {
		t.Error("the child that did not answer was left running")
	}
	if !eventually(time.Second, func() bool {
		evMu.Lock()
		defer evMu.Unlock()
		return len(events) > 0 && strings.Contains(events[0], "runs inside Linker instead")
	}) {
		t.Errorf("events: %v", events)
	}
}

// TestGivesUpToTheInProcessCore: after too many crashes the core runs
// inside this process, with the same config.
func TestGivesUpToTheInProcessCore(t *testing.T) {
	old := backoff
	backoff = []time.Duration{0}
	t.Cleanup(func() { backoff = old })
	dir, err := os.MkdirTemp("", "lc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	c := New(func(sock string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^$")
		cmd.Env = append(os.Environ(), childEnv+"="+sock)
		return cmd
	}, filepath.Join(dir, "core.sock"))
	c.FallBackTo(func() core.Core { return singbox.New() })
	t.Cleanup(c.Close)
	port := freePort(t)
	cfg := fmt.Sprintf(`{"log":{"level":"error"},"inbounds":[{"type":"mixed","tag":"mixed-in","listen":"127.0.0.1","listen_port":%d}],"outbounds":[{"type":"direct","tag":"DIRECT"}],"route":{"final":"DIRECT"}}`, port)
	if err := c.Start([]byte(cfg)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= maxCrashes; i++ {
		var p *exec.Cmd
		if !eventually(5*time.Second, func() bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			p = c.proc
			return p != nil && c.Client.Running()
		}) {
			t.Fatalf("no running child before crash %d", i)
		}
		_ = p.Process.Signal(syscall.SIGUSR1)
		if !eventually(5*time.Second, func() bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.proc != p
		}) {
			t.Fatalf("crash %d not seen", i)
		}
	}
	if !eventually(5*time.Second, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.local != nil
	}) || !eventually(3*time.Second, func() bool { return c.Running() && answers(port) }) {
		t.Fatal("the core does not run inside the process after giving up")
	}
}
