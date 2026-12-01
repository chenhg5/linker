package profile

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/chenhg5/linker/internal/surgeconf"
)

// MaxModuleRules is how many rules one module may have.
const MaxModuleRules = 5000

// Module is a set of rules, hosts and per-domain DNS servers that can be
// turned on and off as a whole (Linker's own YAML, or a Surge .sgmodule).
// Rules keep the policy they name; a policy Linker does not have is
// mapped when the module is used.
type Module struct {
	Name        string               `yaml:"name" json:"name"`
	Description string               `yaml:"description,omitempty" json:"description,omitempty"`
	Rules       []string             `yaml:"rules,omitempty" json:"rules,omitempty"`
	Hosts       map[string]HostValue `yaml:"hosts,omitempty" json:"hosts,omitempty"`
	DNSPolicy   []DNSPolicy          `yaml:"dns_policy,omitempty" json:"dns_policy,omitempty"`
}

// ModuleSkip is a part of a module that was not taken: a whole section
// (its line count) or one line, and why.
type ModuleSkip struct {
	Section string `json:"section"`
	Line    int    `json:"line,omitempty"`  // one line; 0 for a whole section
	Lines   int    `json:"lines,omitempty"` // lines in a skipped section
	Reason  string `json:"reason"`
}

// Sections Linker never takes from a Surge module, and why.
var skippedSections = map[string]string{
	"mitm":           "MITM needs a trusted root certificate; Linker does not decrypt HTTPS",
	"script":         "scripts are never run",
	"url rewrite":    "URL rewriting needs MITM, which Linker does not do",
	"header rewrite": "header rewriting needs MITM, which Linker does not do",
	"body rewrite":   "body rewriting needs MITM, which Linker does not do",
	"map local":      "local mapping needs MITM, which Linker does not do",
	"panel":          "panels run scripts, which are never run",
	"proxy":          "a module does not add lines; use a subscription",
	"proxy group":    "a module does not add policy groups",
}

// rejectAlias maps Surge's REJECT variants to REJECT.
var rejectAlias = regexp.MustCompile(`(?i),REJECT-(TINYGIF|DROP|NO-DROP|200)(,|$)`)

// ParseModule reads a module: Linker's YAML (name, description, rules,
// hosts, dns_policy) or a Surge .sgmodule (#!name, #!desc, [Rule], [Host],
// DNS servers in [General]). What it does not take is listed with the
// reason; scripts, MITM and rewrites are never taken. A rule naming a
// remote list (RULE-SET with a URL) is skipped too: Linker does not fetch
// what a module points at.
func ParseModule(body []byte) (*Module, []ModuleSkip, error) {
	text := strings.TrimPrefix(string(body), "\ufeff")
	var (
		m     *Module
		skips []ModuleSkip
		err   error
	)
	if surgeconf.LooksLike(text) || strings.HasPrefix(strings.TrimSpace(text), "#!") {
		m, skips, err = parseSurgeModule(text)
	} else {
		m, skips, err = parseLinkerModule(body)
	}
	if err != nil {
		return nil, nil, err
	}
	if len(m.Rules) > MaxModuleRules {
		return nil, skips, fmt.Errorf("the module has %d rules; a module may have at most %d", len(m.Rules), MaxModuleRules)
	}
	if len(m.Rules) == 0 && len(m.Hosts) == 0 && len(m.DNSPolicy) == 0 {
		return nil, skips, fmt.Errorf("the module has no rules, hosts or DNS servers Linker can use")
	}
	return m, skips, nil
}

func parseLinkerModule(body []byte) (*Module, []ModuleSkip, error) {
	var m Module
	dec := yaml.NewDecoder(bytes.NewReader(body))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, nil, fmt.Errorf("not a Linker module (YAML with name, rules, hosts, dns_policy) or a Surge .sgmodule: %w", err)
	}
	var skips []ModuleSkip
	rules := m.Rules
	m.Rules = nil
	for i, line := range rules {
		if r, why := moduleRule(line); why != "" {
			skips = append(skips, ModuleSkip{Section: "rules", Line: i + 1, Reason: why})
		} else {
			m.Rules = append(m.Rules, r)
		}
	}
	hosts := m.Hosts
	m.Hosts = nil
	for name, v := range hosts {
		if _, errs := hostEntries(map[string]HostValue{normalizeHostName(name): v}); len(errs) > 0 {
			skips = append(skips, ModuleSkip{Section: "hosts", Reason: "unsupported mapping for " + name})
			continue
		}
		if m.Hosts == nil {
			m.Hosts = map[string]HostValue{}
		}
		m.Hosts[normalizeHostName(name)] = v
	}
	policy := m.DNSPolicy
	m.DNSPolicy = nil
	for _, p := range policy {
		if err := CheckDNSServer(p.Server); err != nil {
			skips = append(skips, ModuleSkip{Section: "dns_policy", Reason: "unsupported DNS server for " + p.Match})
			continue
		}
		m.DNSPolicy = append(m.DNSPolicy, DNSPolicy{Match: NormalizeDNSMatch(p.Match), Server: p.Server})
	}
	return &m, skips, nil
}

