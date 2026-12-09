//go:build !windows

package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestUntrackedOfAFolderGitCannotOpenFails: Untracked of a work tree with an untracked file and a
// folder of mode 0 that holds a file, which ls-files leaves out, warning on stderr, and exits 0
// for, is a *Failed naming the warning, and no list. Not on Windows, which has no mode 0, and not
// as root, who opens any folder.
//
// What it costs when this fails: a release plan is told a tree is clean, or holds one untracked
// file, when git could not read a folder of it.
func TestUntrackedOfAFolderGitCannotOpenFails(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root opens a folder of mode 0")
	}
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	writeFile(t, filepath.Join(repo, "u.txt"), "u\n", 0o600)
	shut := filepath.Join(repo, "shut")
	writeFile(t, filepath.Join(shut, "f.txt"), "f\n", 0o600)
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o700) })
	got, err := newGit(t, gittest.GitPath(t), &runs{}).Untracked(t.Context(), repo)
	if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, errSpoke) || !strings.Contains(err.Error(), "shut") || got != nil {
		t.Errorf("Untracked beside a folder of mode 0: %q, %v, want a *Failed naming git's warning, and no list", got, err)
	}
}
