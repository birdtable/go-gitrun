package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
)

// CommitChanges is what one commit changes against its first parent, as Changes answers it.
type CommitChanges struct {
	// Commit is the commit's full object name, as the caller gave it.
	Commit string
	// Files is each file the commit adds, deletes or changes, in git's order of paths; none is an
	// empty list.
	Files []FileChange
}

// FileChange is one file a commit changes, as git diff-tree --raw prints it.
type FileChange struct {
	// Status is 'A' for a file added, 'D' deleted, 'M' changed in content or mode, and 'T' changed
	// in type: a file to a link or a submodule, or back.
	Status byte
	// OldMode and NewMode are the file's modes before and after, as git prints them: 100644,
	// 100755, 120000 for a link, 160000 for a submodule, and 000000 on the side the file is absent.
	OldMode, NewMode string
	// OldObject and NewObject are the file's object names before and after, all zeros on the side
	// the file is absent; a submodule's is its commit.
	OldObject, NewObject string
	// Path is the file's path, a path Entry's Path is.
	Path string
}

// Changes answers what each commit changes against its first parent, a root commit against the
// empty tree, in the order given, as git diff-tree -r --raw --no-renames --root
// --diff-merges=first-parent prints it: a file's name, status, modes and objects, every folder
// down, a rename as the path it left and the path it took. It reads no file's content, so no diff
// or textconv program the repository names runs. Each of commits is a full object name and nothing
// else, and names a commit of the repository by exactly that name, or it is ErrBadRev and the read
// does not start: a short name, a name with a space or a line break, a ref, or a tree's, a blob's
// or a tag's object is refused. A path git prints that Entry's Path would not be is a *Failed, as
// is a listing past 4 MiB, matching ErrPastCap, never a short one. In a shallow clone it is a
// *NotReady. No commits is an empty list.
func (g *Git) Changes(ctx context.Context, root string, commits []string) ([]CommitChanges, error) {
	ids := make([]Value, len(commits))
	for i, c := range commits {
		v, err := fullName(c)
		if err != nil {
			return nil, err
		}
		if i > 0 && len(v.text) != len(ids[0].text) {
			return nil, fmt.Errorf("%w: %s and %s are object names of two lengths", errBadRev, ids[0].text, v.text)
		}
		ids[i] = v
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return nil, err
	}
	if err := s.notShallow(ctx); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []CommitChanges{}, nil
	}
	var names strings.Builder
	for _, id := range ids {
		names.WriteString(id.text + "\n")
	}
	stdin := []byte(names.String())
	if err := s.areCommits(ctx, ids, stdin); err != nil {
		return nil, err
	}
	out, err := s.run(ctx, verbChanges(), Input{Stdin: stdin})
	if err != nil {
		return nil, s.lacking(ctx, "git diff-tree failed", err)
	}
	changes, err := parseChanges(out, ids)
	if err != nil {
		return nil, &Failed{What: "git diff-tree printed what it does not print", Err: err}
	}
	return changes, nil
}

// areCommits is nil when each of ids, full object names, which stdin holds one a line, names a
// commit of the repository by that name, and an ErrBadRev naming the first that does not.
func (s *session) areCommits(ctx context.Context, ids []Value, stdin []byte) error {
	out, err := s.run(ctx, verbTypes(), Input{Stdin: stdin})
	if err != nil {
		return s.lacking(ctx, "git cat-file failed", err)
	}
	for _, id := range ids {
		line, rest, ok := bytes.Cut(out, []byte{'\n'})
		if !ok {
			return &Failed{What: "git cat-file printed what it does not print", Err: fmt.Errorf("no line for %s", id.text)}
		}
		out = rest
		if string(line) != id.text+" commit" {
			return fmt.Errorf("%w: %s names no commit of this repository by that name", errBadRev, id.text)
		}
	}
	if len(out) > 0 {
		return &Failed{What: "git cat-file printed what it does not print", Err: fmt.Errorf("%q past the last name", clip(string(out)))}
	}
	return nil
}

// parseChanges reads what diff-tree --stdin -r -z --raw --always prints for ids, in their order:
// each commit's object name, then for each file a record of a colon, two modes, two object names
// and a status, and a record of its path.
func parseChanges(out []byte, ids []Value) ([]CommitChanges, error) {
	recs, err := records(out)
	if err != nil {
		return nil, err
	}
	changes := []CommitChanges{}
	for len(recs) > 0 {
		if len(changes) == len(ids) {
			return nil, fmt.Errorf("%q past the last commit", clip(string(recs[0])))
		}
		want := ids[len(changes)].text
		if string(recs[0]) != want {
			return nil, fmt.Errorf("%q where the commit %s is", clip(string(recs[0])), want)
		}
		c := CommitChanges{Commit: want, Files: []FileChange{}}
		recs = recs[1:]
		for len(recs) > 0 && bytes.HasPrefix(recs[0], []byte{':'}) {
			if len(recs) < 2 {
				return nil, errors.New("a change has no path")
			}
			f, err := fileChange(string(recs[0]), string(recs[1]), len(want))
			if err != nil {
				return nil, err
			}
			c.Files = append(c.Files, f)
			recs = recs[2:]
		}
		changes = append(changes, c)
	}
	if len(changes) != len(ids) {
		return nil, fmt.Errorf("%d commits of %d", len(changes), len(ids))
	}
	return changes, nil
}

// fileChange reads one file's change: meta, ":<mode> <mode> <object> <object> <status>", and its
// path. A side the file is absent on has the mode 000000 and the object all zeros, and only that
// side.
func fileChange(meta, path string, width int) (FileChange, error) {
	f := strings.Split(strings.TrimPrefix(meta, ":"), " ")
	if len(f) != 5 || len(f[4]) != 1 || !strings.Contains("ADMT", f[4]) {
		return FileChange{}, fmt.Errorf("the change %q", clip(meta))
	}
	c := FileChange{Status: f[4][0], OldMode: f[0], NewMode: f[1], OldObject: f[2], NewObject: f[3], Path: path}
	zero := strings.Repeat("0", width)
	for _, side := range [][2]string{{c.OldMode, c.OldObject}, {c.NewMode, c.NewObject}} {
		if _, err := oidValue(side[1]); err != nil || len(side[1]) != width {
			return FileChange{}, fmt.Errorf("the change %q names an object %q", clip(meta), clip(side[1]))
		}
		switch side[0] {
		case "000000":
			if side[1] != zero {
				return FileChange{}, fmt.Errorf("the change %q has no mode and an object", clip(meta))
			}
		case "100644", "100755", "120000", "160000":
		default:
			return FileChange{}, fmt.Errorf("the change %q has the mode %q", clip(meta), clip(side[0]))
		}
	}
	absent := map[byte][2]bool{'A': {true, false}, 'D': {false, true}, 'M': {}, 'T': {}}[c.Status]
	if (c.OldMode == "000000") != absent[0] || (c.NewMode == "000000") != absent[1] {
		return FileChange{}, fmt.Errorf("the change %q has the status %c and modes that do not match it", clip(meta), c.Status)
	}
	if err := checkTreePath(path); err != nil {
		return FileChange{}, err
	}
	return c, nil
}
