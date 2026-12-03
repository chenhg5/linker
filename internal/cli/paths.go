package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/chenhg5/linker/internal/api"
)

// credentialDirs are folders under the home directory that hold keys and
// tokens. Linker writes no export or backup there: a mistyped or
// suggested path must not drop a file next to (or over) someone's keys.
var credentialDirs = []string{".ssh", ".gnupg", ".aws", ".azure", ".kube", ".docker", filepath.Join(".config", "gcloud")}

// checkOutputPath refuses a file inside a credential folder of the home
// directory, following symbolic links in the folder part.
func checkOutputPath(path string) error {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil
	}
	dir := filepath.Dir(abs)
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	for _, d := range credentialDirs {
		root := filepath.Join(home, d)
		if dir == root || strings.HasPrefix(dir, root+string(filepath.Separator)) {
			return &api.Error{Code: api.CodeBadRequest, Message: "will not write into " + filepath.Join("~", d),
				Suggestion: "that folder holds keys and tokens; write the file somewhere else"}
		}
	}
	return nil
}
