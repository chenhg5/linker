package daemon

import (
	"context"
	"log"
	"maps"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/neighbor"
	"github.com/chenhg5/linker/internal/profile"
)

func hasDeviceMACRules(r *profile.Resolved) bool {
	var has func([]profile.Rule) bool
	has = func(rules []profile.Rule) bool {
		for _, rule := range rules {
			if rule.Type == profile.RuleSrcMAC || has(rule.Conditions) {
				return true
			}
		}
		return false
	}
	if has(r.Rules) {
		return true
	}
	for _, rules := range r.SubRules {
		if has(rules) {
			return true
		}
	}
	return false
}

func deviceKey(ip, mac string) string {
	if mac != "" {
		return "mac:" + mac
	}
	return "ip:" + ip
}

func parseDeviceIP(raw string) netip.Addr { ip, _ := netip.ParseAddr(raw); return ip.Unmap() }

func (s *Service) deviceNeighbors() map[netip.Addr]string {
	read := s.readNeighbors
	if read == nil {
		read = neighbor.Snapshot
	}
	rows, err := read()
	if err != nil {
		return nil
	}
	return rows
}

func (s *Service) deviceTarget(rawIP, rawMAC string) (netip.Addr, string, error) {
	ip, ok := clientIP(rawIP)
	if rawIP != "" && !ok {
		return ip, "", errorf(api.CodeBadRequest, "use an IP address without a port or prefix", "invalid device IP")
	}
	if rawMAC != "" {
		mac, ok := neighbor.MAC(rawMAC)
		if !ok {
			return ip, "", errorf(api.CodeBadRequest, "use a unicast six-byte MAC address", "invalid device MAC")
		}
		return ip, mac, nil
	}
	if !ok {
		return ip, "", errorf(api.CodeBadRequest, "pass a device IP or MAC", "no device given")
	}
	return ip, s.deviceNeighbors()[ip], nil
}

func (s *Service) NameDevice(req api.DeviceName) (api.Change, error) {
	ip, mac, err := s.deviceTarget(req.IP, req.MAC)
	if err != nil {
		return api.Change{}, err
	}
	name := strings.TrimSpace(req.Name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 || strings.ContainsFunc(name, unicode.IsControl) {
		return api.Change{}, errorf(api.CodeBadRequest, "use at most 80 characters without control characters", "invalid device name")
	}
	key := deviceKey(ip.String(), mac)
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prof.Clone()
	if p.DeviceNames == nil {
		p.DeviceNames = map[string]string{}
	}
	if name == "" {
		delete(p.DeviceNames, key)
	} else {
		p.DeviceNames[key] = name
	}
	ch := sum(api.SumDeviceName, "device %s name: %s", "device", key, "name", name).change(api.Change{DryRun: req.DryRun, Revision: s.rev})
	ch.Changed = s.prof.DeviceNames[key] != p.DeviceNames[key]
	if req.DryRun {
		return ch, nil
	}
	if err := p.Save(s.profilePath()); err != nil {
		return api.Change{}, errorf(api.CodeInternal, "", "save profile: %v", err)
	}
	s.prof, s.rev = p, revision(p)
	ch.Revision, ch.Applied = s.rev, true
	return ch, nil
}

// deviceMACs includes nested conditions and sub-rule tables, so old Helpers
// never see a native MAC predicate whose identity they cannot verify.
func deviceMACs(r *profile.Resolved) map[string][]string {
	out := map[string][]string{}
	var walk func([]profile.Rule)
	walk = func(rs []profile.Rule) {
		for _, rule := range rs {
			if rule.Type == profile.RuleSrcMAC {
				out[rule.Value] = nil
			}
			walk(rule.Conditions)
		}
	}
	walk(r.Rules)
	for _, rs := range r.SubRules {
		walk(rs)
	}
	return out
}
func (s *Service) deviceFallbackAddresses(wanted map[string][]string) map[string][]string {
	out := map[string][]string{}
	for mac := range wanted {
		out[mac] = nil
	}
	locals := s.usage.localAddrs()
	for ip, mac := range s.deviceNeighbors() {
		if _, wanted := out[mac]; wanted && !locals[ip] {
			out[mac] = append(out[mac], netip.PrefixFrom(ip, ip.BitLen()).String())
		}
	}
	for mac := range out {
		sort.Strings(out[mac])
	}
	return out
}

// WatchDeviceBindings bounds the lifetime of an old Helper's address fallback.
// Only changes to a referenced MAC reload it; unrelated LAN churn does not.
func (s *Service) WatchDeviceBindings(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.refreshDeviceBindings()
		}
	}
}
func (s *Service) refreshDeviceBindings() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runDeviceFallback == nil || !s.core.Running() {
		return
	}
	current := s.deviceFallbackAddresses(s.runDeviceFallback)
	if maps.EqualFunc(current, s.runDeviceFallback, slices.Equal[[]string]) {
		return
	}
	err := s.reloadLocked("device neighbor addresses changed", true)
	if err != nil {
		log.Printf("linkerd: could not refresh device address fallback: %v", err)
	}
}
func (s *Service) confirmedDeviceNeighbors() map[netip.Addr]string {
	if s.readNeighbors != nil {
		return s.deviceNeighbors()
	}
	rows, _ := neighbor.FreshSnapshot()
	return rows
}
