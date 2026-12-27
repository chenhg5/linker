// Scratch: how often does macOS answer no font?
package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <pthread.h>
static int probe(int n) {
	int bad = 0;
	for (int i = 0; i < n; i++) @autoreleasepool {
		if ([NSFont monospacedSystemFontOfSize:[NSFont menuBarFontOfSize:0].pointSize - 1 weight:NSFontWeightRegular] == nil) bad++;
	}
	return bad;
}
static int main_thread(void) { return pthread_main_np(); }
*/
import "C"

import (
	"fmt"
	"runtime"
	"sync"
	"time"
)

func init() { runtime.LockOSThread() }

func main() {
	run := func(name string, calls, per int) {
		start, bad, off := time.Now(), 0, 0
		for range calls {
			bad += int(C.probe(C.int(per)))
			if C.main_thread() == 0 {
				off++
			}
		}
		fmt.Printf("%-34s %d lookups, %d empty, %d calls off the main thread, %v\n", name, calls*per, bad, off, time.Since(start).Round(time.Millisecond))
	}
	run("main thread, one C call", 1, 100000)
	run("main thread, a C call each", 100000, 1)
	var wg sync.WaitGroup
	wg.Go(func() { run("goroutine, thread not locked", 100000, 1) })
	wg.Wait()
	for range 4 {
		wg.Go(func() { run("four at once", 50000, 1) })
	}
	wg.Wait()
}
