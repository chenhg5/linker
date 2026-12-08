package main

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/daemon"
	"github.com/chenhg5/linker/internal/elevation"
	"github.com/chenhg5/linker/internal/i18n"
	"github.com/chenhg5/linker/internal/traymenu"
)

// tray is the menu-bar (tray) icon and its menu. What the menu shows is
// decided by internal/traymenu from the daemon's state; this only draws it
// and sends clicks to the Service, the same calls the window makes. It
// looks again every second, so changes made in the window, the CLI or by
// an agent show up within a second; the menu is rebuilt only when its
// content changed (traymenu.Model.Key), and otherwise just the speed line
// and the title are updated.
//
// "Apps & sites" needs the apps and sites lists, which cost more to make
// than the status (open connections, the rules): those are read every
// routesEvery and after a choice made in the menu, not every second.
type tray struct {
	app  *application.App
	svc  *daemon.Service
	menu *application.Menu
	icon *application.SystemTray
	show func(page string)

	mu    sync.Mutex // guards the fields below (refresh runs on a ticker and after clicks)
	key   string
	title string
	tip   string
	speed *application.MenuItem

	routesMu sync.Mutex // guards the cached lists below
	apps     []api.AppInfo
	sites    api.Sites
	regions  map[string]api.Region
	appsAt   time.Time // when they were read; zero reads them again
	front    string    // the last app in front other than this one
}

// routesEvery is how often the tray reads the apps and sites lists.
const routesEvery = 5 * time.Second

func newTray(app *application.App, svc *daemon.Service, show func(page string)) *tray {
	t := &tray{app: app, svc: svc, menu: app.NewMenu(), show: show}
	t.icon = app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		t.icon.SetTemplateIcon(trayIcon) // a menu bar glyph that follows light and dark
	} else {
		// Windows and Linux have no template icons: show the app's own icon,
		// and open the window on a left click (the menu is on the right).
		t.icon.SetIcon(appIcon)
		t.icon.OnClick(func() { show("") })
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

// model reads the daemon's state into a menu model.
func (t *tray) model() traymenu.Model {
	st := t.svc.Status()
	in := traymenu.Input{Status: st, Delays: t.svc.Delays().Delays, ShowSpeed: t.svc.MenuBarSpeed(),
		GOOS: runtime.GOOS, Lang: appLang(), Name: appName()}
	if st.Running {
		in.Traffic = t.svc.Traffic()
	}
	in.Apps, in.Sites, in.Regions, in.AppsAt = t.routes()
	in.Front = t.frontApp()
	return traymenu.Build(in)
}

// frontApp is the app in front for "Current App". While this app is in
// front (its window, or the menu if opening it brings this app forward),
// it is the app that was in front before, so the row does not change
// under an open menu.
func (t *tray) frontApp() string {
	f := frontApp()
	t.routesMu.Lock()
	defer t.routesMu.Unlock()
	if f != "" && f != ownBundle() {
		t.front = f
	}
	return t.front
}

// ownBundle is this app's bundle path (".../Linker.app"), or "".
var ownBundle = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if i := strings.Index(exe, ".app/"); i >= 0 {
		return exe[:i+len(".app")]
	}
	return ""
})

// routes are the apps, sites and line regions, read again when older than
// routesEvery.
func (t *tray) routes() ([]api.AppInfo, *api.Sites, map[string]api.Region, time.Time) {
	t.routesMu.Lock()
	defer t.routesMu.Unlock()
	if now := time.Now(); now.Sub(t.appsAt) >= routesEvery {
		t.apps, t.sites, t.regions, t.appsAt = t.svc.Apps().Apps, t.svc.Sites(), t.svc.Regions(), now
	}
	sites := t.sites
	return t.apps, &sites, t.regions, t.appsAt
}

func (t *tray) refresh() {
	m := t.model()
	application.InvokeAsync(func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		// Menu.Update rebuilds every native item, which redraws an open menu
		// and its submenus: once a second that made them flicker and lose the
		// click. Rebuild only when the items changed; the speed line updates
		// its own label in place.
		if k := m.Key(); k != t.key {
			t.key = k
			t.menu.Clear()
			t.speed = nil
			t.add(t.menu, m.Items)
			t.menu.Update()
		} else if it, ok := m.Find(traymenu.SpeedID); ok && t.speed != nil {
			t.speed.SetLabel(it.Label)
		}
		if m.Title != t.title {
			t.icon.SetLabel(m.Title)
			t.title = m.Title
		}
		if m.Tooltip != t.tip {
			t.icon.SetTooltip(m.Tooltip)
			t.tip = m.Tooltip
		}
	})
}

