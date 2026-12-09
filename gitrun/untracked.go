package gitrun

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
// Untracked first reads whether the work tree git reports for root is its repository's own: a
// core.worktree that names another folder, above root, below it or beside it, would have git list
// that folder's files, or none, or a tracked file as untracked, so such a root is a *NotReady,
// OutsideWorkTree, and no list (inWorkTree). An exit 0 with anything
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

// inWorkTree is nil when the root is in its repository's own work tree, at its top or below it,
// and a *NotReady, OutsideWorkTree, when it is not. git answers first, from --is-inside-work-tree:
// a root inside a git dir, or outside a core.worktree that names a folder below or beside it, is
// in no work tree. A core.worktree that names a folder above the root has git answer true, with
// the root below its top, so the top git reports, --show-toplevel, must be the repository's own:
// the folder git's discovery found it in, the nearest at or above the root, links resolved, that
// holds a .git (ownTop). The two are compared as folders, by os.SameFile, so a link, a case or a
// short name in what git printed cannot change the answer. A core.worktree naming the
// repository's own folder, as an absorbed submodule's does, passes. GIT_WORK_TREE never reaches git
// (gitenv.Env removes it).
func (s *session) inWorkTree(ctx context.Context) error {
	out, err := s.run(ctx, verbWorkTop(), Input{})
	if err != nil {
		return answer("git rev-parse --is-inside-work-tree failed", err)
	}
	if !strings.HasPrefix(string(out), "true\n") {
		return &NotReady{Reason: OutsideWorkTree}
	}
	out, err = s.run(ctx, verbTopLevel(), Input{})
	if err != nil {
		return answer("git rev-parse --show-toplevel failed", err)
	}
	top, err := os.Stat(filepath.FromSlash(strings.TrimSuffix(string(out), "\n")))
	if err != nil {
		return &Failed{What: "git rev-parse --show-toplevel printed a folder that cannot be read", Err: err}
	}
	if own, err := ownTop(s.dir); err != nil || !os.SameFile(top, own) {
		return &NotReady{Reason: OutsideWorkTree}
	}
	return nil
}

// ownTop is the folder git's discovery finds the repository of dir in: the nearest folder at or
// above dir, links resolved as the working directory git starts in has them, that holds a .git,
// file or folder.
func ownTop(dir string) (fs.FileInfo, error) {
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("gitrun: resolving the root: %w", err)
	}
	for {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			fi, err := os.Stat(d)
			if err != nil {
				return nil, fmt.Errorf("gitrun: reading the repository's top: %w", err)
			}
			return fi, nil
		}
		up := filepath.Dir(d)
		if up == d {
			return nil, fs.ErrNotExist
		}
		d = up
	}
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
