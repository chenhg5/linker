package appicon

import (
	"errors"
	"runtime"
	"testing"
)

func TestNoIconForPlainBinary(t *testing.T) {
	c := NewCache(t.TempDir())
	if _, err := c.Get("/usr/libexec/syspolicyd"); !errors.Is(err, ErrNoIcon) {
		t.Fatalf("err = %v, want ErrNoIcon", err)
	}
}

func TestIconSource(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS bundle layout")
	}
	got := iconSource("/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Helpers/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper")
	if got != "/Applications/Google Chrome.app" {
		t.Fatalf("got %q", got)
	}
}

func TestRealIconOnMac(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs macOS")
	}
	c := NewCache(t.TempDir())
	b, err := c.Get("/System/Applications/Calculator.app/Contents/MacOS/Calculator")
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 100 || string(b[1:4]) != "PNG" {
		t.Fatalf("not a PNG (%d bytes)", len(b))
	}
}
