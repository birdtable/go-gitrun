package gitrun

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WorkIn answers a Git that is g, but for where it makes the folders of its runs: in folder, not
// below os.TempDir(). They are TreeOf's copies and index, Excluded's repository, RemoteRefsOf's and
// HookKeys' empty folders and the empty hooks folder of every call that makes one, Archive among
// them. Each call makes one of its own there, readable by this account alone, and removes it at its
// end, as g does below os.TempDir(). A process killed in a call leaves that call's in folder, for
// the caller to sweep: gitrun never removes, locks or sweeps folder itself, nor what else is in it.
//
// folder is there when WorkIn is called and whenever the Git it answers runs. WorkIn starts no git,
// and refuses a folder that is not absolute and clean (ErrBadPath), and, as an ErrValue, one that is
// missing, is no folder, is itself a link, or holds the character that parts a list of paths on this
// system (os.PathListSeparator: a colon, on Windows a semicolon), by which git could not be told
// where to stop looking for a repository. A link above folder's last element is followed: macOS's
// temporary folder is behind one. Who else can write to folder, or to a folder above it, is the
// caller's to answer for: gitrun does not look.
//
// A folder in a repository changes no answer: a run in a folder of gitrun's own looks for no
// repository above it (GIT_CEILING_DIRECTORIES). WriteTree's rule for where a caller's index may be
// is as it is for g.
//
// The two share the check, the home, the deadline, the observer and what either keeps of its reads,
// KeepIn's store among it, which stays open while either is held. They run side by side.
func (g *Git) WorkIn(folder string) (*Git, error) {
	if err := checkPath(folder); err != nil {
		return nil, fmt.Errorf("the work folder: %w", err)
	}
	if strings.ContainsRune(folder, filepath.ListSeparator) {
		return nil, fmt.Errorf("%w: the work folder %q holds a %c, which parts a list of paths", errValue, clip(folder), filepath.ListSeparator)
	}
	fi, err := os.Lstat(folder)
	if err != nil {
		return nil, fmt.Errorf("%w: the work folder: %w", errValue, err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%w: the work folder %q is not a folder: %v", errValue, clip(folder), fi.Mode().Type())
	}
	w := *g
	w.work = folder
	return &w, nil
}

// tempDir makes a folder for one run or call, named as os.MkdirTemp names one by pattern, readable
// by this account alone: in WorkIn's folder, or below os.TempDir() without one. The caller removes it.
func (g *Git) tempDir(pattern string) (string, error) {
	dir, err := os.MkdirTemp(g.work, pattern)
	if err != nil {
		return "", fmt.Errorf("no folder made: %w", err)
	}
	return dir, nil
}
