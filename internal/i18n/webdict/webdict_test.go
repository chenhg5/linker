package webdict

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/i18n"
)

// Every language has every key, and no key twice.
func TestSameKeys(t *testing.T) {
	d, err := Load(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(d[i18n.En]) < 1000 {
		t.Fatalf("only %d English texts: the dictionaries were not found", len(d[i18n.En]))
	}
	for _, l := range Langs[1:] {
		for k := range d[i18n.En] {
			if _, ok := d[l][k]; !ok {
				t.Errorf("%s: no %q", l, k)
			}
		}
		for k := range d[l] {
			if _, ok := d[i18n.En][k]; !ok {
				t.Errorf("%s: %q is not an English key", l, k)
			}
		}
	}
}

func TestParse(t *testing.T) {
	src := "const en = {\n  \"a\": \"A \\\"q\\\"\",\n};\nconst zh: Record<Key, string> = {\n  \"a\": \"甲\",\n};\nconst zhTW: Record<Key, string> = {\n  \"a\": \"乙\",\n};\nconst ru: Record<Key, string> = {\n  \"a\": \"А\",\n};\n"
	d, err := Parse(src)
	if err != nil || d[i18n.En]["a"] != `A "q"` || d[i18n.Zh]["a"] != "甲" || d[i18n.ZhTW]["a"] != "乙" || d[i18n.Ru]["a"] != "А" {
		t.Fatalf("%v %v", d, err)
	}
	if _, err := Parse(strings.Replace(src, "zhTW", "zhHK", 1)); err == nil {
		t.Fatal("a missing dictionary passed")
	}
}

// Traditional texts use no Simplified-only characters.
func TestTraditionalHasNoSimplified(t *testing.T) {
	d, err := Load(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range d[i18n.ZhTW] {
		if bad := i18n.SimplifiedIn(v); bad != "" {
			t.Errorf("zh-TW %s: Simplified %q in %q", k, bad, v)
		}
	}
}

var (
	placeholder = regexp.MustCompile(`\{(\w+)[,}]`)
	pluralForm  = regexp.MustCompile(`\b(zero|one|two|few|many|other) \{`)
	pluralHead  = regexp.MustCompile(`\{\w+, plural,`)
)

// names are the placeholders a text uses, each once, sorted.
func names(s string) []string {
	var out []string
	// "one {update}" is a form's text, not a placeholder.
	s = pluralForm.ReplaceAllString(s, " ")
	for _, m := range placeholder.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Russian texts use the English text's placeholders, and every count has
// the four forms Russian needs.
func TestRussianPlaceholdersAndPlurals(t *testing.T) {
	d, err := Load(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for k, ru := range d[i18n.Ru] {
		if en := d[i18n.En][k]; !slices.Equal(names(en), names(ru)) {
			t.Errorf("%s: placeholders %v, the English text has %v", k, names(ru), names(en))
		}
		forms := map[string]int{}
		for _, m := range pluralForm.FindAllStringSubmatch(ru, -1) {
			forms[m[1]]++
		}
		n := len(pluralHead.FindAllString(ru, -1))
		for _, f := range []string{"one", "few", "many", "other"} {
			if forms[f] != n {
				t.Errorf("%s: %d counts but %d %q forms", k, n, forms[f], f)
			}
		}
	}
}
