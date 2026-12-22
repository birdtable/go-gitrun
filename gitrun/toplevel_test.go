package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-testkit/fake"
)

// TestTopLevelIsARootEveryReadTakes: TopLevel of a repository's top, of a folder below it, of a
// linked work tree and of a folder below that one is the top git rev-parse --show-toplevel prints
// there, in this system's form, C:\ and backslashes on Windows, and names the folder itself; and
// Status, Untracked and Worktrees each take the answer as their root. It starts inWorkTree's three
// reads, each once, and neither the version read nor a partial clone's, as it reads no object.
// Planted failure: open with objects true. A printedPath with no FromSlash can fail it on Windows
// alone, where git's slashes are not this system's form.
//
// What it costs when this fails: a caller on Windows asks for the top of the clone it is in and is
// handed C:/src/x, which every other method refuses as a root that is not clean.
func TestTopLevelIsARootEveryReadTakes(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "sub/s.txt": "s\n"}, nil)
	tree := filepath.Join(t.TempDir(), "linked")
	hostGit(t, repo, "worktree", "add", "--detach", tree)
	for _, c := range []struct{ name, dir, top string }{
		{"the top", repo, repo},
		{"a folder below the top", filepath.Join(repo, "sub"), repo},
		{"a linked work tree", tree, tree},
		{"a folder below a linked work tree's top", filepath.Join(tree, "sub"), tree},
	} {
		r := &runs{}
		g := newGit(t, gittest.GitPath(t), r)
		top, err := g.TopLevel(t.Context(), c.dir)
		if want := filepath.FromSlash(strings.TrimSuffix(hostGit(t, c.dir, "rev-parse", "--show-toplevel"), "\n")); err != nil || top != want {
			t.Errorf("TopLevel of %s: %q, %v, want %q, nil", c.name, top, err, want)
			continue
		}
		if got, want := r.verbs(), []string{"work-top", "top-level", "git-dir"}; !slices.Equal(got, want) {
			t.Errorf("TopLevel of %s started %q, want %q", c.name, got, want)
		}
		got, err := os.Stat(top)
		if want, serr := os.Stat(c.top); err != nil || serr != nil || !os.SameFile(got, want) {
			t.Errorf("TopLevel of %s: %q is not the folder %q (%v, %v)", c.name, top, c.top, err, serr)
		}
		if _, err := g.Status(t.Context(), top); err != nil {
			t.Errorf("Status of TopLevel's answer %q: %v, want nil", top, err)
		}
		if _, err := g.Untracked(t.Context(), top); err != nil {
			t.Errorf("Untracked of TopLevel's answer %q: %v, want nil", top, err)
		}
		if trees, err := g.Worktrees(t.Context(), top); err != nil || len(trees) != 2 {
			t.Errorf("Worktrees of TopLevel's answer %q: %+v, %v, want two, nil", top, trees, err)
		}
	}
}

// TestTopLevelOfNoRepositoryIsNotReady: TopLevel of a folder outside any repository, of a bare
// repository's folder, of a repository of a format git does not know, and of one another user owns
// (a stand-in exiting 128 as git does there, its configuration a global row alone) is each a
// *NotReady, NoRepository, and "". Untracked outside any repository is a *Failed still. Planted failure: TopLevel without its exit 128 case.
//
// What it costs when this fails: a caller that asks whether a folder is in a repository cannot
// tell "it is not" from a git that broke.
func TestTopLevelOfNoRepositoryIsNotReady(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})
	none, bare := t.TempDir(), t.TempDir()
	hostGit(t, bare, "init", "-q", "--bare")
	format := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	appendConfig(t, format, "[core]\n\trepositoryformatversion = 99\n")
	other := newGit(t, standIn(t, fake.When("* version", fake.Out(gitVersion)), fake.When("* rev-parse --is-inside-work-tree --show-prefix", fake.Err("fatal: detected dubious ownership\n"), fake.Exit(128)), fake.When("* config --list --show-scope -z", fake.Out("global\x00core.pager\nless\x00"))), &runs{})
	for _, c := range []struct {
		name string
		g    *Git
		dir  string
	}{{"outside any repository", g, none}, {"a bare repository", g, bare}, {"a repository of format 99", g, format}, {"another user's repository", other, none}} {
		if top, err := c.g.TopLevel(t.Context(), c.dir); !isNotReady(err, NoRepository) || top != "" {
			t.Errorf("TopLevel %s: %q, %v, want \"\" and a *NotReady, NoRepository", c.name, top, err)
		}
	}
	if got, err := g.Untracked(t.Context(), none); !isFailed(err) || got != nil {
		t.Errorf("Untracked outside any repository: %q, %v, want a *Failed and no list", got, err)
	}
}