// add draws items into menu.
func (t *tray) add(menu *application.Menu, items []traymenu.Item) {
	for _, it := range items {
		var mi *application.MenuItem
		switch it.Kind {
		case traymenu.Separator:
			menu.AddSeparator()
			continue
		case traymenu.Submenu:
			t.add(menu.AddSubmenu(it.Label), it.Items)
			continue
		case traymenu.Check:
			mi = menu.AddCheckbox(it.Label, it.Checked)
		case traymenu.Radio:
			mi = menu.AddRadio(it.Label, it.Checked)
		default:
			mi = menu.Add(it.Label)
		}
		mi.SetEnabled(!it.Disabled && it.Kind != traymenu.Label)
		if it.ID == traymenu.SpeedID {
			t.speed = mi
		}
		if it.Action.Kind != "" {
			act := it.Action
			mi.OnClick(func(*application.Context) { go t.run(act) })
		}
	}
}

// rereadRoutes makes the next refresh read the apps and sites again, so a
// choice made in the menu shows at once.
func (t *tray) rereadRoutes() {
	t.routesMu.Lock()
	t.appsAt = time.Time{}
	t.routesMu.Unlock()
}

// run carries out a menu action through the Service, then shows the new
// state at once.
func (t *tray) run(a traymenu.Action) {
	var err error
	switch a.Kind {
	case traymenu.ActToggleCore:
		if a.On {
			_, err = t.svc.Start(api.StartRequest{SystemProxy: true})
		} else {
			_, err = t.svc.Stop()
		}
	case traymenu.ActSystemProxy:
		_, err = t.svc.SetSystemProxy(api.SystemProxyRequest{Enabled: a.On})
	case traymenu.ActTUN:
		_, err = t.svc.SetTUN(api.TUNRequest{Enabled: a.On})
	case traymenu.ActElevate:
		err = restartAsAdmin()
		if errors.Is(err, elevation.ErrCancelled) {
			err = errors.New(i18n.Pick(appLang(),
				"Enhanced mode needs administrator rights; nothing was changed.",
				"增强模式需要管理员权限；没有做任何更改。",
				"增強模式需要管理員權限；沒有做任何變更。"))
		} else if errors.Is(err, elevation.ErrUnsupported) {
			err = errors.New(i18n.Pick(appLang(),
				"Restarting as administrator is only available on Windows.",
				"以管理员身份重新启动仅适用于 Windows。",
				"以管理員身分重新啟動僅適用於 Windows。"))
		}
	case traymenu.ActHelper:
		err = t.svc.InstallHelper()
	case traymenu.ActMode:
		_, err = t.svc.SetMode(api.ModeRequest{Mode: a.Mode})
	case traymenu.ActSelect:
		_, err = t.svc.Select(api.SelectRequest{Group: a.Group, Member: a.Member})
	case traymenu.ActLinesFrom:
		_, err = t.svc.SetLinesFrom(api.LinesFromRequest{Source: a.Source})
	case traymenu.ActRouteApp:
		_, err = t.svc.RouteApp(api.AppRoute{Name: a.App, Via: a.Via})
		t.rereadRoutes()
	case traymenu.ActRouteSite:
		_, err = t.svc.RouteSite(api.SiteRouteRequest{Category: a.Category, Domain: a.Domain, Exact: a.Exact, List: a.List, Via: a.Via})
		t.rereadRoutes()
	case traymenu.ActTest:
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, err = t.svc.Test(ctx, api.TestRequest{Group: a.Group})
		cancel()
	case traymenu.ActCopy:
		application.InvokeAsync(func() { t.app.Clipboard.SetText(a.Text) })
	case traymenu.ActOpen:
		application.InvokeAsync(func() { t.show(a.Page) })
	case traymenu.ActQuit:
		application.InvokeAsync(func() { t.app.Quit() })
		return
	}
	// Windows: turning enhanced mode on launched an elevated Linker and this
	// one is quitting; that is not a failure to report.
	var ae *api.Error
	if errors.As(err, &ae) && ae.ReasonCode == api.ReasonAdminRestarting {
		err = nil
	}
	if err != nil {
		application.InvokeAsync(func() {
			t.app.Dialog.Error().SetTitle(appName()).SetMessage(err.Error()).Show()
		})
	}
	t.refresh()
}
