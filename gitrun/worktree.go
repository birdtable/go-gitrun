package gitrun

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RemoveWorktree removes tree, a linked work tree of root's repository: its files, modified or
// not, and its admin folder. Before it starts worktree remove, it reads the work trees and the
// common git dir: tree must be a Path Worktrees answers for root, as it answers it, and not the
// main work tree or a locked one; and tree, its links resolved, must neither be nor hold the main
// work tree or the common git dir. Otherwise it is an ErrValue, a Path that is not absolute and
// clean an ErrBadPath, and nothing is removed. No clean filter, fsmonitor or hook runs: one --force
// skips git's clean check, which would run status in the tree, and the remove runs with an empty
// hooks folder of its own.
//
// A caller's own Writes Verb `worktree remove -- <Path>` (Verb) is the other remove: never
// forced, so git itself refuses a tree with a modified or untracked file, a locked tree, the main
// work tree and a folder that is no work tree, and runs status in the tree, under the filter read
// Run gives it at the repository and at the tree.
//
// What is moved or linked between the read and the remove is not held.
func (g *Git) RemoveWorktree(ctx context.Context, root, tree string) error {
	p, err := Path().Value(tree)
	if err != nil {
		return err
	}
	trees, err := g.Worktrees(ctx, root)
	if err != nil {
		return err
	}
	s, err := g.open(ctx, root, false)
	if err != nil {
		return err
	}
	common, err := s.commonDir(ctx)
	if err != nil {
		return err
	}
	if err := removable(trees, common, tree); err != nil {
		return err
	}
	if _, err := s.withHooks(ctx, verbRemoveWorktree(), Input{}, p); err != nil {
		return answer("git worktree remove failed", err)
	}
	return nil
}

// removable is nil when tree is one of trees, as worktree list answers them, past the first, the
// main one, and not locked; and when tree, its links resolved, neither is nor holds the main work
// tree or common, the common git dir. Otherwise it is an ErrValue.
func removable(trees []Worktree, common, tree string) error {
	i := -1
	for j, w := range trees {
		if w.Path == tree {
			i = j
		}
	}
	switch {
	case i < 0:
		return fmt.Errorf("%w: %q is no work tree of the repository's", errValue, clip(tree))
	case i == 0:
		return fmt.Errorf("%w: %q is the main work tree", errValue, clip(tree))
	case trees[i].Locked:
		return fmt.Errorf("%w: %q is locked", errValue, clip(tree))
	}
	resolved, err := filepath.EvalSymlinks(tree)
	if err != nil {
		return fmt.Errorf("%w: %q cannot be resolved: %w", errValue, clip(tree), err)
	}
	for _, kept := range []struct{ what, path string }{{"the main work tree", trees[0].Path}, {"the common git dir", common}} {
		k, err := filepath.EvalSymlinks(kept.path)
		if err != nil {
			return fmt.Errorf("%w: %s cannot be resolved: %w", errValue, kept.what, err)
		}
		if holds(resolved, k) {
			return fmt.Errorf("%w: %q is or holds %s", errValue, clip(tree), kept.what)
		}
	}
	return nil
}

// holds is whether dir is path or a folder above it, both absolute and clean.
func holds(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}

// commonDir answers the repository's common git dir, absolute and clean.
func (s *session) commonDir(ctx context.Context) (string, error) {
	out, err := s.run(ctx, verbCommonDir(), Input{})
	if err != nil {
		return "", answer("git rev-parse --git-common-dir failed", err)
	}
	return printedPath(out)
}

// printedPath is the one path rev-parse printed, less its newline, in this system's form; a *Failed
// where it is not absolute and clean.
func printedPath(out []byte) (string, error) {
	dir, ok := strings.CutSuffix(string(out), "\n")
	if err := checkPath(filepath.FromSlash(dir)); !ok || err != nil {
		return "", &Failed{What: "git rev-parse printed what it does not print", Err: fmt.Errorf("%q", clip(string(out)))}
	}
	return filepath.FromSlash(dir), nil
}
