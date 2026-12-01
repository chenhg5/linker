package helper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/localpipe"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

type windowsOwner struct {
	Label   string `json:"label"`
	SID     string `json:"owner_sid"`
	Home    string `json:"owner_home"`
	Version string `json:"version"`
}

func (o windowsOwner) validate(label string) error {
	if o.Label != label || o.Version == "" {
		return errors.New("invalid Windows helper owner configuration")
	}
	sid, err := windows.StringToSid(o.SID)
	if err != nil || (!strings.HasPrefix(sid.String(), "S-1-5-21-") && !strings.HasPrefix(sid.String(), "S-1-12-1-")) {
		return errors.New("Windows helper owner must be an account SID")
	}
	if !filepath.IsAbs(o.Home) || len(filepath.VolumeName(o.Home)) != 2 || strings.HasPrefix(o.Home, `\\`) || strings.Contains(o.Home[2:], ":") {
		return errors.New("Windows helper owner home must be an absolute local drive path")
	}
	return nil
}

// WindowsOwnerSID is the current process's account identity, including when
// elevated. InstallWindows compares it with the pre-UAC identity so entering
// another account's credentials cannot accidentally change the owner.
func WindowsOwnerSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// RunWindowsService is dispatched before Wails, app logging, singleton and
// daemon initialization. Only SCM running the protected copy as SYSTEM may
// enter this mode; command-line owner/path overrides are not accepted.
func RunWindowsService(label string, c core.Core) error {
	name, binary, dir, endpoint, err := localpipe.ServiceLocation(label)
	if err != nil {
		return err
	}
	underSCM, err := svc.IsWindowsService()
	if err != nil || !underSCM {
		return errors.New("helper-run is only available to the Windows service manager")
	}
	sid, err := WindowsOwnerSID()
	if err != nil || sid != "S-1-5-18" {
		return errors.New("Windows helper service must run as LocalSystem")
	}
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(exe, binary) {
		return errors.New("Windows helper must run from its protected installation path")
	}
	locks, err := lockServiceDirectories(binary, dir, false)
	if err != nil {
		return err
	}
	defer closeLocks(locks)
	imageHandle, err := lockProtected(binary, false)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(imageHandle)
	ownerPath := filepath.Join(dir, "owner.json")
	h, err := lockProtected(ownerPath, true)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	b, err := os.ReadFile(ownerPath)
	if err != nil {
		return err
	}
	var owner windowsOwner
	if err = json.Unmarshal(b, &owner); err != nil {
		return err
	}
	if err := owner.validate(label); err != nil {
		return err
	}
	if err := allowOwnerProcessQuery(owner.SID); err != nil {
		return err
	}
	// The private directory is locked and writable only by SYSTEM/Admins.
	logPath := filepath.Join(dir, "helper.log")
	if _, err := os.Stat(logPath); err == nil {
		lh, err := lockProtected(logPath, true)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(lh)
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	log.SetOutput(f)
	return svc.Run(name, &windowsService{options: Options{Socket: endpoint, Dir: dir,
		OwnerSID: owner.SID, OwnerHome: owner.Home, Core: c, beforeConfig: windowsConfigPolicy}})
}

func processQueryDescriptor(owner string) (*windows.SECURITY_DESCRIPTOR, error) {
	sid, err := windows.StringToSid(owner)
	if err != nil {
		return nil, err
	}
	// Only PROCESS_QUERY_LIMITED_INFORMATION: no memory access, handle
	// duplication, termination, process creation or token access is granted.
	return windows.SecurityDescriptorFromString("D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x1000;;;" + sid.String() + ")")
}

func allowOwnerProcessQuery(owner string) error {
	sd, err := processQueryDescriptor(owner)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(windows.CurrentProcess(), windows.SE_KERNEL_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// M1 deliberately has no privileged config execution. M2 replaces this gate
// only after Windows path authorization and TUN behavior are verified.
func windowsConfigPolicy([]byte) error {
	return errors.New("Windows helper core activation is not available in this build")
}

type windowsService struct{ options Options }

func (s *windowsService) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	changes <- svc.Status{State: svc.StartPending, WaitHint: 15000}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready, done := make(chan struct{}), make(chan error, 1)
	o := s.options
	o.ready = func() { close(ready) }
	go func() { done <- Serve(ctx, o) }()
	select {
	case <-ready:
	case err := <-done:
		log.Printf("linker helper: service startup failed: %v", err)
		return true, 1
	}
	status := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	changes <- status
	for {
		select {
		case err := <-done:
			log.Printf("linker helper: service ended: %v", err)
			return true, 1
		case request, ok := <-requests:
			if !ok {
				cancel()
				return true, 1
			}
			switch request.Cmd {
			case svc.Interrogate:
				changes <- status
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending, WaitHint: 10000}
				cancel()
				select {
				case err := <-done:
					if err != nil {
						log.Print(fmt.Errorf("linker helper: service shutdown: %w", err))
						return true, 1
					}
					return false, 0
				case <-time.After(10 * time.Second):
					return true, 2
				}
			}
		}
	}
}
