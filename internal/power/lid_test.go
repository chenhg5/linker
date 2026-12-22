package power

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type sleepSwitch struct {
	on          bool
	dir         string
	failRestore bool
	writes      int
}

func (s *sleepSwitch) Read() (bool, error) { return s.on, nil }
func (s *sleepSwitch) Write(on bool) error {
	if on {
		if _, err := os.Stat(filepath.Join(s.dir, lidJournal)); err != nil {
			return errors.New("write before recovery record")
		}
	}
	if !on && s.failRestore {
		return errors.New("synthetic restore failure")
	}
	s.on = on
	s.writes++
	return nil
}
func TestLidRecoveryAndExternalSetting(t *testing.T) {
	dir := t.TempDir()
	sw := &sleepSwitch{dir: dir}
	m := NewLidManager(dir, sw)
	l, err := m.Acquire()
	if err != nil || !l.State().Held || !sw.on {
		t.Fatalf("acquire: %v %v", l, err)
	}
	fi, err := os.Stat(filepath.Join(dir, lidJournal))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatal("record is not private")
	}
	// A fresh manager is the next Helper start after a crash.
	if err = NewLidManager(dir, sw).Restore(); err != nil || sw.on {
		t.Fatalf("crash recovery: %v", err)
	}
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	sw.on = true
	writes := sw.writes
	l, err = m.Acquire()
	if err != nil || l.State().Held || l.State().Reason != "already_disabled" {
		t.Fatalf("external: %v %v", l, err)
	}
	if err = l.Close(); err != nil || !sw.on || sw.writes != writes {
		t.Fatal("changed externally disabled sleep")
	}
}
func TestLidFailedRestoreRetainsJournal(t *testing.T) {
	dir := t.TempDir()
	sw := &sleepSwitch{dir: dir}
	m := NewLidManager(dir, sw)
	l, err := m.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	sw.failRestore = true
	if l.Close() == nil {
		t.Fatal("restore failure hidden")
	}
	if _, err = os.Stat(filepath.Join(dir, lidJournal)); err != nil {
		t.Fatal("lost recovery record")
	}
	if _, err = m.Acquire(); err == nil {
		t.Fatal("new hold ignored recovery failure")
	}
	sw.failRestore = false
	if err = m.Restore(); err != nil || sw.on {
		t.Fatal("retry did not recover")
	}
}
func TestLidExternalOffAndStaleConnection(t *testing.T) {
	dir := t.TempDir()
	sw := &sleepSwitch{dir: dir}
	m := NewLidManager(dir, sw)
	a, err := m.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	sw.on = false // Another program restored normal sleep first.
	w := sw.writes
	if err = a.Close(); err != nil || sw.writes != w {
		t.Fatal("external change overwritten")
	}
	b, err := m.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Close(); err != nil || !sw.on {
		t.Fatal("stale connection released successor")
	}
	if err = b.Close(); err != nil || sw.on {
		t.Fatal("final release failed")
	}
}
func TestLidBadJournalFailsClosed(t *testing.T) {
	dir := t.TempDir()
	sw := &sleepSwitch{dir: dir}
	m := NewLidManager(dir, sw)
	if err := os.WriteFile(filepath.Join(dir, lidJournal), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Acquire(); err == nil || sw.writes != 0 {
		t.Fatal("corrupt journal did not block write")
	}
}
