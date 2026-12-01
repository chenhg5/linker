package backup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

const Keep = 10

var validID = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Info struct {
	ID              string    `json:"id"`
	CreatedAt       time.Time `json:"created_at"`
	Reason          string    `json:"reason"`
	IncludesSecrets bool      `json:"includes_secrets"`
	Size            int64     `json:"size"`
}
type stored struct {
	Document *Document `json:"document"`
	Reason   string    `json:"reason"`
}
type Store struct{ Dir string }

// WriteFile creates an owner-only file and refuses existing destinations.
// It also works for a CLI's explicitly selected export path.
func WriteFile(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err = f.Chmod(0600); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(path)
		}
	}()
	if _, err = f.Write(b); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}
func (s Store) ready() error {
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return errors.New("cannot create backup directory")
	}
	st, err := os.Lstat(s.Dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("backup directory must be a real directory")
	}
	if err = os.Chmod(s.Dir, 0700); err != nil {
		return errors.New("cannot secure backup directory")
	}
	return nil
}
func (s Store) Save(d *Document, reason string) (Info, error) {
	if err := s.ready(); err != nil {
		return Info{}, err
	}
	b, err := encodeStored(stored{d, reason})
	if err != nil {
		return Info{}, err
	}
	id := ID()
	path := filepath.Join(s.Dir, id+".json")
	if len(b) > MaxSize {
		return Info{}, errors.New("recovery point exceeds 8 MiB")
	}
	temp := filepath.Join(s.Dir, ".tmp-"+id)
	if err = WriteFile(temp, b); err != nil {
		return Info{}, errors.New("cannot write recovery point")
	}
	if err = os.Rename(temp, path); err != nil {
		os.Remove(temp)
		return Info{}, errors.New("cannot finalize recovery point")
	}
	if err = syncDirectory(s.Dir); err != nil {
		return Info{}, errors.New("cannot sync completed recovery point")
	}
	info := Info{ID: id, CreatedAt: d.CreatedAt, Reason: reason, IncludesSecrets: d.IncludesSecrets, Size: int64(len(b))}
	list, err := s.List()
	if err != nil {
		return info, err
	}
	kept := 1 // Always retain the point just written, even after a clock adjustment.
	for _, old := range list {
		if old.ID == id {
			continue
		}
		if kept < Keep {
			kept++
			continue
		}
		if err = os.Remove(filepath.Join(s.Dir, old.ID+".json")); err != nil {
			return info, errors.New("recovery point saved but could not prune old backups")
		}
	}

	if err = syncDirectory(s.Dir); err != nil {
		return info, errors.New("cannot sync recovery-point retention")
	}
	return info, nil
}
func (s Store) read(id string) (stored, int64, error) {
	if !validID.MatchString(id) {
		return stored{}, 0, errors.New("invalid backup ID")
	}
	st, err := os.Lstat(s.Dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return stored{}, 0, errors.New("backup directory unavailable")
	}
	path := filepath.Join(s.Dir, id+".json")
	st, err = os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return stored{}, 0, errors.New("backup not found or not a regular file")
	}
	if st.Size() > MaxSize {
		return stored{}, 0, errors.New("backup is too large")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return stored{}, 0, errors.New("cannot read backup")
	}
	v, err := decodeStored(b)
	return v, st.Size(), err
}
func (s Store) Read(id string) (*Document, error) { v, _, err := s.read(id); return v.Document, err }
func (s Store) List() ([]Info, error) {
	out := []Info{}
	entries, err := os.ReadDir(s.Dir)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, errors.New("cannot list backups")
	}
	for _, e := range entries {
		name := e.Name()
		if len(name) != 37 || filepath.Ext(name) != ".json" || !validID.MatchString(name[:32]) {
			continue
		}
		v, size, err := s.read(name[:32])
		if err != nil {
			return nil, err
		}
		out = append(out, Info{ID: name[:32], CreatedAt: v.Document.CreatedAt, Reason: v.Reason, IncludesSecrets: v.Document.IncludesSecrets, Size: size})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func encodeStored(s stored) ([]byte, error) { return json.MarshalIndent(s, "", "  ") }
func decodeStored(b []byte) (stored, error) {
	var s stored
	if json.Unmarshal(b, &s) != nil || s.Document == nil {
		return s, errors.New("invalid recovery point")
	}
	body, err := Encode(s.Document)
	if err != nil {
		return s, errors.New("invalid recovery point")
	}
	if _, err = Decode(body); err != nil {
		return s, err
	}
	return s, nil
}
