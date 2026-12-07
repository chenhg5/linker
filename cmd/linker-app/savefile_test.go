package main

import "testing"

func TestCleanFileName(t *testing.T) {
	for in, want := range map[string]string{
		"linker-backup-2026-12-07.json": "linker-backup-2026-12-07.json",
		"../../etc/passwd":              "passwd",
		`C:\Users\x\a.json`:             "a.json",
		"a:b*c?.zip":                    "a_b_c_.zip",
		"":                              "linker-file",
		"..":                            "linker-file",
	} {
		if got := cleanFileName(in); got != want {
			t.Errorf("cleanFileName(%q) = %q, want %q", in, got, want)
		}
	}
}
