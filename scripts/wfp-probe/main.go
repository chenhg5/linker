//go:build windows && amd64

// Command wfp-probe answers one question for the app-block design: does a
// WFP filter on FWPM_CONDITION_ALE_APP_ID accept FWP_MATCH_PREFIX, and does
// it then match every program under a folder? It runs as administrator
// (a GitHub Windows runner), adds filters only in a dynamic session (gone
// when the process exits) and prints what each copy of itself could reach.
//
//	wfp-probe            run the probe
//	wfp-probe dial ADDR  (child) try one TCP connection, print ok or the error
package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	fwpuclnt             = windows.NewLazySystemDLL("fwpuclnt.dll")
	procEngineOpen       = fwpuclnt.NewProc("FwpmEngineOpen0")
	procEngineClose      = fwpuclnt.NewProc("FwpmEngineClose0")
	procSubLayerAdd      = fwpuclnt.NewProc("FwpmSubLayerAdd0")
	procFilterAdd        = fwpuclnt.NewProc("FwpmFilterAdd0")
	procFilterDeleteByID = fwpuclnt.NewProc("FwpmFilterDeleteById0")
	procAppIDFromFile    = fwpuclnt.NewProc("FwpmGetAppIdFromFileName0")
)

type displayData struct {
	name, description *uint16
}

type session struct {
	key        windows.GUID
	display    displayData
	flags      uint32
	txnWaitMS  uint32
	processID  uint32
	sid        *windows.SID
	username   *uint16
	kernelMode int32
	_          [4]byte
}

type byteBlob struct {
	size uint32
	data *byte
}

type subLayer struct {
	key          windows.GUID
	display      displayData
	flags        uint32
	providerKey  *windows.GUID
	providerData byteBlob
	weight       uint16
}

type value0 struct {
	typ uint32
	val uintptr // union
}

type condition struct {
	field     windows.GUID
	matchType uint32
	value     value0
}

type action struct {
	typ        uint32
	filterType windows.GUID
}

type filter struct {
	key                windows.GUID
	display            displayData
	flags              uint32
	providerKey        *windows.GUID
	providerData       byteBlob
	layerKey           windows.GUID
	subLayerKey        windows.GUID
	weight             value0
	numConditions      uint32
	conditions         *condition
	action             action
	_                  [4]byte // C aligns the next union to 8
	providerContextKey windows.GUID
	reserved           *windows.GUID
	filterID           uint64
	effectiveWeight    value0
}

const (
	sessionFlagDynamic = 1
	rpcAuthnWinNT      = 10
	fwpUint8           = 1
	fwpByteBlob        = 12
	matchEqual         = 0
	matchPrefix        = 11
	actionBlock        = 0x1001
)

var (
	layerConnectV4 = windows.GUID{Data1: 0xc38d57d1, Data2: 0x05a7, Data3: 0x4c33, Data4: [8]byte{0x90, 0x4f, 0x7f, 0xbc, 0xee, 0xe6, 0x0e, 0x82}}
	condAppID      = windows.GUID{Data1: 0xd78e1e87, Data2: 0x8644, Data3: 0x4ea5, Data4: [8]byte{0x94, 0x37, 0xd8, 0x09, 0xec, 0xef, 0xc9, 0x71}}
)

func check(name string, r uintptr) error {
	if r != 0 {
		return fmt.Errorf("%s: 0x%08x", name, uint32(r))
	}
	return nil
}

func appID(path string) ([]byte, error) {
	p, _ := windows.UTF16PtrFromString(path)
	var blob *byteBlob
	if err := check("FwpmGetAppIdFromFileName0", must(procAppIDFromFile.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&blob))))); err != nil {
		return nil, err
	}
	// Copied; the WFP buffer is left to the process exit (a probe).
	return append([]byte(nil), unsafe.Slice(blob.data, blob.size)...), nil
}

func must(r uintptr, _ uintptr, _ error) uintptr { return r }

func utf16Text(b []byte) string {
	u := unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)
	return strings.TrimRight(windows.UTF16ToString(u), "\x00")
}

func addBlock(engine uintptr, sub windows.GUID, match uint32, data []byte) (uint64, error) {
	blob := byteBlob{size: uint32(len(data)), data: &data[0]}
	cond := condition{field: condAppID, matchType: match, value: value0{typ: fwpByteBlob, val: uintptr(unsafe.Pointer(&blob))}}
	name, _ := windows.UTF16PtrFromString("wfp-probe")
	f := filter{
		display:       displayData{name: name},
		layerKey:      layerConnectV4,
		subLayerKey:   sub,
		weight:        value0{typ: fwpUint8, val: 15},
		numConditions: 1,
		conditions:    &cond,
		action:        action{typ: actionBlock},
	}
	var id uint64
	err := check("FwpmFilterAdd0", must(procFilterAdd.Call(engine, uintptr(unsafe.Pointer(&f)), 0, uintptr(unsafe.Pointer(&id)))))
	return id, err
}

