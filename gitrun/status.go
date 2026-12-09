package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Status is a work tree's branch and how many paths differ, as git status counts them. Branch is
// "" on a detached HEAD, and Upstream "" with none set. Ahead and Behind are nil when git gives no
// count, with no upstream or one that is gone, never 0. Staged counts the paths whose index entry
// differs from HEAD's, Changed those whose work file differs from the index entry, so a path can
// count in both; Unmerged counts the paths of a merge in progress, Untracked the untracked files
// and folders git lists, ignored ones left out.
type Status struct {
	Branch, Upstream                     string
	Detached                             bool
	Ahead, Behind                        *int
	Staged, Changed, Untracked, Unmerged int
}

// Status reads the work tree at root as git status does, once Programs' read finds no clean or
// process filter in the repository's own configuration (local or worktree scope, include.path
// followed): git status runs the clean filter of any driver an attribute names, and no pin can take
// a filter back, since the repository picks the driver's name. A filter found is a *NotReady,
// FilterConfig, whose Found is its key, and nothing more runs; Programs' own refusals are answered
// as they are. A filter of the account's, under WithHome, or of the system's runs as git runs it:
// those are the account's and the machine's, which the caller trusts. Status runs no hook (on git
// 2.54 and later, a configuration that names one is a *NotReady, HookConfig, as for a Writes verb,
// but on 2.55 and 2.56 one on an event off status's row, post-index-change)
// and no fsmonitor, writes no refreshed index back, and reads no submodule. A listing past 4 MiB
// is a *Failed matching ErrPastCap.
//
// Before status, Status reads, as Untracked does, whether the work tree git reports for root is its
// repository's own: a core.worktree naming another folder, above root among them, would have git
// count another folder's paths, a tracked file there as deleted, so such a root, or one inside a git
// dir, is a *NotReady, OutsideWorkTree, and no status runs. A root below the top of its own work
// tree is read as git reads it.
//
// What is written between the read and the status, a filter among it, is not held.
func (g *Git) Status(ctx context.Context, root string) (Status, error) {
	set, err := g.Programs(ctx, root)
	if err != nil {
		return Status{}, err
	}
	if err := defined(set, true, "filter.<driver>.clean", "filter.<driver>.process"); err != nil {
		return Status{}, err
	}
	sess, err := g.open(ctx, root, true)
	if err != nil {
		return Status{}, err
	}
	if err := sess.inWorkTree(ctx); err != nil {
		return Status{}, err
	}
	out, err := sess.withHooks(ctx, verbStatus(), Input{})
	if err != nil {
		return Status{}, answer("git status failed", err)
	}
	st, err := parseStatus(out)
	if err != nil {
		return Status{}, &Failed{What: "git status printed what it does not print", Err: err}
	}
	return st, nil
}

// verbStatus is git status in its porcelain v2 form, NUL-ended, with the branch and its counts
// (a porcelain format reads no status.aheadBehind), no rename found, no submodule read and the untracked
// files listed as status.showUntrackedFiles=normal does. status is off the read list, since it
// runs the clean filter an attribute names, so a caller's status runs only with Writes; this one
// runs with Writes too, after Status's read, with an empty hooks folder of its own (withHooks), the
// hook read and every hook event's pin: it is held to the rules of a writing verb, and the read
// list does not grow for it.
func verbStatus() Verb {
	return Verb{
		Name:    "status",
		Args:    words("status", "--porcelain=v2", "--branch", "-z", "--no-renames", "--ignore-submodules=all", "--untracked-files=normal"),
		Max:     maxListing,
		Objects: true,
		Writes:  true,
	}
}

// parseStatus reads what git status --porcelain=v2 --branch -z prints: headers, "# " and a key,
// of which it reads branch.head, branch.upstream and branch.ab and skips the rest, as git's
// documentation says a reader should; then an entry for each path. A rename's entry ("2") is
// followed by the path it was renamed from. Any other entry is an error.
func parseStatus(out []byte) (Status, error) {
	var st Status
	for len(out) > 0 {
		line, rest, ok := bytes.Cut(out, []byte{0})
		if !ok {
			return Status{}, errors.New("an entry is not ended by NUL")
		}
		out = rest
		renamed, err := st.entry(string(line))
		if err != nil {
			return Status{}, err
		}
		if renamed {
			if _, out, ok = bytes.Cut(out, []byte{0}); !ok {
				return Status{}, errors.New("a rename names no path it was renamed from")
			}
		}
	}
	return st, nil
}

// entry counts one header or entry, and says whether it is a rename's, which the path it was
// renamed from follows.
func (st *Status) entry(line string) (bool, error) {
	kind, text, _ := strings.Cut(line, " ")
	switch kind {
	case "#":
		return false, st.header(text)
	case "1", "2":
		if len(text) < 2 {
			return false, fmt.Errorf("an entry with no XY: %q", clip(line))
		}
		if text[0] != '.' {
			st.Staged++
		}
		if text[1] != '.' {
			st.Changed++
		}
		return kind == "2", nil
	case "u":
		st.Unmerged++
	case "?":
		st.Untracked++
	default:
		return false, fmt.Errorf("an entry git does not print: %q", clip(line))
	}
	return false, nil
}

// header reads one header's text, past its "# ".
func (st *Status) header(text string) error {
	key, val, _ := strings.Cut(text, " ")
	switch key {
	case "branch.head":
		st.Detached = val == "(detached)"
		if !st.Detached {
			st.Branch = clean(val)
		}
	case "branch.upstream":
		st.Upstream = clean(val)
	case "branch.ab":
		a, b, _ := strings.Cut(val, " ")
		ahead, aerr := strconv.Atoi(strings.TrimPrefix(a, "+"))
		behind, berr := strconv.Atoi(strings.TrimPrefix(b, "-"))
		if !strings.HasPrefix(a, "+") || !strings.HasPrefix(b, "-") || aerr != nil || berr != nil || ahead < 0 || behind < 0 {
			return fmt.Errorf("branch.ab git does not print: %q", clip(val))
		}
		st.Ahead, st.Behind = &ahead, &behind
	}
	return nil
}
