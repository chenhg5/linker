package daemon

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
)

func TestDelayCache(t *testing.T) {
	var c delayCache
	t0 := time.Now()
	c.record([]core.Delay{{Name: "hk", MS: 120}, {Name: "jp", Error: "timeout"}}, t0)
	c.record([]core.Delay{{Name: "hk", MS: 90}}, t0.Add(time.Minute))
	got := c.fresh(t0.Add(2 * time.Minute))
	if got["hk"].MS != 90 || got["jp"].Error != "timeout" || len(got) != 2 {
		t.Fatalf("fresh = %+v", got)
	}
	// jp was measured 11 minutes ago: gone; hk (10 min) stays.
	got = c.fresh(t0.Add(11 * time.Minute))
	if _, ok := got["jp"]; ok || got["hk"].MS != 90 {
		t.Fatalf("after ttl = %+v", got)
	}
}

// Tests run concurrently (the window, the menu bar, speed picks): -race.
func TestDelayCacheConcurrent(t *testing.T) {
	var c delayCache
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			c.record([]core.Delay{{Name: fmt.Sprint("n", i%5), MS: i}}, time.Now())
		}()
		go func() {
			defer wg.Done()
			_ = c.fresh(time.Now())
		}()
	}
	wg.Wait()
	if n := len(c.fresh(time.Now())); n != 5 {
		t.Fatalf("entries = %d", n)
	}
}

func TestMenuBarSpeedSetting(t *testing.T) {
	home := t.TempDir()
	open := func(app string) *Service {
		s, err := New(Config{Home: home, Core: nopCore{}, SystemProxy: nopProxy{}, AppExe: app})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open("/Applications/Linker.app/Contents/MacOS/linker-app")
	set := s.Settings()
	if set.MenuBarSpeed == nil || !*set.MenuBarSpeed || !s.MenuBarSpeed() {
		t.Fatalf("default = %v", set.MenuBarSpeed)
	}
	off := false
	set.MenuBarSpeed, set.LaunchAtLogin = &off, nil
	if _, err := s.SetSettings(set); err != nil {
		t.Fatal(err)
	}
	if s.MenuBarSpeed() || open("/Applications/Linker.app/Contents/MacOS/linker-app").MenuBarSpeed() {
		t.Fatal("the choice did not stick")
	}
	// Outside the app there is no menu bar.
	cli := open("")
	if cli.Settings().MenuBarSpeed != nil {
		t.Fatal("menu_bar_speed outside the app")
	}
	on := true
	if _, err := cli.SetSettings(api.Settings{Listen: cli.Settings().Listen, MenuBarSpeed: &on}); err == nil {
		t.Fatal("set outside the app")
	}
}
