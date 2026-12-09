package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// TestADotGitThatIsNoGitDirIsWalkedPast: a .git in a folder below the top that is not the git dir
// git reports, an empty folder or a link to nothing, is walked past, as git's discovery does. With
// an empty sub/.git and the repository's local core.worktree naming sub, Untracked and Status of
// sub are each a *NotReady, OutsideWorkTree: the top git reports is sub, and the repository's own
// top is the folder above it. With no core.worktree, Untracked of sub lists its untracked file
// relative to it and Status of sub counts it, nil, beside an empty sub/.git and beside a sub/.git
// that links to nothing alike.
//
// What it costs when this fails: a stray .git below the top is read as the repository's own top,
// so Untracked lists another work tree's files as this repository's, or a root below the top that
// git reads rightly is refused.
func TestADotGitThatIsNoGitDirIsWalkedPast(t *testing.T) {
	t.Parallel()
	setUp := func(t *testing.T) (repo, sub string) {
		t.Helper()
		repo = gittest.Repo(t, map[string]string{"a.txt": "a\n", "sub/s.txt": "s\n"}, nil)
		sub = filepath.Join(repo, "sub")
		writeFile(t, filepath.Join(sub, "new.txt"), "n\n", 0o600)
		return repo, sub
	}
	t.Run("an empty sub/.git beside core.worktree=sub", func(t *testing.T) {
		t.Parallel()
		repo, sub := setUp(t)
		if err := os.Mkdir(filepath.Join(sub, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		hostGit(t, repo, "config", "core.worktree", sub)
		g := newGit(t, gittest.GitPath(t), &runs{})
		got, err := g.Untracked(t.Context(), sub)
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != OutsideWorkTree || got != nil {
			t.Errorf("Untracked of sub: %q, %v, want a *NotReady, OutsideWorkTree, and no list", got, err)
		}
		st, err := g.Status(t.Context(), sub)
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != OutsideWorkTree {
			t.Errorf("Status of sub: %+v, %v, want a *NotReady, OutsideWorkTree", st, err)
		}
	})
	read := func(t *testing.T, sub string) {
		t.Helper()
		g := newGit(t, gittest.GitPath(t), &runs{})
		if got, err := g.Untracked(t.Context(), sub); err != nil || !slices.Equal(got, []string{"new.txt"}) {
			t.Errorf("Untracked of sub: %q, %v, want [\"new.txt\"], nil", got, err)
		}
		if st, err := g.Status(t.Context(), sub); err != nil || st.Untracked != 1 {
			t.Errorf("Status of sub: %+v, %v, want one untracked path, nil", st, err)
		}
	}
	t.Run("an empty sub/.git", func(t *testing.T) {
		t.Parallel()
		_, sub := setUp(t)
		if err := os.Mkdir(filepath.Join(sub, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		read(t, sub)
	})
	t.Run("a sub/.git link to nothing", func(t *testing.T) {
		t.Parallel()
		_, sub := setUp(t)
		mustLink(t, filepath.Join(t.TempDir(), "none"), filepath.Join(sub, ".git"))
		read(t, sub)
	})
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

// TestARootBelowALinkedWorkTreesTopIsRead: in a linked work tree, whose .git is a gitfile naming
// its git dir, with an untracked sub/other.txt, Untracked of sub lists other.txt relative to it,
// and Status of sub counts one untracked path and no changed one, nil: a gitfile is taken as the
// folder it names.
//
// What it costs when this fails: every linked work tree, and every absorbed submodule, is refused
// a read git answers rightly, as a work tree not its repository's own.
func TestARootBelowALinkedWorkTreesTopIsRead(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "sub/s.txt": "s\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := filepath.Join(t.TempDir(), "linked")
	hostGit(t, repo, "worktree", "add", "--detach", tree)
	writeFile(t, filepath.Join(tree, "sub", "other.txt"), "o\n", 0o600)
	if got, err := g.Untracked(t.Context(), filepath.Join(tree, "sub")); err != nil || !slices.Equal(got, []string{"other.txt"}) {
		t.Errorf("Untracked of a folder below a linked work tree's top: %q, %v, want [\"other.txt\"], nil", got, err)
	}
	if st, err := g.Status(t.Context(), filepath.Join(tree, "sub")); err != nil || st.Changed != 0 || st.Untracked != 1 {
		t.Errorf("Status of a folder below a linked work tree's top: %+v, %v, want one untracked path, nil", st, err)
	}
}

// TestARootBelowARelativeGitfilesTopIsRead: in a linked work tree whose .git is a gitfile naming
// its git dir by a relative name, as an absorbed submodule's "gitdir: ../.git/modules/<name>" and a
// tree added under worktree.useRelativePaths do, with an untracked sub/other.txt, Untracked of sub
// lists other.txt relative to it, and Status of sub counts one untracked path and no changed one,
// nil: the name is read from the gitfile's folder, as git reads it.
//
// What it costs when this fails: every absorbed submodule, and every work tree added with relative
// paths, is refused a read git answers rightly, as a work tree not its repository's own.
func TestARootBelowARelativeGitfilesTopIsRead(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "sub/s.txt": "s\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := filepath.Join(t.TempDir(), "linked")
	hostGit(t, repo, "worktree", "add", "--detach", tree)
	tree, err := filepath.EvalSymlinks(tree)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := filepath.EvalSymlinks(filepath.FromSlash(strings.TrimSpace(hostGit(t, tree, "rev-parse", "--absolute-git-dir"))))
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(tree, admin)
	if err != nil || filepath.IsAbs(rel) {
		t.Fatalf("no relative name from %s to %s: %q, %v", tree, admin, rel, err)
	}
	writeFile(t, filepath.Join(tree, ".git"), "gitdir: "+filepath.ToSlash(rel)+"\n", 0o600)
	writeFile(t, filepath.Join(tree, "sub", "other.txt"), "o\n", 0o600)
	read, err := os.Stat(filepath.FromSlash(strings.TrimSpace(hostGit(t, filepath.Join(tree, "sub"), "rev-parse", "--absolute-git-dir"))))
	if want, serr := os.Stat(admin); err != nil || serr != nil || !os.SameFile(read, want) {
		t.Fatalf("git in sub does not read the relative gitfile as naming %s (%v, %v), so this proves nothing", admin, err, serr)
	}
	if got, err := g.Untracked(t.Context(), filepath.Join(tree, "sub")); err != nil || !slices.Equal(got, []string{"other.txt"}) {
		t.Errorf("Untracked of a folder below a relative gitfile's top: %q, %v, want [\"other.txt\"], nil", got, err)
	}
	if st, err := g.Status(t.Context(), filepath.Join(tree, "sub")); err != nil || st.Changed != 0 || st.Untracked != 1 {
		t.Errorf("Status of a folder below a relative gitfile's top: %+v, %v, want one untracked path, nil", st, err)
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
