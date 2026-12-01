package helper

import "path/filepath"

// Paths of a helper installed under label.
type Paths struct {
	Socket, Dir, Binary, Plist string
}

// PathsFor returns where the helper with label lives on this system. On
// Linux it is not installed as a service yet: run `sudo linker helper run`.
func PathsFor(label string) Paths {
	return Paths{
		Socket: filepath.Join("/run", label+".sock"),
		Dir:    filepath.Join("/var/lib", label),
	}
}
