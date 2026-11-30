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
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/chenhg5/linker/internal/client"
	"github.com/chenhg5/linker/internal/core/singbox"
	"github.com/chenhg5/linker/internal/daemon"
	"github.com/chenhg5/linker/internal/webui"
)

//go:embed build/tray-template.png
var trayIcon []byte

//go:embed build/icon-256.png
var appIcon []byte

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	home, err := daemon.DefaultHome()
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
	svc, err := daemon.New(daemon.Config{Home: home, Core: singbox.New(), AppExe: exe})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	daemonDone := make(chan error, 1)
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

	api := daemon.InProcessHandler(svc)
	ui := webui.Handler()
	assets := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/") {
			api.ServeHTTP(w, r)
			return
		}
		ui.ServeHTTP(w, r)
	})

	app := application.New(application.Options{
		Name:        "Linker",
		Description: "Agent-friendly proxy client",
		Icon:        appIcon,
		Assets:      application.AssetOptions{Handler: assets},
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyRegular,
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		OnShutdown: func() {
			// Stops the core and restores the system proxy.
			cancel()
			select {
			case <-daemonDone:
			case <-time.After(8 * time.Second):
			}
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Linker",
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
	// Closing the window keeps Linker running in the menu bar.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		window.Hide()
		e.Cancel()
	})
	show := func() {
		window.Show()
		window.Focus()
	}
	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { show() })

	newTray(app, svc, show)
	return app.Run()
}

// apiAddr is the loopback address for the CLI and agents.
func apiAddr() string {
	if a := os.Getenv("LINKER_API_ADDR"); a != "" {
		return a
	}
	return "127.0.0.1:9097"
}
