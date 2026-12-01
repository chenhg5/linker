// Package ruleset reads the rule lists people subscribe to (Surge RULE-SET
// and DOMAIN-SET lists, Clash rule-providers, sing-box rule sets) and turns
// them into one sing-box rule set the core can load from a file. It is
// pure: no network, no core.
package ruleset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Formats of a converted list, as sing-box names them.
const (
	FormatBinary = "binary" // .srs, kept as is
	FormatSource = "source" // sing-box JSON
)

// List is a converted rule list.
type List struct {
	// Format is FormatBinary (Data is the .srs as fetched) or FormatSource.
	Format string
	// Data is what to write to the rule-set file.
	Data []byte
	// Kind names what was read: "sing-box binary", "sing-box", "clash",
	// "surge" (classical lines) or "domains" (a plain domain list).
	Kind string
	// Rules counts the entries kept; Skipped those Linker cannot express
	// (USER-AGENT, URL-REGEX, AND/OR, ...).
	Rules, Skipped int
}

// Empty is a valid source rule set that matches nothing, used until a
// list's first download.
var Empty = []byte(`{"version":2,"rules":[{"domain":["linker.invalid"]}]}`)

// Convert reads a fetched list in any supported format.
func Convert(body []byte) (*List, error) {
	b := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	if len(b) == 0 {
		return nil, fmt.Errorf("the list is empty")
	}
	if bytes.HasPrefix(b, []byte("SRS")) {
		return &List{Format: FormatBinary, Data: body, Kind: "sing-box binary", Rules: -1}, nil
	}
	if b[0] == '{' {
		var src struct {
			Version int               `json:"version"`
			Rules   []json.RawMessage `json:"rules"`
		}
		if err := json.Unmarshal(b, &src); err != nil {
			return nil, fmt.Errorf("JSON list: %w", err)
		}
		if src.Version == 0 || src.Rules == nil {
			return nil, fmt.Errorf("JSON list is not a sing-box rule set (no version and rules)")
		}
		return &List{Format: FormatSource, Data: b, Kind: "sing-box", Rules: len(src.Rules)}, nil
	}
	kind := "surge"
	var items []string
	if payload, ok := clashPayload(b); ok {
		kind, items = "clash", payload
	} else {
		for _, line := range strings.Split(string(b), "\n") {
			items = append(items, line)
		}
	}
	var a acc
	classical := false
	for _, it := range items {
		it = strings.TrimSpace(it)
		if i := strings.Index(it, "#"); i == 0 || (i > 0 && kind == "clash") {
			it = strings.TrimSpace(it[:i])
		}
		if strings.HasPrefix(it, "//") || strings.HasPrefix(it, ";") {
			continue
		}
		it = strings.Trim(it, `'"`)
		if it == "" {
			continue
		}
		if strings.Contains(it, ",") {
			classical = true
			a.classical(it)
			continue
		}
		a.bare(it)
	}
	if !classical && kind == "surge" {
		kind = "domains"
	}
	if a.rules() == 0 {
		return nil, fmt.Errorf("no rules Linker understands in the list (%d skipped)", a.skipped)
	}
	data, err := a.json()
	if err != nil {
		return nil, err
	}
	return &List{Format: FormatSource, Data: data, Kind: kind, Rules: a.rules(), Skipped: a.skipped}, nil
}

// clashPayload reads a Clash rule-provider file (YAML with payload:).
func clashPayload(b []byte) ([]string, bool) {
	if !bytes.Contains(b, []byte("payload:")) {
		return nil, false
	}
	var y struct {
		Payload []string `yaml:"payload"`
	}
	if err := yaml.Unmarshal(b, &y); err != nil || y.Payload == nil {
		return nil, false
	}
	return y.Payload, true
}

type acc struct {
	domain, suffix, keyword, regex, cidr, process, processPath []string
	ports                                                      []int
	portRanges                                                 []string
	skipped                                                    int
	seen                                                       map[string]bool
}

func (a *acc) add(list *[]string, v string) {
	if a.seen == nil {
		a.seen = map[string]bool{}
	}
	k := fmt.Sprintf("%p|%s", list, v)
	if a.seen[k] {
		return
	}
	a.seen[k] = true
	*list = append(*list, v)
}

func (a *acc) rules() int {
	return len(a.domain) + len(a.suffix) + len(a.keyword) + len(a.regex) + len(a.cidr) +
		len(a.process) + len(a.processPath) + len(a.ports) + len(a.portRanges)
}

