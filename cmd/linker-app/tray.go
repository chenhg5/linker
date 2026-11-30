package main

import (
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
}

func newTray(app *application.App, svc *daemon.Service, show func()) *tray {
	t := &tray{app: app, svc: svc, menu: app.NewMenu(), modes: map[string]*application.MenuItem{}}
	t.status = t.menu.Add("Linker").SetEnabled(false)
	t.route = t.menu.Add("").SetEnabled(false).SetHidden(true)
	t.menu.AddSeparator()
	t.toggle = t.menu.Add("Turn On").OnClick(func(*application.Context) { go t.flip() })
	t.sysprox = t.menu.AddCheckbox("Set as System Proxy", false).OnClick(func(c *application.Context) {
		on := c.ClickedMenuItem().Checked()
		go t.do(func() error {
			_, err := svc.SetSystemProxy(api.SystemProxyRequest{Enabled: on})
			return err
		})
	})
	t.menu.AddSeparator()
	for _, m := range []struct{ id, label string }{{"rule", "Rule Mode"}, {"global", "Global Mode"}, {"direct", "Direct Mode"}} {
		mode := m.id
		t.modes[mode] = t.menu.AddRadio(m.label, false).OnClick(func(*application.Context) {
			go t.do(func() error {
				_, err := svc.SetMode(api.ModeRequest{Mode: mode})
				return err
			})
		})
	}
	t.menu.AddSeparator()
	t.menu.Add("Open Linker").OnClick(func(*application.Context) { show() })
	t.menu.Add("Quit Linker").OnClick(func(*application.Context) { app.Quit() })

	t.icon = app.SystemTray.New()
	t.icon.SetTemplateIcon(trayIcon)
	t.icon.SetMenu(t.menu)
	t.refresh()
	go func() {
		for range time.Tick(2 * time.Second) {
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
			t.app.Dialog.Error().SetTitle("Linker").SetMessage(err.Error()).Show()
		})
	}
	t.refresh()
}

func (t *tray) refresh() {
	st := t.svc.Status()
	application.InvokeAsync(func() {
		if st.Running {
			t.status.SetLabel("Linker is on · " + st.Listen)
			t.toggle.SetLabel("Turn Off")
		} else {
			t.status.SetLabel("Linker is off")
			t.toggle.SetLabel("Turn On")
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
