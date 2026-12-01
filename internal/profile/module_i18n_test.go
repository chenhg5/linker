package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The app translates every reason a module part is skipped: each code has
// mod.reason.<code> in English and Chinese (web/src/i18n.tsx), with the
// same English text.
func TestSkipReasonsTranslated(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "i18n.tsx"))
	if err != nil {
		t.Skip("web sources not present")
	}
	src := string(b)
	for code, en := range SkipReasons {
		key := `"mod.reason.` + code + `": `
		if n := strings.Count(src, key); n != 2 {
			t.Errorf("%s: %d entries, want en and zh", key, n)
		}
		if !strings.Contains(src, key+`"`+en+`"`) {
			t.Errorf("%s: the English text differs from %q", key, en)
		}
	}
}
