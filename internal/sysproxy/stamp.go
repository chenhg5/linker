package sysproxy

import (
	"fmt"
	"os"
	"strings"
)

// fileStamp is a text that changes when one of the files is written or
// replaced; a missing file counts as its own state.
func fileStamp(paths ...string) string {
	parts := make([]string, len(paths))
	for i, p := range paths {
		parts[i] = "-"
		if fi, err := os.Stat(p); err == nil {
			parts[i] = fmt.Sprintf("%d/%d", fi.ModTime().UnixNano(), fi.Size())
		}
	}
	return strings.Join(parts, " ")
}
