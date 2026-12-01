package profile

import (
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// Rule types (Surge/Clash names).
const (
	RuleDomain        = "DOMAIN"
	RuleDomainSuffix  = "DOMAIN-SUFFIX"
	RuleDomainKeyword = "DOMAIN-KEYWORD"
	RuleDomainRegex   = "DOMAIN-REGEX"
	RuleIPCIDR        = "IP-CIDR"
	RuleSrcIPCIDR     = "SRC-IP-CIDR"
	RuleGeoIP         = "GEOIP"
	RuleGeoSite       = "GEOSITE"
	RuleProcessName   = "PROCESS-NAME"
	RuleProcessPath   = "PROCESS-PATH"
	RuleDstPort       = "DST-PORT"
	RuleSrcPort       = "SRC-PORT"
	RuleProtocol      = "PROTOCOL"
	RuleIPASN         = "IP-ASN"
	RuleSubnet        = "SUBNET"
	RuleNetwork       = "NETWORK"
	RuleRuleSet       = "RULE-SET"
	RuleInboundUser   = "IN-USER" // proxy username of the local inbound (per-browser routing)
	RuleMatch         = "MATCH"
)

// RuleTypes lists supported rule types, in documentation order.
var RuleTypes = []string{
	RuleDomain, RuleDomainSuffix, RuleDomainKeyword, RuleDomainRegex,
	RuleIPCIDR, RuleSrcIPCIDR, RuleGeoIP, RuleGeoSite,
	RuleProcessName, RuleProcessPath, RuleDstPort, RuleSrcPort, RuleProtocol, RuleIPASN, RuleSubnet, RuleNetwork,
	RuleRuleSet, RuleInboundUser, RuleAnd, RuleOr, RuleNot, RuleMatch,
}

var ruleAliases = map[string]string{
	"IP-CIDR6":  RuleIPCIDR,
	"FINAL":     RuleMatch,
	"DEST-PORT": RuleDstPort,
	"PROCESS":   RuleProcessName,
}

// Rule is one parsed rule line.
type Rule struct {
	Type   string `json:"type"`
	Value  string `json:"value,omitempty"`
	Policy string `json:"policy"`
	// NoResolve skips DNS resolution for IP rules on domain requests.
	NoResolve bool   `json:"no_resolve,omitempty"`
	Line      string `json:"line"`
	// Conditions are an AND, OR or NOT rule's parts (rules without policy).
	Conditions []Rule `json:"conditions,omitempty"`
}

// ParseRule parses TYPE,VALUE,POLICY[,no-resolve] (MATCH,POLICY for the final rule).
func ParseRule(line string) (Rule, error) {
	parts := strings.Split(line, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	typ := strings.ToUpper(parts[0])
	if a, ok := ruleAliases[typ]; ok {
		typ = a
	}
	if isLogical(typ) {
		return parseLogical(typ, line)
	}
	r := Rule{Type: typ, Line: strings.TrimSpace(line)}
	if typ == "USER-AGENT" {
		return r, fmt.Errorf("USER-AGENT is unsupported: HTTPS User-Agent matching requires MITM, which Linker does not provide; use PROCESS-NAME, DOMAIN or IN-USER instead")
	}
	if typ == RuleMatch {
		if len(parts) != 2 || parts[1] == "" {
			return r, fmt.Errorf("want MATCH,POLICY")
		}
		r.Policy = normalizePolicy(parts[1])
		return r, nil
	}
	if len(parts) < 3 || parts[1] == "" || parts[2] == "" {
		return r, fmt.Errorf("want TYPE,VALUE,POLICY")
	}
	r.Value, r.Policy = parts[1], normalizePolicy(parts[2])
	for _, opt := range parts[3:] {
		switch strings.ToLower(opt) {
		case "no-resolve":
			r.NoResolve = true
		case "":
		default:
			return r, fmt.Errorf("unknown option %q", opt)
		}
	}
	switch typ {
	case RuleDomain, RuleDomainSuffix, RuleDomainKeyword, RuleProcessName, RuleProcessPath, RuleRuleSet, RuleInboundUser:
	case RuleGeoIP, RuleGeoSite:
		r.Value = strings.ToLower(r.Value)
	case RuleDomainRegex:
		if _, err := regexp.Compile(r.Value); err != nil {
			return r, fmt.Errorf("bad regex: %w", err)
		}
	case RuleIPCIDR, RuleSrcIPCIDR:
		if _, err := netip.ParsePrefix(r.Value); err != nil {
			return r, fmt.Errorf("bad CIDR %q", r.Value)
		}
	case RuleDstPort, RuleSrcPort:
		lo, _, err := parsePortRange(r.Value)
		if err != nil {
			return r, err
		}
		if typ == RuleSrcPort && lo == 0 {
			return r, fmt.Errorf("SRC-PORT must be between 1 and 65535")
		}
	case RuleSubnet:
		if _, err := SubnetMatcher(r.Value); err != nil {
			return r, err
		}
	case RuleIPASN:
		n, err := strconv.ParseUint(strings.TrimPrefix(strings.ToUpper(r.Value), "AS"), 10, 32)
		if err != nil || n == 0 {
			return r, fmt.Errorf("IP-ASN must be an AS number from 1 to 4294967295")
		}
		r.Value = strconv.FormatUint(n, 10)
	case RuleProtocol:
		r.Value = strings.ToLower(r.Value)
		switch r.Value {
		case "http", "https", "tcp", "udp", "quic":
		default:
			return r, fmt.Errorf("PROTOCOL must be HTTP, HTTPS, TCP, UDP or QUIC")
		}
	case RuleNetwork:
		r.Value = strings.ToLower(r.Value)
		if r.Value != "tcp" && r.Value != "udp" {
			return r, fmt.Errorf("NETWORK must be tcp or udp")
		}
	default:
		return r, fmt.Errorf("unsupported rule type %q (supported: %s)", typ, strings.Join(RuleTypes, ", "))
	}
	return r, nil
}

func normalizePolicy(p string) string {
	switch strings.ToUpper(p) {
	case "DIRECT":
		return PolicyDirect
	case "REJECT", "REJECT-DROP", "REJECT-TINYGIF", "REJECT-NO-DROP":
		return PolicyReject
	}
	return p
}

// parsePortRange accepts "443" or "8000-9000".
func parsePortRange(s string) (int, int, error) {
	lo, hi, isRange := strings.Cut(s, "-")
	a, err := strconv.Atoi(lo)
	if err != nil || a < 0 || a > 65535 {
		return 0, 0, fmt.Errorf("bad port %q", s)
	}
	if !isRange {
		return a, a, nil
	}
	b, err := strconv.Atoi(hi)
	if err != nil || b < a || b > 65535 {
		return 0, 0, fmt.Errorf("bad port range %q", s)
	}
	return a, b, nil
}

// PortRange exposes parsePortRange for other packages.
func PortRange(s string) (int, int, error) { return parsePortRange(s) }
