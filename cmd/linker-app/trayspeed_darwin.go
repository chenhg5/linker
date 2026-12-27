//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
#include "trayspeed_darwin.h"

static NSStatusBarButton *linker_status_button_in(NSView *v) {
	if ([v isKindOfClass:[NSStatusBarButton class]]) return (NSStatusBarButton *)v;
	for (NSView *s in v.subviews) {
		NSStatusBarButton *b = linker_status_button_in(s);
		if (b != nil) return b;
	}
	return nil;
}

// The glyph alone, kept while the two lines are shown.
static NSImage *linker_glyph;

static bool linker_two_lines(const char *up, const char *down) {
	@autoreleasepool {
		NSStatusBarButton *b = nil;
		for (NSWindow *w in [NSApp windows]) {
			if (w.contentView != nil && (b = linker_status_button_in(w.contentView)) != nil) break;
		}
		if (b == nil) return false;
		if (up == NULL) {
			if (linker_glyph != nil) {
				b.image = linker_glyph;
				[linker_glyph release];
				linker_glyph = nil;
				[b setAccessibilityLabel:nil];
			}
			return true;
		}
		if (linker_glyph == nil) {
			if (b.image == nil) return false; // Wails sets it a moment after the start
			linker_glyph = [b.image retain];
		}
		NSString *u = [NSString stringWithUTF8String:up], *d = [NSString stringWithUTF8String:down];
		NSImage *image = linker_speed_image(linker_glyph, u, d, [[NSStatusBar systemStatusBar] thickness]);
		if (image == nil) return false;
		b.image = image;
		// The text is in the image: VoiceOver reads this instead.
		[b setAccessibilityLabel:[NSString stringWithFormat:@"%@, %@", u, d]];
		return true;
	}
}
*/
import "C"

import "unsafe"

// trayTwoLines draws the speed next to the menu bar icon on two lines
// (traymenu.Model.Lines), or with none only the icon again. Wails has no
// call for it, so the image is set on the status item's button. Call it on
// the UI thread; false when there is no status item yet.
func trayTwoLines(lines [2]string) bool {
	if lines == ([2]string{}) {
		return bool(C.linker_two_lines(nil, nil))
	}
	up, down := C.CString(lines[0]), C.CString(lines[1])
	defer C.free(unsafe.Pointer(up))
	defer C.free(unsafe.Pointer(down))
	return bool(C.linker_two_lines(up, down))
}
