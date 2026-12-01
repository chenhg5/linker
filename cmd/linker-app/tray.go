package main

import (
	"fmt"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/daemon"
)

// tray is the menu-bar icon: on/off, system proxy, mode and the selected
// node of the first group, refreshed every two seconds.
type tray struct {
	app     *application.App
	svc     *daemon.Service
	menu    *application.Menu
	status  *application.MenuItem
	toggle  *application.MenuItem
	sysprox *application.MenuItem
	modes   map[string]*application.MenuItem
	route   *application.MenuItem
	icon    *application.SystemTray
	label   string
	txt     trayText
}

// compact formats bytes/s for the menu bar: 0, 980, 12K, 1.2M.
func compact(bps int64) string {
	switch {
	case bps >= 10<<20:
		return fmt.Sprintf("%dM", bps>>20)
	case bps >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(bps)/(1<<20))
	case bps >= 1<<10:
		return fmt.Sprintf("%dK", bps>>10)
	}
	return fmt.Sprintf("%d", bps)
}

func newTray(app *application.App, svc *daemon.Service, show func()) *tray {
	t := &tray{app: app, svc: svc, menu: app.NewMenu(), modes: map[string]*application.MenuItem{}, txt: trayStrings(prefersChinese(), appName())}
	t.status = t.menu.Add(appName()).SetEnabled(false)
	t.route = t.menu.Add("").SetEnabled(false).SetHidden(true)
	t.menu.AddSeparator()
	t.toggle = t.menu.Add(t.txt.turnOn).OnClick(func(*application.Context) { go t.flip() })
	t.sysprox = t.menu.AddCheckbox(t.txt.sysProxy, false).OnClick(func(c *application.Context) {
		on := c.ClickedMenuItem().Checked()
		go t.do(func() error {
			_, err := svc.SetSystemProxy(api.SystemProxyRequest{Enabled: on})
			return err
		})
	})
	t.menu.AddSeparator()
	for _, m := range []struct{ id, label string }{{"rule", t.txt.rule}, {"global", t.txt.global}, {"direct", t.txt.direct}} {
		mode := m.id
		t.modes[mode] = t.menu.AddRadio(m.label, false).OnClick(func(*application.Context) {
			go t.do(func() error {
				_, err := svc.SetMode(api.ModeRequest{Mode: mode})
				return err
			})
		})
	}
	t.menu.AddSeparator()
	t.menu.Add(t.txt.open).OnClick(func(*application.Context) { show() })
	t.menu.Add(t.txt.quit).OnClick(func(*application.Context) { app.Quit() })

	t.icon = app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		t.icon.SetTemplateIcon(trayIcon) // a menu bar glyph that follows light and dark
	} else {
		// Windows and Linux have no template icons: show the app's own icon,
		// and open the window on a left click (the menu is on the right).
		t.icon.SetIcon(appIcon)
		t.icon.OnClick(show)
	}
	t.icon.SetMenu(t.menu)
	t.refresh()
	go func() {
		for range time.Tick(time.Second) {
			t.refresh()
		}
	}()
	return t
}

func (t *tray) flip() {
	t.do(func() error {
		if t.svc.Status().Running {
			_, err := t.svc.Stop()
			return err
		}
		_, err := t.svc.Start(api.StartRequest{SystemProxy: true})
		return err
	})
}

func (t *tray) do(fn func() error) {
	if err := fn(); err != nil {
		application.InvokeAsync(func() {
			t.app.Dialog.Error().SetTitle(appName()).SetMessage(err.Error()).Show()
		})
	}
	t.refresh()
}

func (t *tray) refresh() {
	st := t.svc.Status()
	label := ""
	if st.Running {
		tr := t.svc.Traffic()
		label = "↓" + compact(tr.DownBPS) + " ↑" + compact(tr.UpBPS)
	}
	application.InvokeAsync(func() {
		if label != t.label {
			t.icon.SetLabel(label)
			t.label = label
		}
		if st.Running {
			t.status.SetLabel(t.txt.on + st.Listen)
			t.toggle.SetLabel(t.txt.turnOff)
		} else {
			t.status.SetLabel(t.txt.off)
			t.toggle.SetLabel(t.txt.turnOn)
		}
		t.sysprox.SetChecked(st.SystemProxy != nil && st.SystemProxy.Enabled)
		for id, item := range t.modes {
			item.SetChecked(id == st.Mode)
		}
		if len(st.Groups) > 0 && st.Running {
			g := st.Groups[0]
			now := g.Selected
			if g.Now != "" && g.Now != g.Selected {
				now += " → " + g.Now
			}
			t.route.SetLabel(g.Name + ": " + now).SetHidden(false)
		} else {
			t.route.SetHidden(true)
		}
		t.menu.Update()
	})
}
