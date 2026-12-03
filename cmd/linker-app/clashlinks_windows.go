package main

import (
	"errors"
	"os"

	"golang.org/x/sys/windows/registry"
)

const clashKey = `Software\Classes\clash`

func clashHandlerSupported() bool { return true }

// clashHandlerTakeOver registers clash:// for the current user, as
// registerLinkScheme does linker://, and returns the command that was
// registered for the current user before ("" when none: a machine-wide
// handler then comes back by itself once ours is removed).
func clashHandlerTakeOver() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	prev := ""
	if k, err := registry.OpenKey(registry.CURRENT_USER, clashKey+`\shell\open\command`, registry.QUERY_VALUE); err == nil {
		prev, _, _ = k.GetStringValue("")
		k.Close()
	}
	if err := writeClashKey(`"` + exe + `" "%1"`); err != nil {
		return "", err
	}
	return prev, nil
}

// clashHandlerRestore removes Linker's registration and puts back the
// command that was there.
func clashHandlerRestore(prev string) error {
	for _, sub := range []string{`\shell\open\command`, `\shell\open`, `\shell`, `\DefaultIcon`, ``} {
		if err := registry.DeleteKey(registry.CURRENT_USER, clashKey+sub); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
	}
	if prev == "" {
		return nil
	}
	return writeClashKey(prev)
}

func writeClashKey(command string) error {
	set := func(path, name, value string) error {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue(name, value)
	}
	for _, e := range []struct{ path, name, value string }{
		{clashKey, "", "URL:Clash"},
		{clashKey, "URL Protocol", ""},
		{clashKey + `\shell\open\command`, "", command},
	} {
		if err := set(e.path, e.name, e.value); err != nil {
			return err
		}
	}
	return nil
}
