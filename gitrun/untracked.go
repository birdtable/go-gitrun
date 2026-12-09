package gitrun

import (
	"context"
	"errors"
	"strings"
)

// Untracked lists the untracked files of the work tree at root as git ls-files --others
// --exclude-standard lists them: each path relative to root, in git's order, as it is on disk
// (-z, so no name is quoted and a newline in one is part of it). A file that .gitignore, the
// repository's info/exclude or core.excludesFile ignores is left out. A file in an untracked
// folder is listed by its own path, never the folder's; an untracked folder that holds a
// repository of its own is one entry, its path and a slash ("sub/"), and nothing within it is
// listed. No submodule is read. A tree with no untracked file is an empty list, not nil.
//
// Untracked runs on the read list, without Writes, and takes no refusal of a filter, since
// ls-files --others reads no file's content and so runs no clean or process filter an attribute
// names. It runs no fsmonitor (core.fsmonitor=false, as every run) and reads no untracked cache
// (core.untrackedCache=false), so git answers from the folders it reads; no hook, pager or other
// program runs, and no index is written. docs/gitrun.md says what of git 2.56.0's source holds this.
// A listing past 4 MiB is a *Failed matching ErrPastCap, never a short list.
//
// Untracked first reads, with rev-parse --is-inside-work-tree, whether root is in the work tree git
// reports: a core.worktree that names another folder would have git list that folder's files, or
// none, so a root outside it is a *NotReady, OutsideWorkTree, and no list. An exit 0 with anything
// on stderr is a *Failed naming its first line, and no list: git warns there of a folder it could
// not open, and leaves that folder's files out of a list that would read as whole.
func (g *Git) Untracked(ctx context.Context, root string) ([]string, error) {
	s, err := g.open(ctx, root, true)
	if err != nil {
		return nil, err
	}
	if err := s.inWorkTree(ctx); err != nil {
		return nil, err
	}
	return parsed(ctx, s, verbUntracked(), "ls-files", parseUntracked)
}

// inWorkTree is nil when the root is in the work tree git reports for its repository, at its top
// or below it, and a *NotReady, OutsideWorkTree, when it is not: a core.worktree names another
// folder, above or below it, or the root is inside a git dir. The answer is git's own, from
// --is-inside-work-tree, so no path git printed is compared with the root.
func (s *session) inWorkTree(ctx context.Context) error {
	out, err := s.run(ctx, verbWorkTop(), Input{})
	if err != nil {
		return answer("git rev-parse --is-inside-work-tree failed", err)
	}
	if !strings.HasPrefix(string(out), "true\n") {
		return &NotReady{Reason: OutsideWorkTree}
	}
	return nil
}

// verbUntracked is git ls-files listing the untracked files under the standard exclusions,
// NUL-ended. ls-files without --modified is on the read list; this one also pins the untracked
// cache off (untrackedPins), and is quiet: a warning on stderr fails it. Objects, since with a
// sparse index ls-files may read a tree.
func verbUntracked() Verb {
	return Verb{
		Name:      "untracked",
		Args:      words("ls-files", "--others", "--exclude-standard", "-z"),
		Max:       maxListing,
		Objects:   true,
		untracked: true,
		quiet:     true,
	}
}

// parseUntracked reads what ls-files --others -z prints: paths, each ended by NUL. An entry not
// ended by NUL and an empty entry are errors. No output is an empty list, not nil.
func parseUntracked(out []byte) ([]string, error) {
	recs, err := records(out)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(recs))
	for _, r := range recs {
		if len(r) == 0 {
			return nil, errors.New("an entry is empty")
		}
		paths = append(paths, string(r))
	}
	return paths, nil
}
