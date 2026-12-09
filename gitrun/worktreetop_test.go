package gitrun

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestAWorkTreeAboveRootIsNotReady: in a repository whose local core.worktree names the folder
// above it, so that git reports root as in a work tree, below its top, Untracked and Status of
// root are each a *NotReady, OutsideWorkTree: the work tree git reports is not the repository's
// own.
//
// What it costs when this fails: Untracked lists the repository's tracked files as untracked, and
// Status counts them as deleted and the folder's other files as untracked, so a caller reads a
// clean tree as dirty and acts on files that are not this repository's.
func TestAWorkTreeAboveRootIsNotReady(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "sub/s.txt": "s\n"}, nil)
	hostGit(t, repo, "config", "core.worktree", filepath.Dir(repo))
	g := newGit(t, gittest.GitPath(t), &runs{})
	got, err := g.Untracked(t.Context(), repo)
	if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != OutsideWorkTree || got != nil {
		t.Errorf("Untracked under a core.worktree naming the folder above root: %q, %v, want a *NotReady, OutsideWorkTree, and no list", got, err)
	}
	st, err := g.Status(t.Context(), repo)
	if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != OutsideWorkTree {
		t.Errorf("Status under a core.worktree naming the folder above root: %+v, %v, want a *NotReady, OutsideWorkTree", st, err)
	}
}

// TestARootBelowItsOwnTopIsRead: in an ordinary repository, with a.txt changed and an untracked
// sub/new.txt, Untracked of the folder sub lists new.txt relative to it, and Status of sub counts
// the whole tree, one changed path and one untracked, nil: a root below the top of its
// repository's own work tree is read, not refused.
//
// What it costs when this fails: a caller that holds a folder of a work tree, not its top, is
// refused a read git answers rightly.
func TestARootBelowItsOwnTopIsRead(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "sub/s.txt": "s\n"}, nil)
	writeFile(t, filepath.Join(repo, "a.txt"), "changed\n", 0o600)
	writeFile(t, filepath.Join(repo, "sub", "new.txt"), "n\n", 0o600)
	sub := filepath.Join(repo, "sub")
	g := newGit(t, gittest.GitPath(t), &runs{})
	if got, err := g.Untracked(t.Context(), sub); err != nil || !slices.Equal(got, []string{"new.txt"}) {
		t.Errorf("Untracked of a folder below the top: %q, %v, want [\"new.txt\"], nil", got, err)
	}
	if st, err := g.Status(t.Context(), sub); err != nil || st.Changed != 1 || st.Untracked != 1 {
		t.Errorf("Status of a folder below the top: %+v, %v, want one changed path and one untracked, nil", st, err)
	}
}

// TestStatusOutsideTheWorkTreeIsNotReady: in a repository whose local core.worktree names another
// folder, which holds a file, Status of the repository's folder is a *NotReady, OutsideWorkTree,
// and git status never runs, as for a core.worktree naming a folder below root, and for Status of
// the repository's .git folder.
//
// What it costs when this fails: a caller asks how the folder it holds differs from HEAD and is
// answered, with nil, by counts of another folder's files: every tracked file deleted, the other
// folder's files untracked.
func TestStatusOutsideTheWorkTreeIsNotReady(t *testing.T) {
	t.Parallel()
	outside := func(what, root string) {
		t.Helper()
		r := &runs{}
		st, err := newGit(t, gittest.GitPath(t), r).Status(t.Context(), root)
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != OutsideWorkTree {
			t.Errorf("Status %s: %+v, %v, want a *NotReady, OutsideWorkTree", what, st, err)
		}
		if slices.Contains(r.verbs(), "status") {
			t.Errorf("Status %s: git status ran: %q", what, r.verbs())
		}
	}
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	other := t.TempDir()
	writeFile(t, filepath.Join(other, "theirs.txt"), "o\n", 0o600)
	hostGit(t, repo, "config", "core.worktree", other)
	outside("under a core.worktree naming another folder", repo)
	writeFile(t, filepath.Join(repo, "sub", "keep"), "", 0o600)
	hostGit(t, repo, "config", "core.worktree", filepath.Join(repo, "sub"))
	outside("under a core.worktree naming a folder below root", repo)
	hostGit(t, repo, "config", "--unset", "core.worktree")
	outside("of the .git folder", filepath.Join(repo, ".git"))
}
