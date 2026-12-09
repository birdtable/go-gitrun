package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestWorktreeRemoveRefusesIgnoreCaseBesideAnAbsentSkipWorktreeEntry: under core.ignoreCase=true,
// a linked tree whose d/a.txt is marked skip-worktree and absent from disk, as a sparse checkout
// leaves it, with an untracked d/A.TXT, which git's status takes as d/a.txt and does not list,
// refuses a caller's worktree remove: a *NotReady, IgnoreCase, Found d/A.TXT; git's remove never
// runs, and d/A.TXT stays. A tracked path is a twin's match whether or not it is on disk. Linux
// alone: there every folder keeps case apart, and on a file system that folds case d/A.TXT is
// d/a.txt to the skip-worktree check, which refuses it first.
//
// What it costs when this fails: a sparse tree's file that differs from an absent tracked one only
// in case is lost with the tree.
func TestWorktreeRemoveRefusesIgnoreCaseBesideAnAbsentSkipWorktreeEntry(t *testing.T) {
	t.Parallel()
	refusedTwin(t, map[string]string{"top.txt": "t\n", "d/a.txt": "a\n"}, func(tree string) {
		hostGit(t, tree, "update-index", "--skip-worktree", "d/a.txt")
		if err := os.Remove(filepath.Join(tree, "d", "a.txt")); err != nil {
			t.Fatal(err)
		}
	}, "d/A.TXT", "d/A.TXT", "a skip-worktree d/a.txt absent and an untracked d/A.TXT")
}

// TestWorktreeRemoveRefusesIgnoreCaseAcrossFoldersThatDifferOnlyInCase: under core.ignoreCase=true,
// a linked tree with d/a.txt and D/b.txt tracked and an untracked D/a.txt, which git's status
// takes as d/a.txt over the whole path and does not list, refuses a caller's worktree remove: a
// *NotReady, IgnoreCase, Found D/a.txt; git's remove never runs, and D/a.txt stays. So, a level
// down, with d/x/a.txt and D/b.txt tracked and an untracked D/x/a.txt: Found D/x, the folder
// whose path differs from tracked d/x only in case. Linux alone: a file system that folds case
// cannot hold d and D apart.
//
// What it costs when this fails: a file in a folder whose name differs from a tracked folder's
// only in case is lost with the tree.
func TestWorktreeRemoveRefusesIgnoreCaseAcrossFoldersThatDifferOnlyInCase(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name        string
		files       map[string]string
		twin, found string
	}{
		{"d/a.txt beside D/b.txt, an untracked D/a.txt", map[string]string{"d/a.txt": "a\n", "D/b.txt": "b\n"}, "D/a.txt", "D/a.txt"},
		{"d/x/a.txt beside D/b.txt, an untracked D/x/a.txt", map[string]string{"d/x/a.txt": "a\n", "D/b.txt": "b\n"}, "D/x/a.txt", "D/x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			refusedTwin(t, c.files, func(string) {}, c.twin, c.found, c.name)
		})
	}
}

// refusedTwin adds a linked tree of a repository of files, sets core.ignoreCase=true in it, runs
// prep there, writes twin, slash-separated from the tree, requires git's status in the tree to
// print nothing, and fails the test unless a caller's worktree remove of the tree is a *NotReady,
// IgnoreCase, Found found, git's remove never ran, and twin is still there.
func refusedTwin(t *testing.T, files map[string]string, prep func(tree string), twin, found, what string) {
	t.Helper()
	repo := gittest.Repo(t, files, nil)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	tree := addedTree(t, g, repo, "wt")
	hostGit(t, tree, "config", "core.ignoreCase", "true")
	prep(tree)
	path := filepath.Join(tree, filepath.FromSlash(twin))
	writeFile(t, path, "untracked\n", 0o600)
	if got := hostGit(t, tree, "status", "--porcelain", "--untracked-files=normal"); got != "" {
		t.Fatalf("%s: git status in the tree printed %q, want nothing, so this proves nothing", what, got)
	}
	err := removeTree(t, g, repo, tree, verbRemove())
	if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != IgnoreCase || nr.Found != found {
		t.Errorf("worktree remove under core.ignoreCase=true, %s: %v, want a *NotReady, IgnoreCase, Found %s", what, err, found)
	}
	if slices.Contains(r.verbs(), "remove") {
		t.Errorf("worktree remove under core.ignoreCase=true, %s: git's remove ran: %q", what, r.verbs())
	}
	if _, serr := os.Stat(path); serr != nil {
		t.Errorf("worktree remove under core.ignoreCase=true, %s: %s is gone: %v", what, twin, serr)
	}
}
