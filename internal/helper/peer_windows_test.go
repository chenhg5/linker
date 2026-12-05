package helper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"github.com/chenhg5/linker/internal/localpipe"
	"golang.org/x/sys/windows"
)

var nativePeerSequence atomic.Uint64

func nativePeerOwner(t *testing.T) string {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	return u.User.Sid.String()
}

func nativePeerAttempt(t *testing.T, level winio.PipeImpLevel, owner string) (net.Conn, <-chan net.Conn, <-chan error) {
	t.Helper()
	path, accepted, result := nativePeerEndpoint(t, owner)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := winio.DialPipeAccessImpLevel(ctx, path, windows.GENERIC_READ|windows.GENERIC_WRITE, level)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return client, accepted, result
}

func nativePeerEndpoint(t *testing.T, owner string) (string, <-chan net.Conn, <-chan error) {
	t.Helper()
	path := fmt.Sprintf(`\\.\pipe\linker-preview-auth-test-%d-%d`, os.Getpid(), nativePeerSequence.Add(1))
	raw, err := localpipe.Listen(path, nativePeerOwner(t))
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	l := newPeerListener(raw, localpipe.MaxConnections, func(c net.Conn) (net.Conn, error) {
		verified, err := authenticateWindowsPipe(c, owner)
		result <- err
		return verified, err
	})
	t.Cleanup(func() { l.Close() })
	accepted := make(chan net.Conn, 1)
	go func() {
		c, _ := l.Accept()
		accepted <- c
	}()
	return path, accepted, result
}

func TestNativePipeIdentificationBindsTokenAndPreservesBytes(t *testing.T) {
	client, accepted, result := nativePeerAttempt(t, winio.PipeImpLevelIdentification, nativePeerOwner(t))
	payload := []byte("POST /info HTTP/1.1\r\nHost: helper\r\nContent-Length: 0\r\n\r\n")
	if _, err := client.Write(payload); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal("native identification rejected", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("native authentication timed out")
	}
	server := <-accepted
	if server == nil {
		t.Fatal("Accept did not return authenticated connection")
	}
	defer server.Close()
	got := make([]byte, len(payload))
	_ = server.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.ReadFull(server, got); err != nil || string(got) != string(payload) {
		t.Fatalf("HTTP prefix was lost/changed: %q, %v", got, err)
	}
	a := server.(*configAuthConn).auth
	lease, err := a.acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer lease.close()
	peer, ok := lease.peer.(*windowsPeer)
	if !ok {
		t.Fatal("peer does not carry a native token")
	}
	if err := validatePipeToken(peer.token, nativePeerOwner(t)); err != nil {
		t.Fatal("retained token is not the verified identification token", err)
	}
	_ = testFilteredFlag(t, peer.token) // CI reports the runner's native flag/size.
	var dangerous windows.Token
	if err := windows.DuplicateTokenEx(peer.token, windows.TOKEN_QUERY, nil, windows.SecurityIdentification, windows.TokenImpersonation, &dangerous); err == nil {
		dangerous.Close()
		t.Fatal("retained token unexpectedly grants TOKEN_DUPLICATE")
	}
	server.Close()
	if _, err := peer.token.GetTokenUser(); err != nil {
		t.Fatal("connection close invalidated borrowed token", err)
	}
	lease.close()
	if _, err := peer.token.GetTokenUser(); !errors.Is(err, windows.ERROR_INVALID_HANDLE) {
		t.Fatal("final release did not close token", err)
	}
}

func TestNativePipeRejectsAnonymousWrongOwnerAndExecutableLevels(t *testing.T) {
	for _, tc := range []struct {
		name  string
		level winio.PipeImpLevel
		owner string
	}{
		{"anonymous", winio.PipeImpLevelAnonymous, nativePeerOwner(t)},
		{"wrong-owner", winio.PipeImpLevelIdentification, "S-1-5-21-1-2-3-4"},
		{"impersonation", winio.PipeImpLevelImpersonation, nativePeerOwner(t)},
		{"delegation", winio.PipeImpLevelDelegation, nativePeerOwner(t)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, accepted, result := nativePeerAttempt(t, tc.level, tc.owner)
			if _, err := client.Write([]byte("POST /start HTTP/1.1\r\n")); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-result:
				if err == nil {
					t.Fatal("invalid client authenticated")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("invalid client was not rejected")
			}
			select {
			case c := <-accepted:
				if c != nil {
					c.Close()
					t.Fatal("invalid client reached HTTP Accept")
				}
			default:
			}
		})
	}
}

func TestNativeTokenRejectsPrimaryLowIntegrityAndRestricted(t *testing.T) {
	owner := nativePeerOwner(t)
	if err := validatePipeToken(windows.GetCurrentProcessToken(), owner); err == nil {
		t.Fatal("primary token accepted instead of pipe identification token")
	}
	var primary windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &primary); err != nil {
		t.Fatal(err)
	}
	defer primary.Close()
	var token windows.Token
	if err := windows.DuplicateTokenEx(primary, windows.TOKEN_QUERY|windows.TOKEN_ADJUST_DEFAULT, nil, windows.SecurityIdentification, windows.TokenImpersonation, &token); err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	low, err := windows.StringToSid("S-1-16-4096")
	if err != nil {
		t.Fatal(err)
	}
	label := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: low, Attributes: windows.SE_GROUP_INTEGRITY}}
	if err := windows.SetTokenInformation(token, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), label.Size()); err != nil {
		t.Fatal(err)
	}
	if err := validatePipeToken(token, owner); err == nil {
		t.Fatal("Low integrity identification token accepted")
	}
	var restricted windows.Token
	createRestricted := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")
	world, err := windows.StringToSid("S-1-1-0")
	if err != nil {
		t.Fatal(err)
	}
	restricting := windows.SIDAndAttributes{Sid: world}
	ok, _, callErr := createRestricted.Call(uintptr(primary), 1, 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&restricting)), uintptr(unsafe.Pointer(&restricted))) // DISABLE_MAX_PRIVILEGE + restricting SID
	if ok == 0 {
		t.Fatal(callErr)
	}
	defer restricted.Close()
	var identification windows.Token
	if err := windows.DuplicateTokenEx(restricted, windows.TOKEN_QUERY, nil, windows.SecurityIdentification, windows.TokenImpersonation, &identification); err != nil {
		t.Fatal(err)
	}
	defer identification.Close()
	if err := validatePipeToken(identification, owner); err == nil {
		t.Fatal("restricted identification token accepted")
	}
}

func TestNativePipeIdlePrefixIsBounded(t *testing.T) {
	_, _, result := nativePeerAttempt(t, winio.PipeImpLevelIdentification, nativePeerOwner(t))
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("idle pipe authenticated without any message")
		}
	case <-time.After(pipeAuthTimeout + 3*time.Second):
		t.Fatal("idle native authentication has no deadline")
	}
}
