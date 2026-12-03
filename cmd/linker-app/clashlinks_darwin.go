//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework CoreServices -framework CoreFoundation
#include <CoreServices/CoreServices.h>
#include <stdlib.h>

static CFStringRef cfstr(const char *s) { return CFStringCreateWithCString(NULL, s, kCFStringEncodingUTF8); }

// The bundle id handling scheme now, or NULL; the caller frees it.
static char *linker_default_handler(const char *scheme) {
	CFStringRef s = cfstr(scheme);
	CFStringRef h = LSCopyDefaultHandlerForURLScheme(s);
	CFRelease(s);
	if (h == NULL) return NULL;
	CFIndex n = CFStringGetMaximumSizeForEncoding(CFStringGetLength(h), kCFStringEncodingUTF8) + 1;
	char *out = malloc(n);
	if (!CFStringGetCString(h, out, n, kCFStringEncodingUTF8)) { free(out); out = NULL; }
	CFRelease(h);
	return out;
}

static int linker_set_handler(const char *scheme, const char *bundle) {
	CFStringRef s = cfstr(scheme), b = cfstr(bundle);
	OSStatus st = LSSetDefaultHandlerForURLScheme(s, b);
	CFRelease(s); CFRelease(b);
	return (int)st;
}

static char *linker_bundle_id(void) {
	CFBundleRef main = CFBundleGetMainBundle();
	if (main == NULL) return NULL;
	CFStringRef id = CFBundleGetIdentifier(main);
	if (id == NULL) return NULL;
	CFIndex n = CFStringGetMaximumSizeForEncoding(CFStringGetLength(id), kCFStringEncodingUTF8) + 1;
	char *out = malloc(n);
	if (!CFStringGetCString(id, out, n, kCFStringEncodingUTF8)) { free(out); return NULL; }
	return out;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// macOS: Linker's Info.plist does not declare clash (that would offer it
// for clash:// links even with the takeover off). Turning it on asks Launch
// Services to make this bundle the handler; whether macOS accepts a scheme
// the bundle does not declare is checked on a Mac (docs/links.md).

func clashHandlerSupported() bool { return bundleID() != "" }

func bundleID() string {
	p := C.linker_bundle_id()
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

func clashHandler() string {
	cs := C.CString("clash")
	defer C.free(unsafe.Pointer(cs))
	p := C.linker_default_handler(cs)
	if p == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p)
}

func setClashHandler(bundle string) error {
	cs, cb := C.CString("clash"), C.CString(bundle)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(cb))
	if st := C.linker_set_handler(cs, cb); st != 0 {
		return fmt.Errorf("macOS refused to change the clash:// handler (%d)", int(st))
	}
	if got := clashHandler(); got != bundle {
		return fmt.Errorf("macOS kept %q as the clash:// handler", got)
	}
	return nil
}

func clashHandlerTakeOver() (string, error) {
	me := bundleID()
	prev := clashHandler()
	if prev == me {
		prev = ""
	}
	return prev, setClashHandler(me)
}

// clashHandlerRestore puts back the app that was the handler. With none
// before, Launch Services cannot unset one: Linker stays the handler but,
// with the takeover off, only brings its window up for clash:// links.
func clashHandlerRestore(prev string) error {
	if prev == "" {
		return nil
	}
	return setClashHandler(prev)
}
