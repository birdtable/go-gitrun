//go:build !windows

package gitrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// caseSensitive leaves dir as it is: on Linux every folder keeps case apart, and on macOS the
// test reads that dir folds case.
func caseSensitive(*testing.T, string) {}

// TestWorktreeRemoveReadsAnotherOwnersTreeAsGitsStatusDoes: with extensions.worktreeConfig on and
// the repository's info/attributes giving every path filter=x, a caller's worktree remove of a
// linked tree that git judges another account's (GIT_TEST_ASSUME_DIFFERENT_OWNER=1 for every git
// started in the tree, by a stand-in that then runs the real git), whose config.worktree defines a
// clean filter that leaves a mark and exits 1, and whose a.txt git's clean check would hash again,
// is a *NotReady, FilterConfig, Found filter.x.clean, leaves no mark and the tree is still there:
// the tree's read runs with GIT_DIR and GIT_WORK_TREE set, as git's status there runs, so it passes
// no ownership check that status never makes, and reads the filter status would run. Not on
// Windows, where the stand-in, a shell script, is no program gitrun can start.
//
// What it costs when this fails: a tree another account added, in a repository shared with it,
// runs that account's filter as the caller when the caller removes the tree.
func TestWorktreeRemoveReadsAnotherOwnersTreeAsGitsStatusDoes(t *testing.T) {
	t.Parallel()
	repo, _, mark := planted(t)
	hostGit(t, repo, "config", "extensions.worktreeConfig", "true")
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=x\n", 0o600)
	tree := addedTree(t, newGit(t, gittest.GitPath(t), &runs{}), repo, "other")
	hostGit(t, tree, "config", "--worktree", "filter.x.clean", slash(markProgram(t, filepath.Dir(mark), mark, "filter.x.clean")))
	restat(t, filepath.Join(tree, "a.txt"))
	real, err := filepath.EvalSymlinks(tree)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "git")
	writeFile(t, other, fmt.Sprintf("#!/bin/sh\nif [ \"$(pwd -P)\" = '%s' ]; then\n\tGIT_TEST_ASSUME_DIFFERENT_OWNER=1\n\texport GIT_TEST_ASSUME_DIFFERENT_OWNER\nfi\nexec '%s' \"$@\"\n", real, gittest.GitPath(t)), 0o700)
	err = removeTree(t, newGit(t, other, &runs{}), repo, tree, verbRemove())
	noMark(t, "worktree remove of another account's tree", mark, err)
	if nr, isNR := errors.AsType[*NotReady](err); !isNR || nr.Reason != FilterConfig || nr.Found != "filter.x.clean" {
		t.Errorf("worktree remove of another account's tree: %v, want a *NotReady, FilterConfig, Found filter.x.clean", err)
	}
	if _, serr := os.Stat(tree); serr != nil {
		t.Errorf("worktree remove of another account's tree: the tree is gone: %v", serr)
	}
}

// TestWorktreeRemoveTakesAnEntryItCannotLstatAsPresent: a caller's worktree remove of a linked
// tree whose d/k.txt is marked skip-worktree, with d's mode 0, so that Lstat of d/k.txt fails with
// no answer of whether it is there, is a *NotReady, HiddenEntry, Found d/k.txt, and the tree stays:
// an Lstat error other than not-exist is taken as the file there. Not on Windows, where a mode
// takes no search permission away.
//
// What it costs when this fails: an entry the read cannot see is taken as a sparse checkout's
// absent file, and the remove goes on with a change no check can see.
func TestWorktreeRemoveTakesAnEntryItCannotLstatAsPresent(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "d/k.txt": "k\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := addedTree(t, g, repo, "wt")
	hostGit(t, tree, "update-index", "--skip-worktree", "d/k.txt")
	d := filepath.Join(tree, "d")
	if err := os.Chmod(d, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(d, 0o750) })
	if _, err := os.Lstat(filepath.Join(d, "k.txt")); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Lstat of d/k.txt under mode 0: %v, want an error other than not-exist, so this proves nothing", err)
	}
	err := removeTree(t, g, repo, tree, verbRemove())
	if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != HiddenEntry || nr.Found != "d/k.txt" {
		t.Errorf("worktree remove with d/k.txt skip-worktree and d unreadable: %v, want a *NotReady, HiddenEntry, Found d/k.txt", err)
	}
	if _, serr := os.Stat(filepath.Join(tree, "a.txt")); serr != nil {
		t.Errorf("worktree remove with d/k.txt skip-worktree and d unreadable: the tree is gone: %v", serr)
	}
}
