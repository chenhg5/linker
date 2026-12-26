package update

import (
	"io/fs"
	"os"
	"path/filepath"
)

// PreviousDirName is the folder, beside the downloaded update files, where
// an update keeps the Linker it replaced, so going back needs no download
// (docs/design/update-channels-rollback.md). It holds one copy: the
// version that ran before the last update.
const PreviousDirName = "previous"

// KeepRoom: the previous copy is kept only when the disk has this many
// times its size free.
const KeepRoom = 3

// PreviousDir is the folder in updatesDir that holds the previous copy.
func PreviousDir(updatesDir string) string { return filepath.Join(updatesDir, PreviousDirName) }

// diskFree reports the bytes free for this user on the disk that holds
// dir (per system; tests replace it).
var diskFree = freeBytes

// RoomToKeep reports whether dir's disk has room to keep a copy of size
// bytes (KeepRoom times that free). dir need not exist yet.
func RoomToKeep(dir string, size int64) bool {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			free, err := diskFree(d)
			return err == nil && size >= 0 && free/KeepRoom >= uint64(size)
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}

// PathSize is the size of a file, or of everything in a folder (an app
// bundle).
func PathSize(path string) int64 {
	var n int64
	filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

// keepPrevious makes old (a file or folder about to be discarded) the
// previous copy: dir then holds it alone, named name. It moves old there
// (copying a file when the move crosses disks) through dir.new, so dir
// is never half-written. On failure old is removed and dir is left empty:
// the copy it held is no longer the version before this one.
func keepPrevious(old, dir, name string) error {
	staging := dir + ".new"
	os.RemoveAll(staging)
	err := os.MkdirAll(staging, 0o700)
	if err == nil {
		if err = os.Rename(old, filepath.Join(staging, name)); err != nil {
			if fi, serr := os.Stat(old); serr == nil && fi.Mode().IsRegular() {
				if err = copyTo(old, filepath.Join(staging, name)); err == nil {
					os.Remove(old)
				}
			}
		}
	}
	if err == nil {
		os.RemoveAll(dir)
		err = os.Rename(staging, dir)
	}
	if err != nil {
		os.RemoveAll(staging)
		os.RemoveAll(old)
		os.RemoveAll(dir)
	}
	return err
}
