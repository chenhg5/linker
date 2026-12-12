package revgen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chenhg5/linker/internal/helperrev"
)

// revision.txt is the revision of this source tree: when Helper code or a
// module it uses changes, `make helper-revision` must be run, so apps
// reinstall the Helper (and only then).
func TestRevisionCurrent(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go list")
	}
	wd, _ := os.Getwd()
	root, err := FindRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	if got != helperrev.Revision {
		t.Fatalf("internal/helperrev/revision.txt is %q, the source tree is %q: Helper code changed; run `make helper-revision` and commit it", helperrev.Revision, got)
	}
	again, err := Compute(root)
	if err != nil || again != got {
		t.Fatalf("not stable: %q then %q (%v)", got, again, err)
	}
}

// Hash: the same files give the same revision; a change to a package file
// or a module version changes it; tests and line endings do not.
func TestHash(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hash := func(mods ...string) string {
		h, err := Hash(dir, []string{"a", "b/c"}, mods)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	write("a/a.go", "package a\n")
	write("b/c/c.go", "package c\n")
	write("other/o.go", "package other\n")
	base := hash("x@v1.0.0")
	if hash("x@v1.0.0") != base {
		t.Fatal("not stable")
	}
	write("a/a_test.go", "package a // a test\n")
	write("other/o.go", "package other // not the Helper's\n")
	if hash("x@v1.0.0") != base {
		t.Fatal("a test file or another package changed the revision")
	}
	write("a/a.go", "package a\r\n")
	if hash("x@v1.0.0") != base {
		t.Fatal("line endings changed the revision")
	}
	if hash("x@v1.0.1") == base {
		t.Fatal("a module version did not change the revision")
	}
	write("b/c/c.go", "package c // changed\n")
	if hash("x@v1.0.0") == base {
		t.Fatal("a Helper file did not change the revision")
	}
	write("b/c/new.go", "package c\n")
	if h := hash("x@v1.0.0"); h == base {
		t.Fatal("a new Helper file did not change the revision")
	}
}
