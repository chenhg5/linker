package singbox

import (
	"bytes"

	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/chenhg5/linker/internal/ruleset"
)

// Rule lists Linker converts are stored as binary rule sets: loading a
// geosite-sized list from JSON makes sing-box allocate about 300 MB, the
// binary form under 10 MB (internal/ruleset's memory test). The set is
// built straight from Linker's own structure, never through JSON.
func init() {
	ruleset.CompileBinary = compileRuleSet
	ruleset.CheckBinary = checkRuleSet
	ruleset.ReadBinary = readRuleSet
}

// readRuleSet reads a .srs for offline checks: the domain and IP
// conditions of each rule, which the core matches as any of them; a rule
// with any other condition, or a logical one, is marked Other.
func readRuleSet(b []byte) (ruleset.Set, error) {
	compat, err := srs.Read(bytes.NewReader(b), true)
	if err != nil {
		return ruleset.Set{}, err
	}
	plain, err := compat.Upgrade()
	if err != nil {
		return ruleset.Set{}, err
	}
	var set ruleset.Set
	for _, r := range plain.Rules {
		if r.Type != C.RuleTypeDefault && r.Type != "" {
			set.Rules = append(set.Rules, ruleset.SetRule{Other: true})
			continue
		}
		d := r.DefaultOptions
		rest := d
		rest.Domain, rest.DomainSuffix, rest.DomainKeyword, rest.DomainRegex, rest.IPCIDR = nil, nil, nil, nil, nil
		rest.DomainMatcher, rest.IPSet = nil, nil
		set.Rules = append(set.Rules, ruleset.SetRule{
			Domain:        d.Domain,
			DomainSuffix:  d.DomainSuffix,
			DomainKeyword: d.DomainKeyword,
			DomainRegex:   d.DomainRegex,
			IPCIDR:        d.IPCIDR,
			Other:         rest.IsValid() || rest.Invert,
		})
	}
	return set, nil
}

// checkRuleSet reads a downloaded .srs all the way through, as the core
// would load it: a cut-off or damaged file must not replace a good copy.
func checkRuleSet(b []byte) error {
	_, err := srs.Read(bytes.NewReader(b), true)
	return err
}

func compileRuleSet(set ruleset.Set) ([]byte, error) {
	plain := option.PlainRuleSet{Rules: make([]option.HeadlessRule, 0, len(set.Rules))}
	for _, r := range set.Rules {
		plain.Rules = append(plain.Rules, option.HeadlessRule{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultHeadlessRule{
				Domain:        r.Domain,
				DomainSuffix:  r.DomainSuffix,
				DomainKeyword: r.DomainKeyword,
				DomainRegex:   r.DomainRegex,
				IPCIDR:        r.IPCIDR,
				ProcessName:   r.ProcessName,
				ProcessPath:   r.ProcessPath,
				Port:          r.Port,
				PortRange:     r.PortRange,
			},
		})
	}
	var b bytes.Buffer
	// Version 2: what the JSON form used, readable by any core Linker
	// runs (including an older Linker Helper).
	if err := srs.Write(&b, plain, C.RuleSetVersion2); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
