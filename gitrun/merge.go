package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
)

// Merge is what git merge-tree --write-tree makes of two commits. Tree is the full object name of
// the merged tree, which the repository then holds; for a merge with conflicts it holds each
// conflicted file with git's conflict markers. Clean is a merge with no conflict. Conflicts is each
// conflicted path once, in git's order, every folder down: empty, never nil, for a clean merge.
type Merge struct {
	Tree      string
	Clean     bool
	Conflicts []string
}

// MergeTree merges commit into into, as git merge would, in the object store alone: it writes the
// merged tree and its blobs, and moves no ref, writes no index and touches no work tree. Before it
// starts merge-tree, Programs' read finds no merge driver (merge.<driver>.driver) and no clean,
// smudge or process filter in the repository's own configuration (local or worktree scope,
// include.path followed), which merge-tree would run for a path an attribute names it for, a filter
// under merge.renormalize; one found is a *NotReady, MergeDriverConfig or FilterConfig, whose Found
// is its key, and nothing more runs. A driver or filter of the account's, under WithHome, or of the
// system's runs as git runs it. No hook runs: merge-tree fires no hook event, and runs with an
// empty hooks folder of its own. A value that starts with - is an ErrValue and starts nothing; one
// Rev refuses otherwise is an ErrBadRev; one that names no commit is a *Missing; in a shallow clone,
// a *NotReady. Two commits that share no commit are a *Failed, as merge-tree refuses them.
//
// What is written between the read and the merge, a driver among it, is not held.
func (g *Git) MergeTree(ctx context.Context, root, into, commit string) (Merge, error) {
	if err := dashed(into, commit); err != nil {
		return Merge{}, err
	}
	ri, err := rev(into)
	if err != nil {
		return Merge{}, err
	}
	rc, err := rev(commit)
	if err != nil {
		return Merge{}, err
	}
	set, err := g.Programs(ctx, root)
	if err != nil {
		return Merge{}, err
	}
	if err := definedHere(set, "filter.<driver>.clean", "filter.<driver>.smudge", "filter.<driver>.process", "merge.<driver>.driver"); err != nil {
		return Merge{}, err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return Merge{}, err
	}
	ci, err := s.resolve(ctx, ri)
	if err != nil {
		return Merge{}, err
	}
	cc, err := s.resolve(ctx, rc)
	if err != nil {
		return Merge{}, err
	}
	out, err := s.withHooks(ctx, verbMergeTree(), Input{}, ci, cc)
	clean := err == nil
	if ex, ok := errors.AsType[*Exited](err); ok && ex.Code == 1 {
		out, err = ex.stdout, nil
	}
	if err != nil {
		return Merge{}, s.lacking(ctx, "git merge-tree failed", err)
	}
	m, err := parseMergeTree(out, len(ci.text), clean)
	if err != nil {
		return Merge{}, &Failed{What: "git merge-tree printed what it does not print", Err: err}
	}
	return m, nil
}

// definedHere is a *NotReady for the first key of set, read from the repository's own
// configuration (local or worktree scope), that one of rows names: MergeDriverConfig for a merge
// driver, FilterConfig for a filter, with Found the key; nil when there is none.
func definedHere(set []Setting, rows ...string) error {
	for _, s := range set {
		row, _ := programUse(s.Key)
		if (s.Scope != "local" && s.Scope != "worktree") || !slices.Contains(rows, row.key) {
			continue
		}
		if row.key == "merge.<driver>.driver" {
			return &NotReady{Reason: MergeDriverConfig, Found: s.Key}
		}
		return &NotReady{Reason: FilterConfig, Found: s.Key}
	}
	return nil
}

// parseMergeTree reads what merge-tree --write-tree --name-only --no-messages -z prints: the merged
// tree's object name, of width bytes, NUL-ended; then, for a merge that is not clean, each
// conflicted path, NUL-ended, one checkTreePath takes, and none twice. A clean merge prints no path.
func parseMergeTree(out []byte, width int, clean bool) (Merge, error) {
	tree, rest, ok := bytes.Cut(out, []byte{0})
	if !ok {
		return Merge{}, errors.New("the tree's name is not NUL-ended")
	}
	id, err := oidValue(string(tree))
	if err != nil {
		return Merge{}, err
	}
	if len(id.text) != width {
		return Merge{}, fmt.Errorf("the tree's name is %d bytes, and the commits' %d", len(id.text), width)
	}
	m := Merge{Tree: id.text, Clean: clean, Conflicts: []string{}}
	for len(rest) > 0 {
		p, after, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			return Merge{}, errors.New("a conflicted path is not NUL-ended")
		}
		if err := checkTreePath(string(p)); err != nil {
			return Merge{}, err
		}
		if slices.Contains(m.Conflicts, string(p)) {
			return Merge{}, fmt.Errorf("the path %q is named twice", clip(string(p)))
		}
		m.Conflicts, rest = append(m.Conflicts, string(p)), after
	}
	if clean && len(m.Conflicts) > 0 {
		return Merge{}, fmt.Errorf("a merge that exited 0 names %d conflicted paths", len(m.Conflicts))
	}
	return m, nil
}
