package helper

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// Install copies the running linker binary to a root-owned place and
// registers it with launchd as a system service that starts at boot and
// restarts if it exits. It needs root (the app asks for the administrator
// password once). Installing again replaces the binary (an upgrade).
func Install(label string, ownerUID int) error {
	if os.Geteuid() != 0 {
		return errors.New("installing the Linker Helper needs administrator rights")
	}
	if ownerUID <= 0 {
		return errors.New("owner uid is required")
	}
	src, err := os.Executable()
	if err != nil {
		return err
	}
	p := PathsFor(label)
	for _, d := range []string{filepath.Dir(p.Binary), p.Dir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := copyRootOwned(src, p.Binary); err != nil {
		return err
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>helper</string>
		<string>run</string>
		<string>--label</string>
		<string>%s</string>
		<string>--owner-uid</string>
		<string>%d</string>
	</array>
	<key>EnvironmentVariables</key>
	<dict>
		<key>HOME</key><string>%s</string>
	</dict>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
	<key>StandardOutPath</key><string>%s</string>
	<key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, label, p.Binary, label, ownerUID, p.Dir, filepath.Join(p.Dir, "helper.log"), filepath.Join(p.Dir, "helper.log"))
	old, _ := os.ReadFile(p.Plist)
	if err := os.WriteFile(p.Plist, []byte(plist), 0o644); err != nil {
		return err
	}
	_ = os.Chown(p.Plist, 0, 0)
	target := "system/" + label
	if loaded(target) && string(old) == plist {
		// An upgrade: same service, new binary. Restart it in place; booting
		// it out and straight back in fails while launchd is still tearing
		// the old one down ("Bootstrap failed: 5: Input/output error").
		if out, err := exec.Command("launchctl", "kickstart", "-k", target).CombinedOutput(); err != nil {
			return fmt.Errorf("launchctl kickstart: %v: %s", err, bytes.TrimSpace(out))
		}
		return nil
	}
	if loaded(target) {
		_ = exec.Command("launchctl", "bootout", target).Run()
		for i := 0; i < 50 && loaded(target); i++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
	var lastErr error
	for i := 0; i < 5; i++ {
		out, err := exec.Command("launchctl", "bootstrap", "system", p.Plist).CombinedOutput()
		if err == nil {
			return nil
		}
		lastErr = fmt.Errorf("launchctl bootstrap: %v: %s", err, bytes.TrimSpace(out))
		time.Sleep(time.Second)
	}
	return lastErr
}

// loaded reports whether launchd has the service (system/<label>).
func loaded(target string) bool {
	return exec.Command("launchctl", "print", target).Run() == nil
}

// Uninstall stops the helper and removes its files.
func Uninstall(label string) error {
	if os.Geteuid() != 0 {
		return errors.New("removing the Linker Helper needs administrator rights")
	}
	p := PathsFor(label)
	_ = exec.Command("launchctl", "bootout", "system/"+label).Run()
	for _, f := range []string{p.Plist, p.Binary, p.Socket} {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return os.RemoveAll(p.Dir)
}

// Installed reports whether the helper's service is registered.
func Installed(label string) bool {
	_, err := os.Stat(PathsFor(label).Plist)
	return err == nil
}

func copyRootOwned(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new." + strconv.Itoa(os.Getpid())
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chown(tmp, 0, 0); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