// bare is a DOMAIN-SET line, a Clash domain/ipcidr payload item, or a CIDR.
func (a *acc) bare(v string) {
	if c, ok := cidr(v); ok {
		a.add(&a.cidr, c)
		return
	}
	switch {
	case strings.HasPrefix(v, "+."):
		a.add(&a.suffix, v[2:])
	case strings.HasPrefix(v, "*."):
		a.add(&a.suffix, v[2:])
	case strings.HasPrefix(v, "."):
		a.add(&a.suffix, v[1:])
	case strings.ContainsAny(v, "*/ "):
		a.skipped++
	default:
		a.add(&a.domain, v)
	}
}

// classical is TYPE,VALUE[,POLICY][,no-resolve]; a policy is ignored (the
// rule that references the list sets it).
func (a *acc) classical(line string) {
	f := strings.Split(line, ",")
	typ, v := strings.ToUpper(strings.TrimSpace(f[0])), strings.TrimSpace(f[1])
	if v == "" {
		a.skipped++
		return
	}
	switch typ {
	case "DOMAIN":
		a.add(&a.domain, v)
	case "DOMAIN-SUFFIX", "HOST-SUFFIX":
		a.add(&a.suffix, strings.TrimPrefix(v, "."))
	case "DOMAIN-KEYWORD", "HOST-KEYWORD":
		a.add(&a.keyword, v)
	case "DOMAIN-REGEX":
		a.add(&a.regex, v)
	case "DOMAIN-WILDCARD":
		if strings.HasPrefix(v, "*.") && !strings.Contains(v[2:], "*") {
			a.add(&a.suffix, v[2:])
		} else {
			a.skipped++
		}
	case "IP-CIDR", "IP-CIDR6", "IP6-CIDR":
		if c, ok := cidr(v); ok {
			a.add(&a.cidr, c)
		} else {
			a.skipped++
		}
	case "PROCESS-NAME":
		a.add(&a.process, v)
	case "PROCESS-PATH":
		a.add(&a.processPath, v)
	case "DST-PORT", "DEST-PORT":
		lo, hi, ok := strings.Cut(v, "-")
		if !ok {
			lo, hi, ok = strings.Cut(v, ":")
		}
		if ok {
			l, e1 := strconv.Atoi(lo)
			h, e2 := strconv.Atoi(hi)
			if e1 == nil && e2 == nil && l > 0 && l <= h && h < 65536 {
				a.portRanges = append(a.portRanges, fmt.Sprintf("%d:%d", l, h))
				return
			}
		} else if n, err := strconv.Atoi(v); err == nil && n > 0 && n < 65536 {
			a.ports = append(a.ports, n)
			return
		}
		a.skipped++
	default:
		a.skipped++
	}
}

func cidr(v string) (string, bool) {
	if _, n, err := net.ParseCIDR(v); err == nil {
		return n.String(), true
	}
	if ip := net.ParseIP(v); ip != nil {
		if ip.To4() != nil {
			return ip.String() + "/32", true
		}
		return ip.String() + "/128", true
	}
	return "", false
}

// json builds the rule set. Within one sing-box rule, domain and IP fields
// match if any matches, but process and port fields must all match too, so
// those go into rules of their own (rules of a set match if any matches).
func (a *acc) json() ([]byte, error) {
	type obj = map[string]any
	var rules []obj
	dest := obj{}
	put := func(m obj, k string, v []string) {
		if len(v) > 0 {
			m[k] = v
		}
	}
	put(dest, "domain", a.domain)
	put(dest, "domain_suffix", a.suffix)
	put(dest, "domain_keyword", a.keyword)
	put(dest, "domain_regex", a.regex)
	put(dest, "ip_cidr", a.cidr)
	if len(dest) > 0 {
		rules = append(rules, dest)
	}
	if len(a.process) > 0 {
		rules = append(rules, obj{"process_name": a.process})
	}
	if len(a.processPath) > 0 {
		rules = append(rules, obj{"process_path": a.processPath})
	}
	if len(a.ports) > 0 {
		rules = append(rules, obj{"port": a.ports})
	}
	if len(a.portRanges) > 0 {
		rules = append(rules, obj{"port_range": a.portRanges})
	}
	return json.Marshal(obj{"version": 2, "rules": rules})
}
