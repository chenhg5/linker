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
func init() { ruleset.CompileBinary = compileRuleSet }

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
