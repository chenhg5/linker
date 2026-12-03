//go:build !linux

package main

import "unsafe"

// freeWebView: macOS and Windows end a web view's processes with the view.
func freeWebView(unsafe.Pointer) bool { return false }