// TestTopLevelOutsideTheWorkTreeIsNotReady: TopLevel of a repository's .git folder, and of its
// folder under a local core.worktree naming another folder, one below it or the one above it, is
// each a *NotReady, OutsideWorkTree, and "". Planted failure: inWorkTree taking any top git names
// (red for the folder above), and any answer of --is-inside-work-tree (red for the .git folder).
//
// What it costs when this fails: a caller is handed another folder as the top of the clone it
// holds, and reads or writes there.
func TestTopLevelOutsideTheWorkTreeIsNotReady(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "sub/s.txt": "s\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	outside := func(what, dir string) {
		t.Helper()
		if top, err := g.TopLevel(t.Context(), dir); !isNotReady(err, OutsideWorkTree) || top != "" {
			t.Errorf("TopLevel %s: %q, %v, want \"\" and a *NotReady, OutsideWorkTree", what, top, err)
		}
	}
	outside("of the .git folder", filepath.Join(repo, ".git"))
	for what, tree := range map[string]string{"another folder": t.TempDir(), "a folder below": filepath.Join(repo, "sub"), "the folder above": filepath.Dir(repo)} {
		hostGit(t, repo, "config", "core.worktree", tree)
		outside("under a core.worktree naming "+what, repo)
	}
}

// TestTopLevelOfAConfigGitCannotParseIsFailed: TopLevel of a repository whose own configuration
// git cannot parse, where git exits 128 as it does outside any repository, is a *Failed, never a
// *NotReady, and "". Planted failure: every exit 128 read as NoRepository.
//
// What it costs when this fails: a caller reads a clone with a broken configuration as a folder in
// no repository, and makes a new one over it.
func TestTopLevelOfAConfigGitCannotParseIsFailed(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	appendConfig(t, repo, "[core\n")
	top, err := newGit(t, gittest.GitPath(t), &runs{}).TopLevel(t.Context(), repo)
	if _, ok := errors.AsType[*NotReady](err); ok || !isFailed(err) || top != "" {
		t.Errorf("TopLevel of a repository whose configuration cannot be parsed: %q, %v, want \"\" and a *Failed", top, err)
	}
}

// TestTopLevelRefusesAPathGitDoesNotPrint: a top with no newline after it, or one that is not
// clean, from a stand-in, is a *Failed and "", though the folder it names is the top; and a dir
// that is not absolute is ErrBadPath with nothing started. Planted failure: TopLevel answering
// what --show-toplevel printed with no printedPath.
//
// What it costs when this fails: a caller holds a path cut short, or one no other method takes, as
// the top of its clone.
func TestTopLevelRefusesAPathGitDoesNotPrint(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{"no newline": slash(root), "a path that is not clean": slash(root) + "/./\n"} {
		g := newGit(t, standIn(t, fake.When("* version", fake.Out(gitVersion)), fake.When("* config -z --get-regexp *", noKey()...), fake.When("* rev-parse --is-inside-work-tree --show-prefix", fake.Out("true\n\n")), fake.When("* rev-parse --show-toplevel", fake.Out(out)), fake.When("* rev-parse --absolute-git-dir", fake.Out(slash(filepath.Join(root, ".git"))+"\n"))), &runs{})
		if top, err := g.TopLevel(t.Context(), root); !isFailed(err) || top != "" {
			t.Errorf("TopLevel of %s: %q, %v, want \"\" and a *Failed", name, top, err)
		}
	}
	r := &runs{}
	if top, err := newGit(t, gittest.GitPath(t), r).TopLevel(t.Context(), "sub"); !errors.Is(err, ErrBadPath) || top != "" || len(r.verbs()) != 0 {
		t.Errorf("TopLevel of a relative dir: %q, %v, ran %q, want \"\", ErrBadPath and nothing run", top, err, r.verbs())
	}
}
