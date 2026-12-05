package helper

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func testPrimaryToken(t *testing.T) windows.Token {
	t.Helper()
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &token); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { token.Close() })
	return token
}

// An always-run native regression for the properties relevant to UAC: removed
// privileges, deny-only Administrators, Medium IL, HasRestrictions != 0, but no
// restricting SID list. This does not claim to create a genuine split token.
func TestNativePipeAcceptsFilteredMediumOwner(t *testing.T) {
	primary := testPrimaryToken(t)
	admin, err := windows.StringToSid("S-1-5-32-544")
	if err != nil {
		t.Fatal(err)
	}
	group := windows.SIDAndAttributes{Sid: admin}
	var filtered windows.Token
	proc := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")
	ok, _, callErr := proc.Call(uintptr(primary), 1, 1, uintptr(unsafe.Pointer(&group)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&filtered))) // DISABLE_MAX_PRIVILEGE, no restricting SIDs
	runtime.KeepAlive(group)
	if ok == 0 {
		t.Fatal(callErr)
	}
	defer filtered.Close()
	client := testMediumClientToken(t, filtered)
	if !testFilteredFlag(t, client) {
		t.Fatal("regression must use a filtered token")
	}
	assertNativeMediumOwner(t, client, true)
}

// Use the real linked limited token when UAC split tokens exist. CI hosts may
// disable UAC entirely; the deterministic regression above must still run.
func TestNativePipeAcceptsLinkedUACMediumOwner(t *testing.T) {
	primary := testPrimaryToken(t)
	elevation, err := tokenDWORD(primary, windows.TokenElevationType)
	if err != nil {
		t.Fatal(err)
	}
	limited := primary
	switch elevation {
	case 2: // TokenElevationTypeFull
		limited, err = primary.GetLinkedToken()
		if err != nil {
			t.Fatal(err)
		}
		defer limited.Close()
	case 3: // TokenElevationTypeLimited
	case 1: // TokenElevationTypeDefault (standard user or UAC disabled)
		t.Skip("no genuine UAC split token on this host; filtered Medium native regression runs separately")
	default:
		t.Fatalf("unknown elevation type: %d", elevation)
	}
	if kind, err := tokenDWORD(limited, windows.TokenElevationType); err != nil || kind != 3 {
		t.Fatalf("linked token is not UAC Limited: type=%d err=%v", kind, err)
	}
	assertNativeMediumOwner(t, testMediumClientToken(t, limited), false)
}

func testMediumClientToken(t *testing.T, source windows.Token) windows.Token {
	t.Helper()
	var token windows.Token
	if err := windows.DuplicateTokenEx(source, windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE|windows.TOKEN_ADJUST_DEFAULT, nil,
		windows.SecurityImpersonation, windows.TokenImpersonation, &token); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { token.Close() })
	medium, err := windows.StringToSid("S-1-16-8192")
	if err != nil {
		t.Fatal(err)
	}
	label := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: medium, Attributes: windows.SE_GROUP_INTEGRITY}}
	if err := windows.SetTokenInformation(token, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), label.Size()); err != nil {
		t.Fatal(err)
	}
	return token
}

func assertNativeMediumOwner(t *testing.T, token windows.Token, expectFiltered bool) {
	t.Helper()
	if restricted, err := token.IsRestricted(); err != nil || restricted {
		t.Fatalf("owner fixture must have no restricting SIDs: restricted=%v err=%v", restricted, err)
	}
	path, accepted, result := nativePeerEndpoint(t, nativePeerOwner(t))
	type dialResult struct {
		conn net.Conn
		err  error
	}
	dialed := make(chan dialResult, 1)
	go func() {
		runtime.LockOSThread()
		clean := true
		defer func() {
			if clean {
				runtime.UnlockOSThread()
			}
		}()
		if err := windows.SetThreadToken(nil, token); err != nil {
			dialed <- dialResult{err: err}
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c, err := winio.DialPipeAccessImpLevel(ctx, path, windows.GENERIC_READ|windows.GENERIC_WRITE, winio.PipeImpLevelIdentification)
		if err == nil {
			_, err = c.Write([]byte("P"))
		}
		if revert := windows.RevertToSelf(); revert != nil {
			clean = false
			err = fmt.Errorf("test client reversion failed: %w", revert)
		}
		dialed <- dialResult{conn: c, err: err}
	}()
	dial := <-dialed
	if dial.conn != nil {
		defer dial.conn.Close()
	}
	if dial.err != nil {
		t.Fatal("filtered owner could not open/write the test pipe", dial.err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal("filtered Medium owner rejected at native accept", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("filtered Medium authentication timed out")
	}
	c := <-accepted
	if c == nil {
		t.Fatal("filtered Medium owner was not accepted")
	}
	defer c.Close()
	lease, err := c.(*configAuthConn).auth.acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer lease.close()
	retained := lease.peer.(*windowsPeer).token
	if expectFiltered {
		if !testFilteredFlag(t, retained) {
			t.Fatal("pipe identity fell back to an unfiltered token")
		}
	}
	var buf [512]byte
	var size uint32
	if err := windows.GetTokenInformation(retained, windows.TokenIntegrityLevel, &buf[0], uint32(len(buf)), &size); err != nil {
		t.Fatal(err)
	}
	label := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buf[0]))
	if label.Label.Sid.String() != "S-1-16-8192" {
		t.Fatal("native peer did not retain the Medium owner token")
	}
	if err := validatePipeToken(retained, nativePeerOwner(t)); err != nil {
		t.Fatal("retained filtered token failed policy", err)
	}
}

func testFilteredFlag(t *testing.T, token windows.Token) bool {
	t.Helper()
	var flag, size uint32
	if err := windows.GetTokenInformation(token, windows.TokenHasRestrictions, (*byte)(unsafe.Pointer(&flag)), 4, &size); err != nil {
		t.Fatal(err)
	}
	// Native implementations may return a BOOLEAN-sized result here. It is
	// diagnostic only; production policy does not rely on this flag at all.
	if size != 1 && size != 4 {
		t.Fatalf("unexpected filter-flag size: %d", size)
	}
	t.Logf("TokenHasRestrictions=%d (native size %d)", flag, size)
	return flag != 0
}
