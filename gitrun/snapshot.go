package gitrun

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Snapshot answers the full name of a commit of root's tracked work tree and index, as git stash
// create makes one, or "" when neither differs from HEAD. It moves no ref: refs/stash, the stash
// list and every branch are as they were, and nothing reaches the commit, which a gc may take once
// it is old. Its author and committer are gitrun <gitrun@invalid>, whatever the repository's
// configuration names, and it is not signed. An untracked file is not in it.
//
// stash create runs the clean filter an attribute names for a file whose stat changed, and, for a
// checked-out submodule, git status inside it under the submodule's own configuration, which no
// setting stash create reads keeps out. So Snapshot reads first, and starts no stash create when:
// the repository's own configuration defines a clean or process filter, read as Programs reads
// it, a *NotReady, FilterConfig, as for Status; root is not the top of its work tree, a *NotReady,
// BelowTop; the index holds a path at another stage than 0, a *NotReady, MergeInProgress; or the
// index holds a submodule whose folder in the work tree has anything at .git, or is reached
// through a link out of it, a *NotReady, Submodule, Found its path. stash create writes the
// refreshed index, so it runs as a Writes verb of gitrun's own, with an empty hooks folder and
// every hook event's pin, after the hook read.
func (g *Git) Snapshot(ctx context.Context, root string) (string, error) {
	set, err := g.Programs(ctx, root)
	if err != nil {
		return "", err
	}
	if err := defined(set, true, "filter.<driver>.clean", "filter.<driver>.process"); err != nil {
		return "", err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return "", err
	}
	if err := s.onTop(ctx); err != nil {
		return "", err
	}
	files, err := s.index(ctx)
	if err != nil {
		return "", err
	}
	if err := noSubmoduleOut(root, files); err != nil {
		return "", err
	}
	out, err := s.withHooks(ctx, verbSnapshot(), Input{})
	if err != nil {
		return "", s.lacking(ctx, "git stash create failed", err)
	}
	if len(out) == 0 {
		return "", nil
	}
	id, err := parseOIDLine(out)
	if err != nil {
		return "", &Failed{What: "git stash create printed what it does not print", Err: err}
	}
	return id.text, nil
}

// noSubmoduleOut is a *NotReady, Submodule, for the first submodule of files, the index's entries,
// with anything at its folder's .git under root, the top of the work tree: a .git folder or file
// git would read as the submodule's repository, or anything else there. A folder reached through
// a link that leaves root is refused too, since os.Root does not follow it; only nothing there
// passes.
func noSubmoduleOut(root string, files []Entry) (err error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, r.Close()) }()
	for _, e := range files {
		if !e.Submodule {
			continue
		}
		if _, err := r.Lstat(filepath.Join(filepath.FromSlash(e.Path), ".git")); !errors.Is(err, fs.ErrNotExist) {
			return &NotReady{Reason: Submodule, Found: e.Path}
		}
	}
	return nil
}
