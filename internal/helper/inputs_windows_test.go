package helper

import (
	"errors"
	"testing"
)

func TestWindowsInputRejectsUnsafePathAndHomeBeforeResolution(t *testing.T) {
	for i, path := range rejectedWindowsPaths() {
		// Empty inputs are optional and do not cause any lookup either.
		for _, homeBad := range []bool{false, true} {
			p, home := path, `C:\Users\Owner`
			if homeBad {
				p, home = `C:\Users\Owner\input.pem`, path
			}
			calls := 0
			_, err := validateWindowsInputPath(p, home, func(string) (string, error) { calls++; return "", errors.New("unexpected filesystem lookup") })
			if calls != 0 || err == nil && !(path == "" && !homeBad) {
				t.Fatalf("case %d home=%v: err=%v lookups=%d", i, homeBad, err, calls)
			}
		}
	}
}
func TestWindowsInputResolutionIsStillHomeBound(t *testing.T) {
	home := `C:\Users\Owner`
	for _, outside := range []bool{false, true} {
		p := home + `\input.pem`
		calls := 0
		resolved, err := validateWindowsInputPath(p, home, func(path string) (string, error) {
			calls++
			if outside && path == p {
				return `D:\Other\input.pem`, nil
			}
			return path, nil
		})
		if outside {
			if err == nil {
				t.Fatal("resolved escape accepted")
			}
		} else if err != nil || resolved != p {
			t.Fatal("safe path rejected", err)
		}
		if calls != 2 {
			t.Fatalf("resolution count %d", calls)
		}
	}
}
