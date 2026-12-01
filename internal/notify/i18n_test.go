package notify

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestAppTextsMatch: the app's pages (web/src/i18n.tsx, note.<code>.title
// and .body) word every notification exactly as the system notification
// does, in English and Chinese.
func TestAppTextsMatch(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "i18n.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	en, zh, end := strings.Index(s, "const en = {"), strings.Index(s, "const zh: Record<Key, string> = {"), strings.Index(s, "const dicts")
	if en < 0 || zh < en || end < zh {
		t.Fatal("cannot find the dictionaries in i18n.tsx")
	}
	read := func(block string) map[string]string {
		m := map[string]string{}
		for _, x := range regexp.MustCompile(`(?m)^\s*"(note\.[^"]+)":\s*("(?:[^"\\]|\\.)*")`).FindAllStringSubmatch(block, -1) {
			m[x[1]], _ = strconv.Unquote(x[2])
		}
		return m
	}
	dicts := [2]map[string]string{read(s[en:zh]), read(s[zh:end])}
	for code, tx := range Texts() {
		for lang, d := range dicts {
			for i, part := range []string{"title", "body"} {
				key := "note." + code + "." + part
				if d[key] != tx[lang][i] {
					t.Errorf("lang %d %s: app %q, system notification %q", lang, key, d[key], tx[lang][i])
				}
			}
		}
	}
	for lang, d := range dicts {
		if len(d) != 2*len(Texts()) {
			t.Errorf("lang %d: %d note.* texts for %d codes", lang, len(d), len(Texts()))
		}
	}
}
