//go:build darwin || windows

package gitrun

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestWorktreeRemoveRemovesACleanTreeRenamedByCaseAlone: under core.ignoreCase=true, on a file
// system that folds case and keeps the spelling it was given (macOS's and Windows' default), a
// clean linked tree whose tracked Docs folder is spelled docs on disk, or whose tracked README.md
// is spelled readme.md, which git's status does not list, is removed by a caller's worktree
// remove: the name on disk is the tracked file itself, not a twin beside it. The row fails unless
// the two spellings are one file there and the disk keeps the new one, so it cannot pass on a file
// system that keeps case apart. What it costs when this fails: every remove of such a clean tree is
// refused on the two systems where git sets the key itself.
func TestWorktreeRemoveRemovesACleanTreeRenamedByCaseAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		files    map[string]string
		from, to string
	}{
		{"Docs/a.txt tracked, the folder spelled docs on disk", map[string]string{"top.txt": "t\n", "Docs/a.txt": "a\n"}, "Docs", "docs"},
		{"README.md tracked, spelled readme.md on disk", map[string]string{"README.md": "r\n"}, "README.md", "readme.md"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo := gittest.Repo(t, c.files, nil)
			g := newGit(t, gittest.GitPath(t), &runs{})
			tree := addedTree(t, g, repo, "wt")
			hostGit(t, tree, "config", "core.ignoreCase", "true")
			renamedByCase(t, tree, c.from, c.to)
			if got := hostGit(t, tree, "status", "--porcelain", "--untracked-files=normal"); got != "" {
				t.Fatalf("%s: git status in the tree printed %q, want nothing, so this proves nothing", c.name, got)
			}
			err := removeTree(t, g, repo, tree, verbRemove())
			removed(t, g, "worktree remove under core.ignoreCase=true, "+c.name, err, repo, tree)
		})
	}
}

// renamedByCase renames from, a name at the top of tree, to to, which differs from it only in
// case, through a name aside, and fails the test unless the two are then one file and the top's
// listing spells it to.
func renamedByCase(t *testing.T, tree, from, to string) {
	t.Helper()
	src, dst := filepath.Join(tree, from), filepath.Join(tree, to)
	if err := os.Rename(src, src+".aside"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(src+".aside", dst); err != nil {
		t.Fatal(err)
	}
	a, aerr := os.Lstat(src)
	b, berr := os.Lstat(dst)
	if aerr != nil || berr != nil || !os.SameFile(a, b) {
		t.Fatalf("%s and %s are not one file (%v, %v): the tree does not fold case, so this proves nothing", from, to, aerr, berr)
	}
	entries, err := os.ReadDir(tree)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == to }) {
		t.Fatalf("the tree's top does not spell %s, so this proves nothing", to)
	}
}
