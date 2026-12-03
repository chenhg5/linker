package main

import (
	"fmt"
	"log"
	"net/url"
	"slices"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/chenhg5/linker/internal/autostart"
	"github.com/chenhg5/linker/internal/daemon"
)

// mainWindow owns the app's one window. It may not exist: started silently
// at login, or closed in lightweight mode (the web view freed, only the
// tray and the core left), it is built when it is next shown.
type mainWindow struct {
	app  *application.App
	svc  *daemon.Service
	opts application.WebviewWindowOptions

	mu sync.Mutex
	w  *application.WebviewWindow
}

// startHidden reports whether the app was opened at login to start
// silently (the login entry passes autostart.HiddenArg).
func startHidden(args []string) bool { return slices.Contains(args, autostart.HiddenArg) }

// current is the window if it exists.
func (m *mainWindow) current() *application.WebviewWindow {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.w
}

// ensure returns the window, building it (hidden or not, on page when
// given) if there is none. built says it was just built.
func (m *mainWindow) ensure(hidden bool, page string) (w *application.WebviewWindow, built bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.w != nil {
		return m.w, false
	}
	o := m.opts
	o.Hidden = hidden
	if page != "" {
		o.URL = "/#" + url.PathEscape(page) // the UI opens the page in the hash
	}
	w = m.app.Window.NewWithOptions(o)
	// Closing the window keeps Linker running in the tray (menu bar): it
	// hides, or in lightweight mode it goes, freeing its web view. A Linux
	// desktop that shows no tray icons (plain GNOME) would leave no way
	// back to the window, and none to quit: there, closing it quits.
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !trayShown() {
			go m.app.Quit()
			return
		}
		if m.svc.LightweightWindow() {
			m.mu.Lock()
			if m.w == w {
				m.w = nil
			}
			m.mu.Unlock()
			// Hooks run before Wails destroys the window, off the GTK
			// thread: end the web process there while the view exists.
			var ended bool
			application.InvokeSync(func() { ended = freeWebView(w.NativeWindow()) })
			log.Printf("window closed (lightweight mode): web view freed (web process ended: %v); the tray and the core keep running", ended)
			return
		}
		w.Hide()
		e.Cancel()
	})
	m.w = w
	return w, true
}

// show brings the window up, building it if needed, on page (a page id
// such as "policies") when given; a window already built switches pages on
// a "linker-go" event.
func (m *mainWindow) show(page string) {
	w, built := m.ensure(false, page)
	w.Show()
	w.Focus()
	if page != "" && !built {
		w.ExecJS(fmt.Sprintf(`window.dispatchEvent(new CustomEvent("linker-go", {detail: %q}))`, page))
	}
}

// inFront reports whether the window exists, shows and has the focus.
func (m *mainWindow) inFront() bool {
	w := m.current()
	return w != nil && w.IsVisible() && w.IsFocused()
}