func dialFrom(exe, addr string) string {
	out, err := exec.Command(exe, "dial", addr).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil && s == "" {
		s = err.Error()
	}
	return s
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "dial" {
		c, err := net.DialTimeout("tcp4", os.Args[2], 5*time.Second)
		if err != nil {
			var errno syscall.Errno
			if errors.As(err, &errno) {
				fmt.Printf("blocked? errno %d (%v)\n", uintptr(errno), err)
			} else {
				fmt.Println("error:", err)
			}
			os.Exit(1)
		}
		c.Close()
		fmt.Println("ok")
		return
	}
	if err := run(); err != nil {
		fmt.Println("FAIL:", err)
		os.Exit(1)
	}
}

func run() error {
	fmt.Printf("sizes: filter=%d (C: 200) condition=%d (C: 40) session=%d (C: 72)\n",
		unsafe.Sizeof(filter{}), unsafe.Sizeof(condition{}), unsafe.Sizeof(session{}))
	if unsafe.Sizeof(filter{}) != 200 || unsafe.Sizeof(condition{}) != 40 || unsafe.Sizeof(session{}) != 72 {
		return errors.New("struct layout does not match the C headers")
	}

	// Copies of this program: one inside the folder, one in a sibling
	// folder whose name starts the same, one elsewhere.
	self, _ := os.Executable()
	// Not under %TEMP%: on the runner that is an 8.3 short path
	// (RUNNER~1), and app IDs compare the literal long path.
	root := `C:\wfp-probe`
	os.RemoveAll(root)
	exes := map[string]string{
		"inside":  filepath.Join(root, "app", "app-1.0.9", "dial.exe"),
		"sibling": filepath.Join(root, "app-other", "dial.exe"),
		"outside": filepath.Join(root, "elsewhere", "dial.exe"),
	}
	src, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	for _, p := range exes {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, src, 0o755); err != nil {
			return err
		}
	}

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	targets := []string{ln.Addr().String(), "1.1.1.1:443"}

	var engine uintptr
	s := session{flags: sessionFlagDynamic}
	if err := check("FwpmEngineOpen0", must(procEngineOpen.Call(0, rpcAuthnWinNT, 0, uintptr(unsafe.Pointer(&s)), uintptr(unsafe.Pointer(&engine))))); err != nil {
		return err
	}
	defer procEngineClose.Call(engine)
	subKey, _ := windows.GenerateGUID()
	name, _ := windows.UTF16PtrFromString("wfp-probe")
	sl := subLayer{key: subKey, display: displayData{name: name}, weight: 0xffff}
	if err := check("FwpmSubLayerAdd0", must(procSubLayerAdd.Call(engine, uintptr(unsafe.Pointer(&sl)), 0))); err != nil {
		return err
	}

	long := make([]uint16, 1024)
	sp, _ := windows.UTF16PtrFromString(exes["inside"])
	n, err := windows.GetLongPathName(sp, &long[0], uint32(len(long)))
	if err != nil || n == 0 {
		return fmt.Errorf("GetLongPathName: %v", err)
	}
	fmt.Printf("long path: %s\n", windows.UTF16ToString(long[:n]))
	inside, err := appID(windows.UTF16ToString(long[:n]))
	if err != nil {
		return err
	}
	text := utf16Text(inside)
	fmt.Printf("app ID of the inside copy: %q (%d bytes)\n", text, len(inside))
	folder := text[:strings.LastIndex(text, `\app\`)+len(`\app\`)]
	prefix := windows.StringToUTF16(folder)
	prefix = prefix[:len(prefix)-1] // no terminating NUL
	prefixBytes := unsafe.Slice((*byte)(unsafe.Pointer(&prefix[0])), len(prefix)*2)
	fmt.Printf("folder prefix: %q\n", folder)

	report := func(label string) {
		for _, who := range []string{"inside", "sibling", "outside"} {
			for _, t := range targets {
				fmt.Printf("  %-22s %-8s -> %-16s %s\n", label, who, t, dialFrom(exes[who], t))
			}
		}
	}
	report("no filter")

	for _, c := range []struct {
		label string
		match uint32
		data  []byte
	}{
		{"EQUAL full app ID", matchEqual, inside},
		{"PREFIX folder", matchPrefix, prefixBytes},
		{"PREFIX full, no NUL", matchPrefix, inside[:len(inside)-2]},
		{"PREFIX full, with NUL", matchPrefix, inside},
		{"PREFIX reversed", matchPrefix, append(append([]byte(nil), inside[:len(inside)-2]...), 'z', 0, 'z', 0, 0, 0)},
	} {
		id, err := addBlock(engine, subKey, c.match, c.data)
		if err != nil {
			fmt.Printf("%s: filter refused: %v\n", c.label, err)
			continue
		}
		fmt.Printf("%s: filter added (id %d)\n", c.label, id)
		report(c.label)
		if err := check("FwpmFilterDeleteById0", must(procFilterDeleteByID.Call(engine, uintptr(id)))); err != nil {
			return err
		}
	}
	return nil
}
