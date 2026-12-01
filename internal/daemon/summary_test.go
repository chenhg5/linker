package daemon

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
)

// TestSummaryCallsMatchCodes reads the daemon's source: every sum and
// reason call names a code from api.Summaries or api.Reasons with exactly
// that code's values, the format has one verb per value, and every code
// is used somewhere. Translations rely on the values being there.
func TestSummaryCallsMatchCodes(t *testing.T) {
	consts := apiConsts(t)
	files, _ := filepath.Glob("*.go")
	fset := token.NewFileSet()
	used := map[string]bool{}
	verb := regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z]`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			// Any mention of a code counts as a use (some are set
			// directly, e.g. fetch errors and status).
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "api" {
					if v, ok := consts[sel.Sel.Name]; ok {
						used[v] = true
					}
				}
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := call.Fun.(*ast.Ident)
			if !ok || (fn.Name != "sum" && fn.Name != "reason") {
				return true
			}
			pos := fset.Position(call.Pos())
			codeAt, table := 0, api.Summaries
			if fn.Name == "reason" {
				codeAt, table = 1, api.Reasons
			}
			sel, ok := call.Args[codeAt].(*ast.SelectorExpr)
			if !ok {
				t.Errorf("%s: %s's code is not an api constant", pos, fn.Name)
				return true
			}
			code := consts[sel.Sel.Name]
			want, ok := table[code]
			if !ok {
				t.Errorf("%s: %s (%q) is not in the table", pos, sel.Sel.Name, code)
				return true
			}
			kvAt := codeAt + 1
			if fn.Name == "sum" {
				kvAt = 2
			}
			var names []string
			for i := kvAt; i < len(call.Args); i += 2 {
				lit, ok := call.Args[i].(*ast.BasicLit)
				if !ok {
					t.Errorf("%s: value name %d is not a literal", pos, (i-kvAt)/2)
					continue
				}
				s, _ := strconv.Unquote(lit.Value)
				names = append(names, s)
			}
			if !sameSet(names, want) {
				t.Errorf("%s: %s values %v, the table says %v", pos, code, names, want)
			}
			if fn.Name == "sum" {
				if lit, ok := call.Args[1].(*ast.BasicLit); ok {
					format, _ := strconv.Unquote(lit.Value)
					if n := len(verb.FindAllString(strings.ReplaceAll(format, "%%", ""), -1)); n != len(names) {
						t.Errorf("%s: %q has %d verbs for %d values", pos, format, n, len(names))
					}
				}
			}
			return true
		})
	}
	for _, table := range []map[string][]string{api.Summaries, api.Reasons} {
		for code := range table {
			if !used[code] {
				t.Errorf("code %q is never used", code)
			}
		}
	}
}

// apiConsts maps the names of the Sum* and Reason* constants to their values.
func apiConsts(t *testing.T) map[string]string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "api", "summary.go"))
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, x := range regexp.MustCompile(`(?m)^\t((?:Sum|Reason)\w+)\s*=\s*("[^"]*")`).FindAllStringSubmatch(string(src), -1) {
		m[x[1]], _ = strconv.Unquote(x[2])
	}
	if len(m) < len(api.Summaries)+len(api.Reasons) {
		t.Fatalf("read %d constants, the tables have %d codes", len(m), len(api.Summaries)+len(api.Reasons))
	}
	return m
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}
