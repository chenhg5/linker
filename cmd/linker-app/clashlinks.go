package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// clashLinks: whether clash:// links open Linker. Providers' "one-click
// import" buttons use clash://install-config; Linker takes only that
// action from them, the same as linker://install-config. It is off by
// default and never claimed at install time, so another client already set
// up keeps its links: turning it on makes Linker the system's handler, and
// turning it off puts back the one that was there (clashlinks_*.go).
type clashLinks struct {
	path string

	mu sync.Mutex
	st clashState
}

// clashState is kept in the app's data folder (clash-links.json).
type clashState struct {
	On bool `json:"on"`
	// Previous is the handler before Linker took over (an identifier per
	// system: a bundle id, a .desktop file, a registry command), to put back.
	Previous string `json:"previous,omitempty"`
}

func newClashLinks(home string) *clashLinks {
	c := &clashLinks{path: filepath.Join(home, "clash-links.json")}
	if b, err := os.ReadFile(c.path); err == nil {
		_ = json.Unmarshal(b, &c.st)
	}
	return c
}

// supported: this system and build can take over clash:// (not the
// preview app: links are the release app's).
func (c *clashLinks) supported() bool { return c != nil && !isPreview() && clashHandlerSupported() }

func (c *clashLinks) on() bool {
	if !c.supported() {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.st.On
}

// set turns the takeover on or off.
func (c *clashLinks) set(on bool) error {
	if !c.supported() {
		return errors.New("this system or build cannot open clash:// links")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if on == c.st.On {
		return nil
	}
	if on {
		prev, err := clashHandlerTakeOver()
		if err != nil {
			return err
		}
		c.st = clashState{On: true, Previous: prev}
	} else {
		if err := clashHandlerRestore(c.st.Previous); err != nil {
			return err
		}
		c.st = clashState{}
	}
	b, _ := json.Marshal(c.st)
	return os.WriteFile(c.path, b, 0o600)
}

// routes: GET /v1/app/clash-links is {"supported", "on"}; PUT with {"on"}
// turns it on or off.
func (c *clashLinks) routes(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/v1/app/clash-links" {
		return false
	}
	switch r.Method {
	case http.MethodGet:
	case http.MethodPut:
		var req struct {
			On bool `json:"on"`
		}
		if err := decodeAppJSON(r, &req); err != nil {
			writeAppJSON(w, http.StatusBadRequest, map[string]any{"error": "bad_request", "message": err.Error()})
			return true
		}
		if err := c.set(req.On); err != nil {
			writeAppJSON(w, http.StatusConflict, map[string]any{"error": "unavailable", "message": err.Error(), "retryable": false})
			return true
		}
	default:
		return false
	}
	writeAppJSON(w, http.StatusOK, map[string]any{"supported": c.supported(), "on": c.on()})
	return true
}
