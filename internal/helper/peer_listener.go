package helper

import (
	"net"
	"sync"
	"time"
)

// peerListener finishes authentication before Accept exposes a connection to
// HTTP. Authentication workers are bounded; idle peers cannot block the accept
// loop, and closing the listener interrupts every pending handshake.
type peerListener struct {
	net.Listener
	authenticate func(net.Conn) (net.Conn, error)
	slots        chan struct{}
	ready        chan net.Conn
	done         chan struct{}
	once         sync.Once
	mu           sync.Mutex
	pending      map[net.Conn]struct{}
	err          error
}

func newPeerListener(ln net.Listener, limit int, authenticate func(net.Conn) (net.Conn, error)) *peerListener {
	l := &peerListener{Listener: ln, authenticate: authenticate, slots: make(chan struct{}, limit),
		ready: make(chan net.Conn), done: make(chan struct{}), pending: make(map[net.Conn]struct{})}
	go l.run()
	return l
}

func (l *peerListener) run() {
	var retry time.Duration
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			if temporary, ok := err.(interface{ Temporary() bool }); ok && temporary.Temporary() {
				if retry == 0 {
					retry = 5 * time.Millisecond
				} else {
					retry *= 2
				}
				if retry > time.Second {
					retry = time.Second
				}
				timer := time.NewTimer(retry)
				select {
				case <-timer.C:
					continue
				case <-l.done:
					timer.Stop()
					return
				}
			}
			l.mu.Lock()
			l.err = err
			l.mu.Unlock()
			l.Close()
			return
		}
		retry = 0
		l.mu.Lock()
		select {
		case <-l.done:
			l.mu.Unlock()
			c.Close()
			return
		default:
		}
		select {
		case l.slots <- struct{}{}:
			l.pending[c] = struct{}{}
			l.mu.Unlock()
			go l.handshake(c)
		default:
			l.mu.Unlock()
			c.Close()
		}
	}
}

func (l *peerListener) handshake(raw net.Conn) {
	defer func() { <-l.slots }()
	c, err := l.authenticate(raw)
	if err == nil && c != nil {
		select {
		case l.ready <- c:
			// Accept now owns c and its peer reference.
		case <-l.done:
			c.Close()
		}
	} else {
		if c != nil {
			c.Close()
		}
		raw.Close()
	}
	l.mu.Lock()
	delete(l.pending, raw)
	l.mu.Unlock()
}

func (l *peerListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ready:
		return c, nil
	case <-l.done:
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.err != nil {
			return nil, l.err
		}
		return nil, net.ErrClosed
	}
}

func (l *peerListener) Close() error {
	var err error
	l.once.Do(func() {
		l.mu.Lock()
		close(l.done)
		pending := make([]net.Conn, 0, len(l.pending))
		for c := range l.pending {
			pending = append(pending, c)
		}
		l.mu.Unlock()
		err = l.Listener.Close()
		for _, c := range pending {
			// Wake prefix reads without closing a borrowed native pipe handle
			// underneath token capture. The worker owns and closes that handle.
			_ = c.SetReadDeadline(time.Now())
		}
	})
	return err
}
