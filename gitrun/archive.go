package gitrun

import (
	"context"
	"fmt"
	"io"
)

// Archive writes to w a tar of commit's tree, as git archive --format=tar makes it, up to limit
// bytes, 1 to the largest int: git's built-in tar, its attributes' export-ignore and export-subst
// read from the commit, and each file's content after the smudge filter an attribute names. The tar
// is written as git prints it, at most 32 KiB a Write, and no copy is kept. A tar past limit ends
// the run and is a *Failed matching ErrPastCap; w may hold part of the tar then, which the caller
// discards, as it does on any error.
//
// A write to w that fails, or writes short with no error (io.ErrShortWrite), ends the run at once
// and is the error, wrapped. git waits while w takes its time, within the run's 120 seconds (twelve
// times WithDeadline's), and the end of ctx ends git sooner. Archive returns only once the Write it
// waits on has returned, though, so a w that can block for ever is the caller's to end, as an
// io.PipeWriter is by its reader's CloseWithError.
//
// It reads Programs first: a smudge or process filter that any scope git reads defines, the
// repository's own (local or worktree, include.path followed) and the account's under WithHome,
// is a *NotReady, FilterConfig, and archive never starts, since a commit's own .gitattributes
// names the driver and git-lfs's smudge fetches what a commit's .lfsconfig names. Without WithHome,
// git reads no account's or system's configuration at all (gitenv.Env). No tar.<format>.command
// runs. A root below the top of its work tree is a *NotReady, BelowTop, since git archive there
// writes that folder's subtree alone. A commit that starts with - is an ErrValue and starts
// nothing, as are a nil w and a limit out of range; one Rev refuses otherwise is an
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
	room, err := streamCap(limit, 0)
	if err != nil {
		return err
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
	out := &streamOut{take: func(p []byte) error {
		if err := writeAll(w, p); err != nil {
			return fmt.Errorf("gitrun: writing the tar: %w", err)
		}
		return nil
	}}
	_, err = s.withHooks(ctx, verbArchive(room), Input{out: out}, c)
	if err == nil || out.err != nil {
		return err
	}
	return s.lacking(ctx, "git archive failed", err)
}
