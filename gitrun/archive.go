package gitrun

import (
	"context"
	"fmt"
	"io"
	"slices"
)

// Archive writes to w a tar of commit's tree, as git archive --format=tar makes it, up to limit
// bytes, 1 to 64 MiB: git's built-in tar, its attributes' export-ignore and export-subst read
// from the commit, and each file's content after the smudge filter an attribute names. The tar is
// written as git prints it. A tar past limit ends the run and is a *Failed matching ErrPastCap; w
// may hold part of the tar then, which the caller discards, as it does on any error. Memory holds
// up to limit as well, as proc keeps what it hands on.
//
// It reads Programs first: a smudge or process filter that any scope git reads defines, the
// repository's own (local or worktree, include.path followed) and the account's under WithHome,
// is a *NotReady, FilterConfig, and archive never starts, since a commit's own .gitattributes
// names the driver and git-lfs's smudge fetches what a commit's .lfsconfig names. Without WithHome,
// git reads no account's or system's configuration at all (gitenv.Env). No tar.<format>.command
// runs. A root below the top of its work tree is a *NotReady, BelowTop, since git archive there
// writes that folder's subtree alone. A commit that starts with - is an ErrValue and starts
// nothing, as are a nil w and a limit outside 1 to 64 MiB; one Rev refuses otherwise is an
// ErrBadRev, and one that names no commit a *Missing, or a *NotReady in a shallow clone where it
// may be past the cut.
func (g *Git) Archive(ctx context.Context, root, commit string, w io.Writer, limit int64) error {
	if err := dashed(commit); err != nil {
		return err
	}
	if w == nil {
		return fmt.Errorf("%w: Archive writes to no writer", errValue)
	}
	if limit < 1 || limit > maxStream {
		return fmt.Errorf("%w: the cap %d is outside 1 to %d", errValue, limit, maxStream)
	}
	rc, err := rev(commit)
	if err != nil {
		return err
	}
	set, err := g.Programs(ctx, root)
	if err != nil {
		return err
	}
	if err := definedAnywhere(set, "filter.<driver>.smudge", "filter.<driver>.process"); err != nil {
		return err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return err
	}
	if err := s.onTop(ctx); err != nil {
		return err
	}
	c, err := s.resolve(ctx, rc)
	if err != nil {
		return err
	}
	if _, err := s.withHooks(ctx, verbArchive(int(limit)), Input{out: w}, c); err != nil {
		return s.lacking(ctx, "git archive failed", err)
	}
	return nil
}

// definedAnywhere is a *NotReady, FilterConfig, for the first key of set, of any scope, that one of
// rows names, with Found the key; nil when there is none.
func definedAnywhere(set []Setting, rows ...string) error {
	for _, s := range set {
		if row, _ := programUse(s.Key); slices.Contains(rows, row.key) {
			return &NotReady{Reason: FilterConfig, Found: s.Key}
		}
	}
	return nil
}
