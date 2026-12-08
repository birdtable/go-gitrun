package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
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

// Paths is which files of a range PatchPaths reads: the files at Include, or every file the range
// changes when Include is empty, less the files at Exclude. Each path is a path of a tree, as
// Entry's Path is, and a folder's path is every file under it. Both empty is no Paths.
type Paths struct {
	Include []string
	Exclude []string
}

// PatchPaths answers Patch's patch from base's tree to head's held to p, under Patch's guard: the
// files at p.Include, or the whole range's when it is empty, less those at p.Exclude. gitrun writes
// each path after fixed pathspec magic, :(literal) for an include and :(exclude,literal) for an
// exclude, and git reads the rest as a name alone: one that starts with : or - or holds *, ? or [
// names the file of that name, never magic, a wildcard or an option, and no other magic reaches
// git. A rename is read as one only when both its paths are read; with one of them, it is that path
// added or deleted. A path that is no path of a tree (empty, absolute, with an empty, . or .. part,
// a .git part, a backslash or a control character) is an ErrValue, and so is a Paths with no path
// at all, which would be the whole range; each starts nothing. A base or head that starts with - is
// an ErrValue too, and Rev and the repository answer the rest as for Patch. A root below the top of
// its work tree is a *NotReady, BelowTop. The cap is per read: a patch past 4 MiB is a *Failed
// matching ErrPastCap, never a short one, and with one Include path, its message names that path. A
// caller keeps each read under the cap by reading a range's paths (Names) in batches, or by leaving
// a file past the cap out (Exclude). A path the range does not change answers nothing.
func (g *Git) PatchPaths(ctx context.Context, root, base, head string, p Paths) ([]byte, error) {
	rs, err := revs(base, head)
	if err != nil {
		return nil, err
	}
	if len(p.Include)+len(p.Exclude) == 0 {
		return nil, fmt.Errorf("%w: no paths, which would be the whole range", errValue)
	}
	vals := make([]Value, 0, len(p.Include)+len(p.Exclude))
	for _, path := range slices.Concat(p.Include, p.Exclude) {
		v, err := treePath().Value(path)
		if err != nil {
			return nil, err
		}
		vals = append(vals, v)
	}
	out, err := g.patchOf(ctx, root, verbPatchPaths(len(p.Include), len(p.Exclude)), rs, vals...)
	if len(p.Include) == 1 && errors.Is(err, errPastCap) {
		return nil, &Failed{What: fmt.Sprintf("the patch of %q is past the cap", p.Include[0]), Err: err}
	}
	return out, err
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

// patchOf is Patch's, PatchPaths' and CommitPatch's tail: in a repository that is not a shallow
// clone, and with paths at the top of its work tree, it resolves each of rs to its commit, runs v
// over them and paths, and answers the patch it printed.
func (g *Git) patchOf(ctx context.Context, root string, v Verb, rs []Value, paths ...Value) ([]byte, error) {
	s, err := g.open(ctx, root, true)
	if err != nil {
		return nil, err
	}
	if len(paths) > 0 {
		if err := s.onTop(ctx); err != nil {
			return nil, err
		}
	}
	if err := s.notShallow(ctx); err != nil {
		return nil, err
	}
	cs := make([]Value, len(rs), len(rs)+len(paths))
	for i, r := range rs {
		if cs[i], err = s.resolve(ctx, r); err != nil {
			return nil, err
		}
	}
	out, err := s.run(ctx, v, Input{}, append(cs, paths...)...)
	if err != nil {
		return nil, s.lacking(ctx, "git diff-tree failed", err)
	}
	if err := parsePatch(out); err != nil {
		return nil, &Failed{What: "git diff-tree printed what it does not print", Err: err}
	}
	return out, nil
}
