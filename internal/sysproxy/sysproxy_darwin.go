package sysproxy

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func networksetup(args ...string) (string, error) {
	out, err := exec.Command("/usr/sbin/networksetup", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("networksetup %s: %v: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// services returns enabled network services (lines starting with * are disabled).
func services() ([]string, error) {
	out, err := networksetup("-listallnetworkservices")
	if err != nil {
		return nil, err
	}
	var svcs []string
	for i, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if i == 0 || line == "" || strings.HasPrefix(line, "*") {
			continue // first line is an explanatory header
		}
		svcs = append(svcs, line)
	}
	return svcs, nil
}

func enable(host string, port int) error {
	svcs, err := services()
	if err != nil {
		return err
	}
	p := strconv.Itoa(port)
	var bypass []string
	for _, b := range Bypass {
		if b != "<local>" {
			bypass = append(bypass, b)
		}
	}
	for _, s := range svcs {
		for _, kind := range []string{"-setwebproxy", "-setsecurewebproxy", "-setsocksfirewallproxy"} {
			if _, err := networksetup(kind, s, host, p); err != nil {
				return err
			}
		}
		if _, err := networksetup(append([]string{"-setproxybypassdomains", s}, bypass...)...); err != nil {
			return err
		}
	}
	return nil
}

func disable() error {
	svcs, err := services()
	if err != nil {
		return err
	}
	for _, s := range svcs {
		for _, kind := range []string{"-setwebproxystate", "-setsecurewebproxystate", "-setsocksfirewallproxystate"} {
			if _, err := networksetup(kind, s, "off"); err != nil {
				return err
			}
		}
	}
	return nil
}

func get() (Status, error) {
	svcs, err := services()
	if err != nil {
		return Status{}, err
	}
	st := Status{}
	for _, s := range svcs {
		out, err := networksetup("-getwebproxy", s)
		if err != nil {
			continue
		}
		var enabled bool
		var server, port string
		for _, line := range strings.Split(out, "\n") {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			switch strings.TrimSpace(k) {
			case "Enabled":
				enabled = strings.TrimSpace(v) == "Yes"
			case "Server":
				server = strings.TrimSpace(v)
			case "Port":
				port = strings.TrimSpace(v)
			}
		}
		if enabled {
			st.Enabled = true
			st.Server = server + ":" + port
			st.Services = append(st.Services, s)
		}
	}
	return st, nil
}
