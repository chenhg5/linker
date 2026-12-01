package main

import (
	"os"
	"strings"

	"github.com/chenhg5/linker/internal/i18n"
)

// systemLang is the language of the tray menu, notifications and prompts:
// the system's preferred languages (systemLangs, per platform) decide, by
// the same rule as the app's pages.
func systemLang() i18n.Lang {
	return i18n.Detect(systemLangs())
}

// envLangs reads the POSIX locale variables, most specific first. LANGUAGE
// is a list (zh_TW:zh_CN:en).
func envLangs() []string {
	var tags []string
	if v := os.Getenv("LANGUAGE"); v != "" {
		tags = append(tags, strings.Split(v, ":")...)
	}
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			tags = append(tags, v)
		}
	}
	return tags
}
