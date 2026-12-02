package gitrun

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// WorkDiffers answers whether the work tree differs from commit's tree at any of paths, each a
// path of a tree as Entry's Path is: a file, a link or a folder, every file under it read. It runs
// git diff --quiet once a path, in paths' order, and stops at the first that differs. Content is
// compared as git compares it, after the clean filter an attribute names, with no diff program,
// no textconv and no submodule read (--ignore-submodules=all): a submodule's path answers false. A
// path the commit holds and the work tree lacks answers true; a file the index does not track is
// not read, so a path neither the commit nor the index holds answers false. No paths answers false
// and starts nothing.
//
// diff may write the refreshed index back, so it runs as a Writes verb of gitrun's own, with an
// empty hooks folder, and after a read before the run: a clean or process filter the repository's
// own configuration (local or worktree scope) defines is a *NotReady, FilterConfig, and nothing
// runs; one only the global or system scope defines is the user's own, as for Status. A commit
// that starts with - is an ErrValue and starts nothing, and so is a path that is no path of a tree,
// or one git would read as more than a path: one that starts with : or holds *, ?, [ or \. A
// commit Rev refuses otherwise is an ErrBadRev; one that names no commit is a *Missing, or a
// *NotReady in a shallow clone where it may be past the cut. A root below the top of its work tree
// is a *NotReady, BelowTop.
func (g *Git) WorkDiffers(ctx context.Context, root, commit string, paths []string) (bool, error) {
	if err := dashed(commit); err != nil {
		return false, err
	}
	rc, err := rev(commit)
	if err != nil {
		return false, err
	}
	vals := make([]Value, 0, len(paths))
	for _, p := range paths {
		v, err := pathOnly(p)
		if err != nil {
			return false, err
		}
		vals = append(vals, v)
	}
	if len(vals) == 0 {
		return false, nil
	}
	set, err := g.Programs(ctx, root)
	if err != nil {
		return false, err
	}
	if err := definedHere(set, "filter.<driver>.clean", "filter.<driver>.process"); err != nil {
		return false, err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return false, err
	}
	if err := s.onTop(ctx); err != nil {
		return false, err
	}
	c, err := s.resolve(ctx, rc)
	if err != nil {
		return false, err
	}
	for _, p := range vals {
		_, err := s.withHooks(ctx, verbWorkDiffers(), Input{}, c, p)
		if ex, ok := errors.AsType[*Exited](err); ok && ex.Code == 1 {
			return true, nil
		}
		if err != nil {
			return false, s.lacking(ctx, "git diff failed", err)
		}
	}
	return false, nil
}

// pathOnly is p as a path of a tree, or an ErrValue: one checkTreePath refuses, or one git's
// pathspec reads as more than a name, magic after a leading : or a wildcard *, ? or [. checkTreePath
// already refuses a backslash, which escapes a wildcard.
func pathOnly(p string) (Value, error) {
	if strings.HasPrefix(p, ":") || strings.ContainsAny(p, `*?[\`) {
		return Value{}, fmt.Errorf("%w: %q is read as a pathspec, not a path", errValue, p)
	}
	return treePath().Value(p)
}
