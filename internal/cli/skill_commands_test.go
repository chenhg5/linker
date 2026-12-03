package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/skill"
)

// The skill only names commands and flags that exist.
func TestSkillCommandsExist(t *testing.T) {
	re := regexp.MustCompile("`linker ([a-z-]+)(?: ([a-z-]+))?([^`]*)`")
	flagRe := regexp.MustCompile(`--([a-z][a-z-]*)`)
	for _, m := range re.FindAllStringSubmatch(string(skill.Content), -1) {
		// A command without a verb, then its flags: `linker schema --brief`.
		if strings.HasPrefix(m[2], "-") {
			m[3], m[2] = " "+m[2]+m[3], ""
		}
		var c *Command
		for _, cmd := range commands {
			if cmd.Noun == m[1] && (cmd.Verb == m[2] || cmd.Verb == "" && m[2] == "") {
				c = cmd
			}
		}
		if c == nil {
			t.Errorf("skill names unknown command %q", strings.TrimSpace(m[0]))
			continue
		}
		for _, f := range flagRe.FindAllStringSubmatch(m[3], -1) {
			if f[1] == "dry-run" && c.DryRun {
				continue
			}
			found := false
			for _, fs := range c.Flags {
				found = found || fs.Name == f[1]
			}
			if !found {
				t.Errorf("%s: no flag --%s", m[0], f[1])
			}
		}
	}
}