func parseSurgeModule(text string) (*Module, []ModuleSkip, error) {
	m := &Module{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "#!name="); ok {
			m.Name = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(line, "#!desc="); ok {
			m.Description = strings.TrimSpace(v)
		}
	}
	entries, err := surgeconf.Parse(text)
	if err != nil {
		return nil, nil, err
	}
	var skips []ModuleSkip
	sectionLines := map[string]int{}
	for _, e := range entries {
		if _, skip := skippedSections[e.Section]; skip {
			sectionLines[e.Section]++
			continue
		}
		switch e.Section {
		case "rule":
			if r, why := moduleRule(e.Value); why != "" {
				skips = append(skips, ModuleSkip{Section: "Rule", Line: e.Line, Reason: why})
			} else {
				m.Rules = append(m.Rules, r)
			}
		case "host":
			f, err := surgeconf.Fields(e.Value)
			if err != nil {
				skips = append(skips, ModuleSkip{Section: "Host", Line: e.Line, Reason: "invalid value"})
				continue
			}
			if len(f) == 1 && strings.HasPrefix(strings.ToLower(f[0]), "server:") {
				server := strings.TrimSpace(f[0][len("server:"):])
				if CheckDNSServer(server) != nil {
					skips = append(skips, ModuleSkip{Section: "Host", Line: e.Line, Reason: "unsupported DNS server"})
					continue
				}
				m.DNSPolicy = append(m.DNSPolicy, DNSPolicy{Match: NormalizeDNSMatch(e.Key), Server: server})
				continue
			}
			vals := HostValue{}
			for _, v := range f {
				vals = append(vals, surgeconf.Value(v))
			}
			name := normalizeHostName(e.Key)
			if _, errs := hostEntries(map[string]HostValue{name: vals}); len(errs) > 0 {
				skips = append(skips, ModuleSkip{Section: "Host", Line: e.Line, Reason: "unsupported mapping"})
				continue
			}
			if m.Hosts == nil {
				m.Hosts = map[string]HostValue{}
			}
			m.Hosts[name] = vals
		case "general":
			// A module's DNS servers would answer every lookup, not only its
			// own domains: they are listed, not used ([Host] server: is).
			switch strings.ToLower(e.Key) {
			case "dns-server", "encrypted-dns-server":
				skips = append(skips, ModuleSkip{Section: "General", Line: e.Line, Reason: e.Key + " changes every lookup; set DNS in Settings instead"})
			default:
				skips = append(skips, ModuleSkip{Section: "General", Line: e.Line, Reason: e.Key + " is not taken from modules"})
			}
		default:
			sectionLines[e.Section]++
		}
	}
	names := make([]string, 0, len(sectionLines))
	for s := range sectionLines {
		names = append(names, s)
	}
	sort.Strings(names)
	for _, s := range names {
		why, known := skippedSections[s]
		if !known {
			why = "section is not supported"
		}
		skips = append(skips, ModuleSkip{Section: surgeSectionTitle(s), Lines: sectionLines[s], Reason: why})
	}
	if m.Name == "" {
		return nil, skips, fmt.Errorf("the module has no #!name line")
	}
	return m, skips, nil
}

// surgeSectionTitle writes a section's name as Surge does ([URL Rewrite]).
func surgeSectionTitle(s string) string {
	switch s {
	case "mitm":
		return "MITM"
	case "url rewrite":
		return "URL Rewrite"
	}
	words := strings.Fields(s)
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// moduleRule checks one rule of a module and normalizes it, or says why
// it is skipped.
func moduleRule(line string) (string, string) {
	line = rejectAlias.ReplaceAllString(strings.TrimSpace(line), ",REJECT$2")
	upper := strings.ToUpper(line)
	if strings.HasPrefix(upper, "USER-AGENT,") || strings.HasPrefix(upper, "URL-REGEX,") {
		return "", "needs MITM, which Linker does not do"
	}
	if strings.Contains(upper, "RULE-SET,HTTP") || strings.Contains(upper, "DOMAIN-SET,") {
		return "", "names a remote rule list: subscribe to it as a rule list instead"
	}
	r, err := ParseRule(line)
	if err != nil {
		return "", "unsupported or invalid rule"
	}
	if r.Type == RuleMatch {
		return "", "a module cannot set the final rule"
	}
	return r.Line, ""
}
