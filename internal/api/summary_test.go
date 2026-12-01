package api

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestCodesTranslated: the app (web/src/i18n.tsx) has every summary and
// reason code in English and Chinese, and a translation uses only the
// values its code has.
func TestCodesTranslated(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "i18n.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	en, zh := strings.Index(s, "const en = {"), strings.Index(s, "const zh: Record<Key, string> = {")
	end := strings.Index(s, "const dicts")
	if en < 0 || zh < en || end < zh {
		t.Fatal("cannot find the en and zh dictionaries in i18n.tsx")
	}
	dicts := map[string]map[string]string{"en": entries(t, s[en:zh]), "zh": entries(t, s[zh:end])}
	placeholder := regexp.MustCompile(`\{(\w+)\}`)
	check := func(prefix string, table map[string][]string, extra ...string) {
		for code, args := range table {
			for lang, d := range dicts {
				// sub.http's text has variants by status; each counts.
				keys := []string{prefix + code}
				for _, k := range []string{prefix + code + ".404", prefix + code + ".denied", prefix + code + ".hint"} {
					if _, ok := d[k]; ok {
						keys = append(keys, k)
					}
				}
				for _, k := range keys {
					text, ok := d[k]
					if !ok {
						t.Errorf("%s: no %q", lang, k)
						continue
					}
					for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
						if !slices.Contains(args, m[1]) && !slices.Contains(extra, m[1]) {
							t.Errorf("%s %q uses {%s}; %s has %v", lang, k, m[1], code, args)
						}
					}
				}
			}
		}
	}
	check("chg.", Summaries)
	check("reason.", Reasons)
	// The suffixes the app adds for new_group and selected.
	for lang, d := range dicts {
		for _, k := range []string{"chg.newGroup", "chg.selected"} {
			if d[k] == "" {
				t.Errorf("%s: no %q", lang, k)
			}
		}
	}
}

// entries reads `"key": "text",` lines of one dictionary.
func entries(t *testing.T, block string) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, x := range regexp.MustCompile(`(?m)^\s*"([^"]+)":\s*("(?:[^"\\]|\\.)*")`).FindAllStringSubmatch(block, -1) {
		v, err := strconv.Unquote(x[2])
		if err != nil {
			v = x[2] // a JS-only escape; the placeholders are still readable
		}
		m[x[1]] = v
	}
	if len(m) < 100 {
		t.Fatalf("read only %d entries", len(m))
	}
	return m
}
