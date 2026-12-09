package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// addedTree is a linked work tree of repo that git worktree add made, detached at HEAD, as
// Worktrees answers its path.
func addedTree(t *testing.T, g *Git, repo, name string) string {
	t.Helper()
	hostGit(t, repo, "worktree", "add", "--detach", "--", filepath.Join(t.TempDir(), name))
	trees, err := g.Worktrees(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range trees[1:] {
		if filepath.Base(w.Path) == name {
			return w.Path
		}
	}
	t.Fatalf("worktree list has no %s: %+v", name, trees)
	return ""
}

// TestRemoveWorktreeRemovesAModifiedTreeAndRunsNoFilter: in a repository whose attributes give
// every path a clean filter its config defines, RemoveWorktree of a linked work tree with a file
// changed in place, of the same size and an older time, which git's clean check would hash
// through the filter, removes the tree and its admin folder, and the filter never runs.
//
// What it costs when this fails: removing a work tree runs a filter the repository's
// configuration names, or a modified work tree is left behind.
func TestRemoveWorktreeRemovesAModifiedTreeAndRunsNoFilter(t *testing.T) {
	t.Parallel()
	repo, _, mark := planted(t)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	tree := addedTree(t, g, repo, "wt")
	prog := markProgram(t, filepath.Dir(mark), mark, "filter.x.clean")
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=x\n", 0o600)
	appendConfig(t, repo, "[filter \"x\"]\n\tclean = "+slash(prog)+"\n")
	file := filepath.Join(tree, "a.txt")
	writeFile(t, file, "b\n", 0o600)
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}

	err := g.RemoveWorktree(t.Context(), repo, tree)
	onlyNotHeld(t, "RemoveWorktree of a modified tree", mark, nil, err)
	if err != nil {
		t.Errorf("RemoveWorktree of a modified tree: %v, want it removed", err)
	}
	if _, serr := os.Stat(tree); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("the tree is still there: %v", serr)
	}
	if trees, err := g.Worktrees(t.Context(), repo); err != nil || len(trees) != 1 {
		t.Errorf("Worktrees after the remove = %+v, %v, want the main one alone", trees, err)
	}
}

// TestRemoveWorktreeRefusesAnyTreeButALinkedOneAndRemovesNothing: RemoveWorktree of the main work
// tree, of a folder git does not list, of a path that is not absolute and clean, of a locked
// linked tree, and of a linked tree whose folder is now a link to the main tree's parent or to the
// common git dir, is an ErrValue, or ErrBadPath for the path, and no worktree remove starts. Each
// tree is still listed after.
//
// What it costs when this fails: a caller's path removes the main work tree, the repository's
// git dir, a folder that holds them, or a tree its owner locked.
func TestRemoveWorktreeRefusesAnyTreeButALinkedOneAndRemovesNothing(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	locked := addedTree(t, g, repo, "locked")
	hostGit(t, repo, "worktree", "lock", "--", locked)
	trees, err := g.Worktrees(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		name, tree string
		want       error
	}
	rows := []row{
		{"the main tree", trees[0].Path, ErrValue},
		{"a folder git does not list", t.TempDir(), ErrValue},
		{"a path not absolute", "wt", ErrBadPath},
		{"a path not clean", locked + string(os.PathSeparator) + ".", ErrBadPath},
		{"a locked tree", locked, ErrValue},
	}
	for _, l := range []struct{ name, to string }{{"main", filepath.Dir(trees[0].Path)}, {"common", filepath.Join(trees[0].Path, ".git")}} {
		tree := addedTree(t, g, repo, l.name)
		if err := os.RemoveAll(tree); err != nil {
			t.Fatal(err)
		}
		t.Run("a tree linked to the "+l.name, func(t *testing.T) {
			mustLink(t, l.to, tree)
			if err := g.RemoveWorktree(t.Context(), repo, tree); !errors.Is(err, ErrValue) {
				t.Errorf("RemoveWorktree of a tree linked to the %s: %v, want %v", l.name, err, ErrValue)
			}
		})
	}
	for _, c := range rows {
		if err := g.RemoveWorktree(ctx, repo, c.tree); !errors.Is(err, c.want) {
			t.Errorf("RemoveWorktree of %s: %v, want %v", c.name, err, c.want)
		}
	}
	if slices.Contains(r.verbs(), "worktree-remove") {
		t.Errorf("worktree remove started: %q", r.verbs())
	}
	after, err := g.Worktrees(ctx, repo)
	if err != nil || len(after) != 4 {
		t.Errorf("Worktrees after = %+v, %v, want the main tree, the locked one and the two linked ones", after, err)
	}
}
