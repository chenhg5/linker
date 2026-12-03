package secretstore

import (
	"os"
	"path/filepath"
)

func open(home string) Store {
	dir := filepath.Join(home, "secrets")
	if os.Geteuid() == 0 {
		// A system service has no login keychain to write to.
		return &fileStore{dir: dir, note: "Linker runs as a system service (root) and cannot use the login keychain: secrets are kept in an encrypted file in its folder"}
	}
	if _, err := os.Stat("/usr/bin/security"); err != nil {
		return &fileStore{dir: dir, note: "the keychain tool is missing: secrets are kept in an encrypted file in Linker's folder"}
	}
	return newKeychain(home, runSecurity)
}
