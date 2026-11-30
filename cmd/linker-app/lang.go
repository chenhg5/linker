package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// prefersChinese reports whether the user's first preferred language is
// Chinese (macOS AppleLanguages, else LANG / LC_ALL).
func prefersChinese() bool {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			// ( "zh-Hans-CN", "en-US" )
			for _, line := range strings.Split(string(out), "\n") {
				l := strings.Trim(strings.TrimSpace(line), `",()`)
				if l != "" {
					return strings.HasPrefix(strings.ToLower(l), "zh")
				}
			}
		}
	}
	for _, k := range []string{"LC_ALL", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return strings.HasPrefix(strings.ToLower(v), "zh")
		}
	}
	return false
}

// trayText holds the menu-bar strings in one language.
type trayText struct {
	on, off, turnOn, turnOff, sysProxy, rule, global, direct, open, quit string
}

func trayStrings(zh bool) trayText {
	if zh {
		return trayText{
			on: "Linker 已开启 · ", off: "Linker 已关闭", turnOn: "开启", turnOff: "关闭",
			sysProxy: "设为系统代理", rule: "规则模式", global: "全局模式", direct: "直连模式",
			open: "打开 Linker", quit: "退出 Linker",
		}
	}
	return trayText{
		on: "Linker is on · ", off: "Linker is off", turnOn: "Turn On", turnOff: "Turn Off",
		sysProxy: "Set as System Proxy", rule: "Rule Mode", global: "Global Mode", direct: "Direct Mode",
		open: "Open Linker", quit: "Quit Linker",
	}
}
