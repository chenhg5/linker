// Command linker-app is the Linker desktop app (Wails v3). The app is the
// daemon: it runs linkerd in-process, serves the UI and its /v1 API to the
// webview without a network port, and also listens on loopback so the
// `linker` CLI and agents can drive the same instance.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/chenhg5/linker/internal/autostart"
	"github.com/chenhg5/linker/internal/cli"
	"github.com/chenhg5/linker/internal/client"
	"github.com/chenhg5/linker/internal/core/singbox"
	"github.com/chenhg5/linker/internal/daemon"
	"github.com/chenhg5/linker/internal/webui"
)

//go:embed build/tray-template.png
var trayIcon []byte

//go:embed build/icon-256.png
var appIcon []byte

// quitForUpdate quits the app so an update can replace it (set once the
// app exists).
var quitForUpdate = func() {}

func main() {
	if handled, err := dispatchHelper(os.Args[1:]); handled {
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	home, err := appHome()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(home+"/app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		log.SetOutput(logFile)
	}

	// Restarted by the app itself: wait for the old Linker to quit.
	if err := waitForPrevious(home); err != nil {
		return err
	}
	webkitSandbox()

	// The app comes first: a second launch (Windows and Linux open
	// linker:// links that way) hands its arguments to the running app and
	// exits inside application.New, before anything below reads the daemon
	// file, binds a port or touches the system proxy. Requests wait for
	// the daemon's handler, set once it runs.
	links := &linkHandler{scheme: linkScheme()}
	var handler atomic.Pointer[http.Handler]
	assets := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h := handler.Load(); h != nil {
			(*h).ServeHTTP(w, r)
			return
		}
		http.Error(w, "Linker is starting", http.StatusServiceUnavailable)
	})
	stop := func() {}
	stopShortcuts := func() {}
	daemonDone := make(chan error, 1)
	ns := notifications.New()
	app := application.New(application.Options{
		Name:           appName(),
		Services:       []application.Service{application.NewService(ns)},
		Description:    "Agent-friendly proxy client",
		Icon:           appIcon,
		Assets:         application.AssetOptions{Handler: assets},
		SingleInstance: singleInstance(home, links),
		// The GTK and Wayland app id: matches dev.linker.app.desktop, so
		// docks show Linker's name and icon for the window.
		Linux: application.LinuxOptions{ApplicationID: autostart.Label},
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyRegular,
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		OnShutdown: func() {
			// Stops the core and restores the system proxy.
			stopShortcuts()
			stop()
			select {
			case <-daemonDone:
			case <-time.After(8 * time.Second):
			}
		},
	})
	// macOS delivers opened links as an event (also at launch); Windows
	// and Linux pass them as an argument, which Wails reports the same way.
	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		if u := e.Context().URL(); links.isLink(u) {
			links.handle(u)
		}
	})

	// One daemon per home: if the CLI's daemon (or another app) is running,
	// say so instead of fighting over the profile.
	if c, err := client.New(home); err == nil {
		var st map[string]any
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := c.Do(ctx, http.MethodGet, "/v1/status", nil, &st)
		cancel()
		if err == nil {
			return errors.New("another Linker daemon is already running for " + home + "; quit it (linker daemon) first")
		}
	}

	exe, _ := os.Executable()
	noUpdates := ""
	if isPreview() {
		noUpdates = "a preview build; it is rebuilt, not updated"
	}
	svc, err := daemon.New(daemon.Config{Home: home, Core: cli.DaemonCore(singbox.New(), helperLabel()), AppExe: exe,
		InstallHelper: installHelper, InstallUpdate: updateInstaller(), NoUpdates: noUpdates})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	stop = cancel
	ready := make(chan struct{})
	go func() {
		daemonDone <- daemon.Run(ctx, svc, daemon.RunOptions{Addr: apiAddr(), Ready: ready})
	}()
	select {
	case <-ready:
	case err := <-daemonDone:
		cancel()
		return fmt.Errorf("daemon: %w", err)
	}
	installCLI()
	registerLinkScheme()

	quitForUpdate = func() {
		time.Sleep(300 * time.Millisecond) // let the API answer first
		app.Quit()
	}

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            appName(),
		Width:            1120,
		Height:           740,
		MinWidth:         860,
		MinHeight:        560,
		URL:              "/",
		BackgroundColour: application.NewRGB(246, 246, 248),
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 44,
			Backdrop:                application.MacBackdropTranslucent,
		},
	})
	// Closing the window keeps Linker running in the menu bar. A Linux
	// desktop that shows no tray icons (plain GNOME) would leave no way back
	// to the window, and none to quit: there, closing the window quits.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !trayShown() {
			return
		}
		window.Hide()
		e.Cancel()
	})
	// show brings the window up, on page (a page id such as "policies")
	// when given; the UI switches pages on a "linker-go" event.
	show := func(page string) {
		window.Show()
		window.Focus()
		if page != "" {
			window.ExecJS(fmt.Sprintf(`window.dispatchEvent(new CustomEvent("linker-go", {detail: %q}))`, page))
		}
	}
	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { show("") })

	menuTray := newTray(app, svc, show)
	shortcuts := newHotkeys(app, svc, window, show, menuTray.refresh)
	stopShortcuts = shortcuts.Stop
	api := daemon.InProcessHandler(svc)
	ui := webui.Handler()
	var withApp http.Handler = appRoutes(svc, links, shortcuts, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			api.ServeHTTP(w, r)
			return
		}
		ui.ServeHTTP(w, r)
	}))
	handler.Store(&withApp)

	links.ready(svc, show)
	appNotifier = newNotifier(ns, svc, window, show)
	return app.Run()
}
