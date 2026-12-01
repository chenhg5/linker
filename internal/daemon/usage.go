package daemon

import (
	"encoding/json"
	"net/url"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
)

// usageDays is how many days of usage stats.json keeps.
const usageDays = 90

// usageOther is the app name of connections whose program is unknown.
const usageOther = "Other"

// usageLog counts bytes per day, by app and by line (the last hop of a
// connection's route: a node, DIRECT or REJECT), and keeps them in
// stats.json under the home directory.
type usageLog struct {
	sample sync.Mutex // one sampleUsage at a time
	// last is the byte count already counted for each open connection.
	last map[string][2]int64

	mu    sync.Mutex
	path  string
	days  map[string]*usageDay // by local date, 2006-01-02
	dirty bool
}

// usageDay is one day in stats.json.
type usageDay struct {
	Apps    map[string]*[2]int64 `json:"apps"` // name -> [up, down]
	Vias    map[string]*[2]int64 `json:"vias"`
	Devices map[string]*[2]int64 `json:"devices,omitempty"`
}

type usageFile struct {
	Version int                  `json:"version"`
	Days    map[string]*usageDay `json:"days"`
}

func (u *usageLog) load(path string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.path, u.days = path, map[string]*usageDay{}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var f usageFile
	if json.Unmarshal(b, &f) == nil && f.Days != nil {
		u.days = f.Days
	}
}

func (u *usageLog) save() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.dirty || u.path == "" {
		return
	}
	u.pruneLocked(time.Now())
	b, err := json.Marshal(usageFile{Version: 1, Days: u.days})
	if err != nil {
		return
	}
	tmp := u.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, u.path) == nil {
		u.dirty = false
	}
}

// pruneLocked drops days older than usageDays.
func (u *usageLog) pruneLocked(now time.Time) {
	cut := now.AddDate(0, 0, -usageDays+1).Format(time.DateOnly)
	for d := range u.days {
		if d < cut {
			delete(u.days, d)
		}
	}
}

// count adds bytes to day under app and via.
func (u *usageLog) count(day, app, via string, up, down int64, source ...string) {
	if up <= 0 && down <= 0 {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	d := u.days[day]
	if d == nil {
		d = &usageDay{Apps: map[string]*[2]int64{}, Vias: map[string]*[2]int64{}, Devices: map[string]*[2]int64{}}
		u.days[day] = d
	}
	add := func(m map[string]*[2]int64, k string) {
		v := m[k]
		if v == nil {
			v = new([2]int64)
			m[k] = v
		}
		v[0] += max(up, 0)
		v[1] += max(down, 0)
	}
	if d.Devices == nil {
		d.Devices = map[string]*[2]int64{}
	}
	if len(source) > 0 && source[0] != "" {
		add(d.Devices, source[0])
	}
	add(d.Apps, app)
	add(d.Vias, via)
	u.dirty = true
}

func usageApp(c core.Connection) string {
	if c.Process == "" {
		return usageOther
	}
	return displayName(c.Process)
}

func usageVia(c core.Connection) string {
	if len(c.Chain) == 0 {
		return usageOther
	}
	return c.Chain[len(c.Chain)-1]
}

// sampleUsage counts what open connections moved since the last sample
// and what newly closed ones moved before they closed. It also feeds the
// request history (pollClosed).
func (s *Service) sampleUsage(now time.Time) {
	u := &s.usage
	u.sample.Lock()
	defer u.sample.Unlock()
	if u.last == nil {
		u.last = map[string][2]int64{}
	}
	day := now.Format(time.DateOnly)
	locals := localAddresses()
	step := func(c core.Connection) {
		prev := u.last[c.ID]
		u.count(day, usageApp(c), usageVia(c), c.Upload-prev[0], c.Download-prev[1], sourceDeviceIP(c, locals))
	}
	open := map[string]bool{}
	sampled := false
	if st, ok := s.core.(core.Stats); ok && s.core.Running() {
		if conns, err := st.Connections(); err == nil {
			sampled = true
			for _, c := range conns {
				step(c)
				u.last[c.ID] = [2]int64{max(c.Upload, u.last[c.ID][0]), max(c.Download, u.last[c.ID][1])}
				open[c.ID] = true
			}
		}
	}
	for _, c := range s.pollClosed() {
		step(c)
		delete(u.last, c.ID)
	}
	// A failed snapshot must not discard counters: the next successful
	// sample would count all of an open connection again.
	if !sampled && s.core.Running() {
		return
	}
	// Connections gone without a close report (the core stopped) are
	// counted up to their last sample.
	for id := range u.last {
		if !open[id] {
			delete(u.last, id)
		}
	}
}

// Usage reports bytes per day and month, by app and by line. Query:
// days (default 30, at most 90).
func (s *Service) Usage(v url.Values) (api.Usage, error) {
	days := 30
	if d := v.Get("days"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 {
			return api.Usage{}, errorf(api.CodeBadRequest, "pass a number of days, 1 to 90", "bad days %q", d)
		}
		days = min(n, usageDays)
	}
	now := time.Now()
	from := now.AddDate(0, 0, -days+1).Format(time.DateOnly)
	u := &s.usage
	u.mu.Lock()
	defer u.mu.Unlock()
	out := api.Usage{Days: []api.UsageDay{}, Months: []api.UsageDay{}}
	months := map[string]*usageDay{}
	var dates []string
	for d := range u.days {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	for _, d := range dates {
		day := u.days[d]
		if d >= from {
			out.Days = append(out.Days, usageEntry(d, day))
		}
		m := d[:7]
		if months[m] == nil {
			months[m] = &usageDay{Apps: map[string]*[2]int64{}, Vias: map[string]*[2]int64{}, Devices: map[string]*[2]int64{}}
		}
		merge(months[m].Apps, day.Apps)
		merge(months[m].Vias, day.Vias)
		merge(months[m].Devices, day.Devices)
	}
	var ms []string
	for m := range months {
		ms = append(ms, m)
	}
	sort.Strings(ms)
	for _, m := range ms {
		out.Months = append(out.Months, usageEntry(m, months[m]))
	}
	return out, nil
}

func merge(dst, src map[string]*[2]int64) {
	for k, v := range src {
		if dst[k] == nil {
			dst[k] = new([2]int64)
		}
		dst[k][0] += v[0]
		dst[k][1] += v[1]
	}
}

func usageEntry(date string, d *usageDay) api.UsageDay {
	list := func(m map[string]*[2]int64) []api.UsageItem {
		out := make([]api.UsageItem, 0, len(m))
		for k, v := range m {
			out = append(out, api.UsageItem{Name: k, Up: v[0], Down: v[1]})
		}
		sort.Slice(out, func(i, j int) bool {
			a, b := out[i].Up+out[i].Down, out[j].Up+out[j].Down
			if a != b {
				return a > b
			}
			return out[i].Name < out[j].Name
		})
		return out
	}
	e := api.UsageDay{Date: date, Apps: list(d.Apps), Vias: list(d.Vias), Devices: list(d.Devices)}
	for _, a := range e.Apps {
		e.Up += a.Up
		e.Down += a.Down
	}
	return e
}
