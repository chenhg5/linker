package helper

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const pipeAuthTimeout = 3 * time.Second
const tokenIsAppContainer = 29 // TOKEN_INFORMATION_CLASS, absent in x/sys.
const mediumIntegrityRID = 0x2000

var impersonatePipeClient = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

// windowsPeer owns only a queryable identification token. It cannot be used
// for execution/impersonation, and a process-token lookup is never a fallback.
type windowsPeer struct{ token windows.Token }

func (p *windowsPeer) close() { _ = p.token.Close() }

type prefixConn struct {
	net.Conn
	prefix *bytes.Reader
}

func (c *prefixConn) Read(b []byte) (int, error) {
	if c.prefix.Len() != 0 {
		return c.prefix.Read(b)
	}
	return c.Conn.Read(b)
}

func authenticateWindowsPipe(c net.Conn, owner string) (net.Conn, error) {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok || f.Fd() == 0 || windows.Handle(f.Fd()) == windows.InvalidHandle {
		return nil, errConfigAuth
	}
	if err := c.SetReadDeadline(time.Now().Add(pipeAuthTimeout)); err != nil {
		return nil, err
	}
	// NPFS impersonates the last message READ, not the connecting process's
	// primary token. Read exactly one byte, preserving it for HTTP only after
	// authentication. No headers or attacker-controlled body are decoded here.
	var first [1]byte
	if _, err := io.ReadFull(c, first[:]); err != nil {
		return nil, err
	}
	peer, err := capturePipePeer(windows.Handle(f.Fd()), owner)
	runtime.KeepAlive(c)
	if err != nil {
		return nil, err
	}
	if err := c.SetReadDeadline(time.Time{}); err != nil {
		peer.close()
		return nil, err
	}
	wrapped := newConfigAuthConn(&prefixConn{Conn: c, prefix: bytes.NewReader(first[:])})
	if err := wrapped.auth.complete(peer); err != nil {
		wrapped.auth.close() // caller owns the raw connection on failure
		return nil, err
	}
	return wrapped, nil
}

// All temporary impersonation stays on an isolated locked thread. If reversion
// fails, this goroutine exits WITHOUT unlocking, so Go destroys that OS thread
// rather than returning it to the scheduler. No HTTP or filesystem work runs
// there. The caller receives an identity only after successful reversion.
func capturePipePeer(pipe windows.Handle, owner string) (*windowsPeer, error) {
	type result struct {
		peer *windowsPeer
		err  error
	}
	done := make(chan result, 1)
	go func() {
		runtime.LockOSThread()
		clean := true
		defer func() {
			if clean {
				runtime.UnlockOSThread()
			}
		}()
		// Never overwrite an existing thread identity, including in tests.
		var previous windows.Token
		if err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &previous); !errors.Is(err, windows.ERROR_NO_TOKEN) {
			clean = false // never return an unexpectedly impersonating thread
			if err == nil {
				previous.Close()
			}
			done <- result{err: fmt.Errorf("%w: authentication thread already has a token (%v)", errConfigAuth, err)}
			return
		}
		ok, _, callErr := impersonatePipeClient.Call(uintptr(pipe))
		var token windows.Token
		var peer *windowsPeer
		var err error
		if ok == 0 {
			err = fmt.Errorf("authenticate pipe client: %w", callErr)
		} else {
			err = windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, true, &token)
			if err == nil {
				err = validatePipeToken(token, owner)
			}
			if err == nil {
				var retained windows.Token
				err = windows.DuplicateTokenEx(token, windows.TOKEN_QUERY, nil, windows.SecurityIdentification, windows.TokenImpersonation, &retained)
				if err == nil {
					peer = &windowsPeer{token: retained}
				}
			}
		}
		if token != 0 {
			token.Close()
		}
		if revertErr := windows.RevertToSelf(); revertErr != nil {
			clean = false
			err = fmt.Errorf("revert pipe authentication: %w", revertErr)
		}
		if err != nil && peer != nil {
			peer.close()
			peer = nil
		}
		done <- result{peer: peer, err: err}
	}()
	r := <-done
	return r.peer, r.err
}

func tokenDWORD(token windows.Token, class uint32) (uint32, error) {
	var value, size uint32
	err := windows.GetTokenInformation(token, class, (*byte)(unsafe.Pointer(&value)), uint32(unsafe.Sizeof(value)), &size)
	if err == nil && size != 4 {
		err = errConfigAuth
	}
	return value, err
}

func validatePipeToken(token windows.Token, owner string) error {
	u, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	if u.User.Sid.String() != owner {
		return errConfigAuth // SYSTEM has no implicit owner/config role.
	}
	for _, q := range []struct{ class, want uint32 }{
		{windows.TokenType, windows.TokenImpersonation},
		{windows.TokenImpersonationLevel, windows.SecurityIdentification},
		{tokenIsAppContainer, 0},
	} {
		v, err := tokenDWORD(token, q.class)
		if err != nil {
			return err
		}
		if v != q.want {
			return fmt.Errorf("%w: token class %d requires %d, got %d", errConfigAuth, q.class, q.want, v)
		}
	}
	// TokenHasRestrictions also describes privilege/group filtering, including
	// unelevated UAC owners. It is not a sandbox/restricting-SID test. Permit
	// that filtering and keep its deny-only groups/removed privileges in the
	// retained token; future AccessCheck must use that exact token.
	if restricted, err := token.IsRestricted(); err != nil || restricted {
		return fmt.Errorf("%w: restricting SID list or token query failure", errConfigAuth)
	}
	var size uint32
	err = windows.GetTokenInformation(token, windows.TokenIntegrityLevel, nil, 0, &size)
	if !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) || size < uint32(unsafe.Sizeof(windows.Tokenmandatorylabel{})) || size > 4096 {
		return fmt.Errorf("%w: invalid integrity label size", errConfigAuth)
	}
	buf := make([]byte, size)
	if err := windows.GetTokenInformation(token, windows.TokenIntegrityLevel, &buf[0], size, &size); err != nil {
		return err
	}
	label := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buf[0]))
	sid := label.Label.Sid
	if sid == nil || !sid.IsValid() || label.Label.Attributes&windows.SE_GROUP_INTEGRITY == 0 || sid.IdentifierAuthority() != windows.SECURITY_MANDATORY_LABEL_AUTHORITY || sid.SubAuthorityCount() != 1 || sid.SubAuthority(0) < mediumIntegrityRID {
		return fmt.Errorf("%w: integrity must be Medium or higher", errConfigAuth)
	}
	runtime.KeepAlive(buf)
	return nil
}
