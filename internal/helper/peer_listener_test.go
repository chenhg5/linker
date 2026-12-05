package helper

import (
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

type temporaryAcceptError struct{}

func (temporaryAcceptError) Error() string   { return "temporary accept failure" }
func (temporaryAcceptError) Temporary() bool { return true }

type retryListener struct {
	net.Listener
	attempts atomic.Int32
}

func (l *retryListener) Accept() (net.Conn, error) {
	if l.attempts.Add(1) == 1 {
		return nil, temporaryAcceptError{}
	}
	return l.Listener.Accept()
}

func TestPeerListenerRetriesTemporaryAcceptFailure(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := newPeerListener(&retryListener{Listener: raw}, 1, func(c net.Conn) (net.Conn, error) { return c, nil })
	defer l.Close()
	client, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	accepted := make(chan net.Conn, 1)
	go func() { c, _ := l.Accept(); accepted <- c }()
	select {
	case c := <-accepted:
		if c == nil {
			t.Fatal("temporary error permanently stopped the listener")
		}
		c.Close()
	case <-time.After(3 * time.Second):
		t.Fatal("temporary error was not retried")
	}
}

func TestPeerListenerCompletesAuthenticationBeforeAccept(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	rejected := make(chan struct{})
	peer := &testConfigPeer{name: "verified"}
	l := newPeerListener(raw, 3, func(c net.Conn) (net.Conn, error) {
		var b [1]byte
		if _, err := io.ReadFull(c, b[:]); err != nil {
			return nil, err
		}
		if b[0] != 'P' {
			close(rejected)
			return nil, errConfigAuth
		}
		wrapped := newConfigAuthConn(c)
		return wrapped, wrapped.auth.complete(peer)
	})
	defer l.Close()
	bad, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	if _, err := bad.Write([]byte("X")); err != nil {
		t.Fatal(err)
	}
	<-rejected
	accepted := make(chan net.Conn, 1)
	go func() { c, _ := l.Accept(); accepted <- c }()
	idle, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	good, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer good.Close()
	if _, err := good.Write([]byte("P")); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-accepted:
		if c == nil {
			t.Fatal("Accept failed")
		}
		if lease, err := c.(*configAuthConn).auth.acquire(); err != nil {
			t.Fatal("Accept published an incomplete identity", err)
		} else {
			lease.close()
		}
		c.Close()
		if peer.closes.Load() != 1 {
			t.Fatal("peer leaked")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("an idle unauthenticated peer blocked another client's authentication")
	}
}

func TestPeerListenerCloseInterruptsPendingAndBoundsWorkers(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	entered, exited := make(chan struct{}), make(chan struct{})
	l := newPeerListener(raw, 1, func(c net.Conn) (net.Conn, error) {
		close(entered)
		defer close(exited)
		_, err := c.Read(make([]byte, 1))
		return nil, err
	})
	defer l.Close()
	a, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	<-entered
	b, err := net.Dial("tcp", raw.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	_ = b.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := b.Read(make([]byte, 1)); err == nil {
		t.Fatal("extra handshake remained open", err)
	} else if e, ok := err.(net.Error); ok && e.Timeout() {
		t.Fatal("worker limit did not reject the extra connection")
	}
	l.Close()
	select {
	case <-exited:
	case <-time.After(3 * time.Second):
		t.Fatal("pending prefix read survived listener shutdown")
	}
	if c, err := l.Accept(); err == nil || c != nil {
		t.Fatal("closed listener accepted a peer")
	}
}
