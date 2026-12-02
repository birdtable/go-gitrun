package gitrun

import (
	"context"
	"fmt"
	"strconv"
)

// Renames is how Names reads a rename, one of a closed list. The zero Renames is none.
type Renames int

// The forms of Names: NoRenames names a rename as the path it left and the path it took, as git
// diff --name-only --no-renames does; NewPaths names each path the head holds that differs, a
// rename by the path it took and no path the head lacks, as git diff --name-only -M
// --diff-filter=d does.
const (
	NoRenames Renames = iota + 1
	NewPaths
)

// String is the form's name.
func (r Renames) String() string {
	switch r {
	case NoRenames:
		return "NoRenames"
	case NewPaths:
		return "NewPaths"
	}
	return "Renames(" + strconv.Itoa(int(r)) + ")"
}

// Names answers the paths that differ between base's tree and head's, in r's form, as git
// diff-tree -r --name-only names them, in git's order and each once: each path every folder down,
// a submodule as its own path. base and head each name a commit or a tree, the empty tree among
// them, and no merge base is read. diff-tree prints no content and reads no work tree, so no diff,
// textconv or filter program the repository names runs, and no pathspec reaches git: a caller
// that wants a folder's paths keeps those that start with it. A base or head that starts with - is
// an ErrValue and starts nothing, and so is a Renames off the list; one Rev refuses otherwise is
// an ErrBadRev; one that names no commit or tree is a *Missing, or a *NotReady in a shallow clone
// where it may be past the cut. A path git prints that a tree cannot hold, one holding a control
// character among them, is a *Failed, never answered in part. None is an empty list.
func (g *Git) Names(ctx context.Context, root, base, head string, r Renames) ([]string, error) {
	if err := dashed(base, head); err != nil {
		return nil, err
	}
	v := verbNames(r)
	if v.Name == "" {
		return nil, fmt.Errorf("%w: %v is no form of Names", errValue, r)
	}
	rb, err := rev(base)
	if err != nil {
		return nil, err
	}
	rh, err := rev(head)
	if err != nil {
		return nil, err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return nil, err
	}
	tb, err := s.resolveAs(ctx, rb, treeOf())
	if err != nil {
		return nil, err
	}
	th, err := s.resolveAs(ctx, rh, treeOf())
	if err != nil {
		return nil, err
	}
	out, err := s.run(ctx, v, Input{}, tb, th)
	if err != nil {
		return nil, s.lacking(ctx, "git diff-tree failed", err)
	}
	paths, err := parseNames(out)
	if err != nil {
		return nil, &Failed{What: "git diff-tree printed what it does not print", Err: err}
	}
	return paths, nil
}

// parseNames reads NUL-ended paths of a tree and answers them in their order, each once.
func parseNames(out []byte) ([]string, error) {
	recs, err := records(out)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(recs))
	seen := make(map[string]bool, len(recs))
	for _, r := range recs {
		p := string(r)
		if err := checkTreePath(p); err != nil {
			return nil, err
		}
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths, nil
}
