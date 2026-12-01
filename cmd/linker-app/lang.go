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

func trayStrings(zh bool, name string) trayText {
	if zh {
		return trayText{
			on: name + " 已连接 · ", off: name + " 已关闭", turnOn: "开启 " + name, turnOff: "彻底关闭 " + name + "（用它端口的程序会断网）",
			sysProxy: "设为系统代理", rule: "智能分流", global: "全部走线路", direct: "暂停（直连）",
			open: "打开 " + name, quit: "退出 " + name,
		}
	}
	return trayText{
		on: name + " is on · ", off: name + " is off", turnOn: "Turn On " + name, turnOff: "Turn Off " + name + " (apps using its port lose the network)",
		sysProxy: "Set as System Proxy", rule: "Smart", global: "Everything through Linker", direct: "Pause (direct)",
		open: "Open " + name, quit: "Quit " + name,
	}
}
