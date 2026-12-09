package gitrun

import (
	"context"
	"fmt"
	"io"
)

// Archive writes to w a tar of commit's tree, as git archive --format=tar makes it, up to limit
// bytes, 1 to 64 MiB: git's built-in tar, its attributes' export-ignore and export-subst read
// from the commit, and each file's content after the smudge filter an attribute names. The tar is
// written as git prints it. A tar past limit ends the run and is a *Failed matching ErrPastCap; w
// may hold part of the tar then, which the caller discards, as it does on any error. proc keeps
// what it hands on and queues what w has not yet taken, so with a w slower than git, memory holds
// up to about twice limit.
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
	rs, err := revs(commit)
	if err != nil {
		return err
	}
	if w == nil {
		return fmt.Errorf("%w: Archive writes to no writer", errValue)
	}
	if limit < 1 || limit > maxStream {
		return fmt.Errorf("%w: the cap %d is outside 1 to %d", errValue, limit, maxStream)
	}
	set, err := g.Programs(ctx, root)
	if err != nil {
		return err
	}
	if err := defined(set, false, "filter.<driver>.smudge", "filter.<driver>.process"); err != nil {
		return err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return err
	}
	if err := s.onTop(ctx); err != nil {
		return err
	}
	c, err := s.resolve(ctx, rs[0])
	if err != nil {
		return err
	}
	if _, err := s.withHooks(ctx, verbArchive(int(limit)), Input{out: w}, c); err != nil {
		return s.lacking(ctx, "git archive failed", err)
	}
	return nil
}
