package helper

import (
	"encoding/json"
	"log"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// flushDNS empties macOS's DNS cache (the helper runs as root).
func flushDNS() {
	_ = exec.Command("/usr/bin/dscacheutil", "-flushcache").Run()
	_ = exec.Command("/usr/bin/killall", "-HUP", "mDNSResponder").Run()
}

const networksetup = "/usr/sbin/networksetup"

// macOS sends DNS queries out of the real network interface, around the
// TUN interface, so the core never sees them (and on a censored network
// the answers are poisoned). While a TUN config runs, every network
// service's DNS server is set to an address inside the interface, where
// the core answers; the previous servers are saved in the helper's folder
// and put back when the core stops, or when the helper starts again after
// a crash.

func dnsBackupPath(dir string) string { return filepath.Join(dir, "dns-backup.json") }

func networkServices() []string {
	out, err := exec.Command(networksetup, "-listallnetworkservices").Output()
	if err != nil {
		return nil
	}
	var svcs []string
	for i, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if i == 0 || line == "" || strings.HasPrefix(line, "*") { // header, disabled services
			continue
		}
		svcs = append(svcs, line)
	}
	return svcs
}

func dnsServers(svc string) []string {
	out, err := exec.Command(networksetup, "-getdnsservers", svc).Output()
	if err != nil {
		return nil
	}
	var ips []string
	for _, line := range strings.Split(string(out), "\n") {
		if _, err := netip.ParseAddr(strings.TrimSpace(line)); err == nil {
			ips = append(ips, strings.TrimSpace(line))
		}
	}
	return ips // none: the service uses the servers DHCP gives it
}

func setDNSServers(svc string, ips []string) {
	args := append([]string{"-setdnsservers", svc}, ips...)
	if len(ips) == 0 {
		args = append(args, "Empty") // back to DHCP's servers
	}
	if out, err := exec.Command(networksetup, args...).CombinedOutput(); err != nil {
		log.Printf("linker helper: set DNS of %s: %v %s", svc, err, out)
	}
}

// pointDNSAt sets every service's DNS to addr, saving the old settings
// first (an existing backup, from a crash, is kept: it holds the user's
// real settings).
func pointDNSAt(dir, addr string) {
	if _, err := os.Stat(dnsBackupPath(dir)); os.IsNotExist(err) {
		backup := map[string][]string{}
		for _, svc := range networkServices() {
			backup[svc] = dnsServers(svc)
		}
		b, _ := json.Marshal(backup)
		if err := os.WriteFile(dnsBackupPath(dir), b, 0o600); err != nil {
			log.Printf("linker helper: save DNS settings: %v; leaving them alone", err)
			return
		}
	}
	for _, svc := range networkServices() {
		setDNSServers(svc, []string{addr})
	}
}

// restoreDNS puts the saved DNS settings back, if any.
func restoreDNS(dir string) {
	b, err := os.ReadFile(dnsBackupPath(dir))
	if err != nil {
		return
	}
	var backup map[string][]string
	if json.Unmarshal(b, &backup) == nil {
		for svc, ips := range backup {
			setDNSServers(svc, ips)
		}
	}
	_ = os.Remove(dnsBackupPath(dir))
}
