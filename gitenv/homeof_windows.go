package gitenv

import (
	"os"
	"strings"
)

// homeIn is the home git for Windows takes from environ, as it is written there, and whether there is
// one: setup_windows_environment in its compat/mingw.c.
func homeIn(environ []string) (string, bool) {
	// RED: USERPROFILE before HOME.
	if home, set := valueOf(environ, "userprofile"); set {
		return home, true
	}
	if home, set := valueOf(environ, "home"); set {
		return home, true
	}
	drive, hasDrive := valueOf(environ, "homedrive")
	path, hasPath := valueOf(environ, "homepath")
	if share := drive + path; hasDrive && hasPath && !strings.EqualFold(share, systemFolder()) && isFolder(share) {
		return share, true
	}
	return valueOf(environ, "userprofile")
}

// emptyIsAHome is the break of the other systems, which has no run here.
const emptyIsAHome = false

// foldName is a variable's name as os/exec compares it here, where a name's case does not count.
func foldName(name string) string { return strings.ToLower(name) }

// isFolder is whether path is a folder that is there, or a link to one.
func isFolder(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}
