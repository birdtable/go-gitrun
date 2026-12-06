package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
)

// Patch answers the patch from base's tree to head's, as git diff --text -M -D base head prints it
// with no line of context, every file's lines as text: a rename as one, under the repository's
// rename limit, with its lines; a deleted file as its diff --git, deleted file mode and index lines
// alone, with none of its lines; and a submodule as the change of its commit. No diff, external or
// textconv program the repository's configuration or attributes name runs, and no color or prefix
// setting of the repository's changes what is printed; the path in a patch's header lines is
// quoted as core.quotePath says, so a caller that needs a file's path reads it from Changes. A base
// or head that starts with - is an ErrValue and starts nothing; one Rev refuses otherwise is an
// ErrBadRev; one that names no commit is a *Missing; in a shallow clone, a *NotReady. A patch past
// 4 MiB is a *Failed matching ErrPastCap, never a short one; the cap counts what is printed, so a
// deleted file counts its header lines alone. No difference is an empty patch.
func (g *Git) Patch(ctx context.Context, root, base, head string) ([]byte, error) {
	rs, err := revs(base, head)
	if err != nil {
		return nil, err
	}
	return g.patchOf(ctx, root, verbPatch(), rs)
}

// parsePatch holds a patch to what diff-tree -p prints for two trees: nothing, or a file's
// "diff --git " header first, and its last line ended. What a file's lines hold is the file's.
func parsePatch(out []byte) error {
	if len(out) == 0 {
		return nil
	}
	if !bytes.HasPrefix(out, []byte("diff --git ")) {
		return fmt.Errorf("a patch that starts %q", clip(string(out)))
	}
	if out[len(out)-1] != '\n' {
		return errors.New("a patch whose last line is not ended")
	}
	return nil
}

// CommitPatch answers the patch of the commit revision names against its first parent, as git
// show --first-parent --text --no-renames -D --format= prints it with no line of context, a root
// commit's against the empty tree, every file's lines as text, under the same guard as Patch: no
// diff, external or textconv program the repository names runs, a deleted file is its header lines
// alone, as in Patch, and a rename is the path it left, deleted, and the path it took. A revision
// that starts with - is an ErrValue and starts nothing; one Rev refuses otherwise is an ErrBadRev;
// one that names no commit is a *Missing; in a shallow clone, a *NotReady. A patch past 4 MiB is a
// *Failed matching ErrPastCap, never a short one; the cap counts what is printed. A commit that
// changes nothing is an empty patch.
func (g *Git) CommitPatch(ctx context.Context, root, revision string) ([]byte, error) {
	rs, err := revs(revision)
	if err != nil {
		return nil, err
	}
	return g.patchOf(ctx, root, verbCommitPatch(), rs)
}

// patchOf is Patch's and CommitPatch's tail: in a repository that is not a shallow clone, it
// resolves each of rs to its commit, runs v over them, and answers the patch it printed.
func (g *Git) patchOf(ctx context.Context, root string, v Verb, rs []Value) ([]byte, error) {
	s, err := g.open(ctx, root, true)
	if err != nil {
		return nil, err
	}
	if err := s.notShallow(ctx); err != nil {
		return nil, err
	}
	cs := make([]Value, len(rs))
	for i, r := range rs {
		if cs[i], err = s.resolve(ctx, r); err != nil {
			return nil, err
		}
	}
	out, err := s.run(ctx, v, Input{}, cs...)
	if err != nil {
		return nil, s.lacking(ctx, "git diff-tree failed", err)
	}
	if err := parsePatch(out); err != nil {
		return nil, &Failed{What: "git diff-tree printed what it does not print", Err: err}
	}
	return out, nil
}
