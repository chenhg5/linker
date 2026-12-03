package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	clashKey = `Software\Classes\clash`
	// A handler chosen in Settings › Default apps: Windows uses it before
	// HKCU\Software\Classes, and an app cannot set it.
	clashUserChoice = `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\clash\UserChoice`
)

// clashSystem is clash:// in the current user's registry. Snapshots are
// the whole key tree (description, icon, every verb), so what another
// client registered comes back exactly.
type clashSystem struct{}

func (clashSystem) Supported() bool { return true }

func (clashSystem) ID() string {
	exe, _ := os.Executable()
	return `"` + exe + `" "%1"`
}

func (clashSystem) Current() (string, error) {
	if k, err := registry.OpenKey(registry.CURRENT_USER, clashUserChoice, registry.QUERY_VALUE); err == nil {
		prog, _, _ := k.GetStringValue("ProgId")
		k.Close()
		if prog != "" {
			return "userchoice:" + prog, nil
		}
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, clashKey+`\shell\open\command`, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer k.Close()
	cmd, _, err := k.GetStringValue("")
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return cmd, err
}

func (clashSystem) Snapshot() (string, error) {
	tree, err := exportKey(clashKey)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(tree)
	return string(b), err
}

func (s clashSystem) TakeOver() error {
	if cur, _ := s.Current(); strings.HasPrefix(cur, "userchoice:") {
		return errors.New("Windows sends clash:// links to the app chosen in Settings › Default apps; choose Linker there")
	}
	snap, err := s.Snapshot()
	if err != nil {
		return err
	}
	if err := deleteTree(clashKey); err != nil {
		return err
	}
	exe, _ := os.Executable()
	err = importKey(clashKey, regKey{
		Values: []regValue{{Name: "", Type: registry.SZ, Str: "URL:Linker"}, {Name: "URL Protocol", Type: registry.SZ}},
		Keys: map[string]regKey{
			"DefaultIcon": {Values: []regValue{{Name: "", Type: registry.SZ, Str: `"` + exe + `",0`}}},
			"shell":       {Keys: map[string]regKey{"open": {Keys: map[string]regKey{"command": {Values: []regValue{{Name: "", Type: registry.SZ, Str: s.ID()}}}}}}},
		},
	})
	if err != nil {
		// Half written: put back what was there, so a refusal changes nothing.
		_ = s.Restore(snap)
	}
	return err
}

func (clashSystem) Restore(snapshot string) error {
	if err := deleteTree(clashKey); err != nil {
		return err
	}
	if snapshot == "" {
		return nil // nothing per-user before: a machine-wide handler applies again
	}
	var tree regKey
	if err := json.Unmarshal([]byte(snapshot), &tree); err != nil {
		return err
	}
	return importKey(clashKey, tree)
}

// regKey and regValue are a registry key tree as saved in a snapshot.
type regKey struct {
	Values []regValue        `json:"values,omitempty"`
	Keys   map[string]regKey `json:"keys,omitempty"`
}

type regValue struct {
	Name  string   `json:"name"`
	Type  uint32   `json:"type"`
	Str   string   `json:"str,omitempty"`
	Strs  []string `json:"strs,omitempty"`
	Int   uint64   `json:"int,omitempty"`
	Bytes []byte   `json:"bytes,omitempty"`
}

func exportKey(path string) (regKey, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return regKey{}, err
	}
	defer k.Close()
	var out regKey
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return regKey{}, err
	}
	for _, n := range names {
		_, typ, err := k.GetValue(n, nil)
		if err != nil {
			return regKey{}, err
		}
		v := regValue{Name: n, Type: typ}
		switch typ {
		case registry.SZ, registry.EXPAND_SZ:
			v.Str, _, err = k.GetStringValue(n)
		case registry.MULTI_SZ:
			v.Strs, _, err = k.GetStringsValue(n)
		case registry.DWORD, registry.QWORD:
			v.Int, _, err = k.GetIntegerValue(n)
		default:
			v.Bytes, _, err = k.GetBinaryValue(n)
		}
		if err != nil {
			return regKey{}, err
		}
		out.Values = append(out.Values, v)
	}
	subs, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return regKey{}, err
	}
	for _, s := range subs {
		sub, err := exportKey(path + `\` + s)
		if err != nil {
			return regKey{}, err
		}
		if out.Keys == nil {
			out.Keys = map[string]regKey{}
		}
		out.Keys[s] = sub
	}
	return out, nil
}

func importKey(path string, t regKey) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	for _, v := range t.Values {
		switch v.Type {
		case registry.SZ:
			err = k.SetStringValue(v.Name, v.Str)
		case registry.EXPAND_SZ:
			err = k.SetExpandStringValue(v.Name, v.Str)
		case registry.MULTI_SZ:
			err = k.SetStringsValue(v.Name, v.Strs)
		case registry.DWORD:
			err = k.SetDWordValue(v.Name, uint32(v.Int))
		case registry.QWORD:
			err = k.SetQWordValue(v.Name, v.Int)
		default:
			err = k.SetBinaryValue(v.Name, v.Bytes)
		}
		if err != nil {
			k.Close()
			return err
		}
	}
	k.Close()
	for name, sub := range t.Keys {
		if err := importKey(path+`\`+name, sub); err != nil {
			return err
		}
	}
	return nil
}

// deleteTree removes a key and everything under it (DeleteKey removes only
// keys without subkeys).
func deleteTree(path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	subs, err := k.ReadSubKeyNames(-1)
	k.Close()
	if err != nil {
		return err
	}
	for _, s := range subs {
		if err := deleteTree(path + `\` + s); err != nil {
			return err
		}
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
