package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The typed readers of diff-tree, blame, worktree list and the remotes' urls. Each runs one of
// gitrun's closed verbs, without Writes, and no caller's Verb runs their subcommand's read.

// Line is one line of a file as blame answers it: the commit that last changed it, and where.
type Line struct {
	// Commit is the object name of the commit that last changed the line.
	Commit string
	// Path is the file's path in that commit, a path Entry's Path is: the file's own, or the one
	// it had before a rename blame followed.
	Path string
	// Orig is the line's number, from 1, in the file in Commit; Final its number in the file read.
	Orig, Final int
	// Text is the line's bytes as stored, with no newline.
	Text string
}

// Worktree is one work tree of a repository, as worktree list answers it.
type Worktree struct {
	// Path is the work tree's absolute, clean path on this system.
	Path string
	// Head is the object name of the commit checked out, all zeros for a branch with none yet, and
	// "" for a bare repository.
	Head string
	// Branch is the ref checked out, as refs/heads/<name>, or "" when none is.
	Branch string
	// Bare is the main work tree of a bare repository, which has no files.
	Bare bool
	// Detached is a work tree whose HEAD names a commit and no branch.
	Detached bool
	// Locked is a work tree that worktree prune leaves; the reason is not answered.
	Locked bool
	// Prunable is a work tree worktree prune would remove; the reason is not answered.
	Prunable bool
}

// dashed is an ErrValue when any of texts starts with -, which a reader refuses before it starts
// anything, as git could read it as an option.
func dashed(texts ...string) error {
	for _, t := range texts {
		if strings.HasPrefix(t, "-") {
			return fmt.Errorf("%w: %q starts with -", errValue, clip(t))
		}
	}
	return nil
}

// Changed answers the paths that differ between the merge base of base and head and head, as
// git diff --name-only base...head names them, sorted: each path every folder down, a rename as
// the path it left and the path it took, a submodule as its own path. diff-tree prints no content,
// so no diff or textconv program the repository names runs. A base or head that starts with - is
// an ErrValue and starts nothing; one Rev refuses otherwise is an ErrBadRev; one that names no
// commit is a *Missing; no merge base, or more than one, is a *NoBase; in a shallow clone, a
// *NotReady. None is an empty list.
func (g *Git) Changed(ctx context.Context, root, base, head string) ([]string, error) {
	if err := dashed(base, head); err != nil {
		return nil, err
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
	if err := s.notShallow(ctx); err != nil {
		return nil, err
	}
	cb, err := s.resolve(ctx, rb)
	if err != nil {
		return nil, err
	}
	ch, err := s.resolve(ctx, rh)
	if err != nil {
		return nil, err
	}
	from, err := s.base(ctx, base, head, cb, ch)
	if err != nil {
		return nil, err
	}
	out, err := s.run(ctx, verbChanged(), Input{}, from, ch)
	if err != nil {
		return nil, s.lacking(ctx, "git diff-tree failed", err)
	}
	paths, err := parseChanged(out)
	if err != nil {
		return nil, &Failed{What: "git diff-tree printed what it does not print", Err: err}
	}
	return paths, nil
}

// parseChanged reads NUL-ended paths of a tree, each once, and answers them sorted.
func parseChanged(out []byte) ([]string, error) {
	recs, err := records(out)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(recs))
	for _, r := range recs {
		if err := checkTreePath(string(r)); err != nil {
			return nil, err
		}
		paths = append(paths, string(r))
	}
	slices.Sort(paths)
	for i := 1; i < len(paths); i++ {
		if paths[i] == paths[i-1] {
			return nil, fmt.Errorf("%q is printed twice", clip(paths[i]))
		}
	}
	return paths, nil
}

// Blame answers each line of the regular file at path, a path of a tree, in the commit rev names,
// with the commit that last changed it, as git blame --line-porcelain rev -- path names them, in
// the file's order. The file is read as stored: no textconv program the repository's attributes
// name runs, and blame.ignoreRevsFile is not read. A rev or path that starts with - is an ErrValue
// and starts nothing; a rev Rev refuses otherwise is an ErrBadRev, a path Entry's Path would not
// be an ErrBadPath. A path the tree lacks, a link and a submodule are a *fs.PathError matching
// fs.ErrNotExist; a file past 4 MiB, or a blame that prints past 4 MiB, a *Failed matching
// ErrPastCap; a root below the top of its work tree a *NotReady, BelowTop. An empty file is an
// empty list.
func (g *Git) Blame(ctx context.Context, root, revision, path string) ([]Line, error) {
	if err := dashed(revision, path); err != nil {
		return nil, err
	}
	r, err := rev(revision)
	if err != nil {
		return nil, err
	}
	if err := checkTreePath(path); err != nil {
		return nil, fmt.Errorf("%w: %w", errBadPath, err)
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return nil, err
	}
	if err := s.onTop(ctx); err != nil {
		return nil, err
	}
	c, err := s.resolve(ctx, r)
	if err != nil {
		return nil, err
	}
	files, err := s.tree(ctx, c)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(files, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	if _, err := pick(files, []string{path}); err != nil {
		return nil, err
	}
	p, err := treePath().Value(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errBadPath, err)
	}
	out, err := s.run(ctx, verbBlame(), Input{}, c, p)
	if err != nil {
		return nil, s.lacking(ctx, "git blame failed", err)
	}
	lines, err := parseBlame(out)
	if err != nil {
		return nil, &Failed{What: "git blame printed what it does not print", Err: err}
	}
	return lines, nil
}

// parseBlame reads what blame --line-porcelain prints: for each line, a header line of its
// commit's object name, its number in that commit and in the file, and for the first of a group
// how many follow; header lines of a key, a space and a value; and the line's text after a tab.
// The file's numbers run from 1 with no gap, every object name is of one length, and each line
// has its filename, C-quoted when git quotes it.
func parseBlame(out []byte) ([]Line, error) {
	lines := []Line{}
	width := 0
	for len(out) > 0 {
		head, rest, ok := bytes.Cut(out, []byte{'\n'})
		if !ok {
			return nil, errors.New("a header is not ended by a newline")
		}
		l, err := blameHeader(string(head), &width)
		if err != nil {
			return nil, err
		}
		if l.Final != len(lines)+1 {
			return nil, fmt.Errorf("line %d comes after line %d", l.Final, len(lines))
		}
		if out, err = blameLine(rest, &l); err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, nil
}

// blameHeader reads the header line of one line of blame's: its commit, of the width of the
// first, and its numbers.
func blameHeader(head string, width *int) (Line, error) {
	fields := strings.Split(head, " ")
	if len(fields) != 3 && len(fields) != 4 {
		return Line{}, fmt.Errorf("%q is no blame header", clip(head))
	}
	l := Line{Commit: fields[0]}
	if err := sameWidth(l.Commit, width); err != nil {
		return Line{}, err
	}
	var err error
	if l.Orig, err = lineNumber(fields[1]); err != nil {
		return Line{}, err
	}
	if l.Final, err = lineNumber(fields[2]); err != nil {
		return Line{}, err
	}
	if len(fields) == 4 {
		if _, err := lineNumber(fields[3]); err != nil {
			return Line{}, err
		}
	}
	return l, nil
}

// blameLine reads the header lines after l's first up to its text, which ends them, into l: its
// filename, once, and no other key. It is what follows the text.
func blameLine(rest []byte, l *Line) ([]byte, error) {
	named := false
	for {
		line, after, ok := bytes.Cut(rest, []byte{'\n'})
		if !ok {
			return nil, fmt.Errorf("line %d is not ended by a newline", l.Final)
		}
		rest = after
		if text, ok := bytes.CutPrefix(line, []byte{'\t'}); ok {
			l.Text = string(text)
			break
		}
		key, value, _ := bytes.Cut(line, []byte{' '})
		if string(key) != "filename" {
			continue
		}
		if named {
			return nil, fmt.Errorf("line %d has two filenames", l.Final)
		}
		p, err := unquoteC(string(value))
		if err != nil {
			return nil, err
		}
		if err := checkTreePath(p); err != nil {
			return nil, err
		}
		l.Path, named = p, true
	}
	if !named {
		return nil, fmt.Errorf("line %d has no filename", l.Final)
	}
	return rest, nil
}

// lineNumber reads a line number of blame's: decimal digits from 1, no sign, no leading zero.
func lineNumber(s string) (int, error) {
	n, err := parseSize(s)
	if err != nil || n < 1 || n > 1<<31-1 {
		return 0, fmt.Errorf("%q is no line number", clip(s))
	}
	return int(n), nil
}

// unquoteC is a name as git prints it in its C quoting, a name it did not quote as it is.
func unquoteC(s string) (string, error) {
	if !strings.HasPrefix(s, `"`) {
		return s, nil
	}
	u, err := strconv.Unquote(s)
	if err != nil {
		return "", fmt.Errorf("%q is no quoted name: %w", clip(s), err)
	}
	return u, nil
}

// Worktrees answers the repository's work trees, the main one first, as git worktree list
// --porcelain names them. A record git prints that this reader does not know is a *Failed, as is
// a path that is not absolute and clean, an object name of another length than the first, or a
// branch that is not UTF-8 or holds a control character.
func (g *Git) Worktrees(ctx context.Context, root string) ([]Worktree, error) {
	s, err := g.open(ctx, root, false)
	if err != nil {
		return nil, err
	}
	out, err := s.run(ctx, verbWorktrees(), Input{})
	if err != nil {
		return nil, answer("git worktree list failed", err)
	}
	trees, err := parseWorktrees(out)
	if err != nil {
		return nil, &Failed{What: "git worktree list printed what it does not print", Err: err}
	}
	return trees, nil
}

// parseWorktrees reads what worktree list --porcelain -z prints: for each work tree, a field
// "worktree <path>", then fields of a key and a value or a key alone, each NUL-ended, and an empty
// field to end it.
func parseWorktrees(out []byte) ([]Worktree, error) {
	trees := []Worktree{}
	width := 0
	var w *Worktree
	for len(out) > 0 {
		field, rest, ok := bytes.Cut(out, []byte{0})
		if !ok {
			return nil, errors.New("a field is not ended by NUL")
		}
		out = rest
		key, value, hasValue := strings.Cut(string(field), " ")
		switch {
		case w == nil && key == "worktree" && hasValue:
			p := filepath.FromSlash(value)
			if err := checkPath(p); err != nil {
				return nil, err
			}
			trees = append(trees, Worktree{Path: p})
			w = &trees[len(trees)-1]
		case w == nil:
			return nil, fmt.Errorf("%q does not start a work tree", clip(string(field)))
		case len(field) == 0:
			w = nil
		default:
			if err := worktreeField(w, key, value, hasValue, &width); err != nil {
				return nil, err
			}
		}
	}
	if w != nil {
		return nil, errors.New("the last work tree is not ended by an empty field")
	}
	return trees, nil
}

// worktreeField reads one field of a work tree's record after its path into w: a field git prints
// and no other.
func worktreeField(w *Worktree, key, value string, hasValue bool, width *int) error {
	switch {
	case key == "HEAD" && hasValue:
		if err := sameWidth(value, width); err != nil {
			return err
		}
		w.Head = value
	case key == "branch" && hasValue:
		if !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl) {
			return fmt.Errorf("the branch %q is not UTF-8 or holds a control character", clip(value))
		}
		w.Branch = value
	case key == "bare" && !hasValue:
		w.Bare = true
	case key == "detached" && !hasValue:
		w.Detached = true
	case key == "locked":
		w.Locked = true
	case key == "prunable":
		w.Prunable = true
	default:
		field := key
		if hasValue {
			field += " " + value
		}
		return fmt.Errorf("%q is no field of a work tree", clip(field))
	}
	return nil
}

// RemoteURL answers the url of the remote name, as the first remote.<name>.url of the
// repository's configuration sets it, with no user name or password and its control characters
// and escape sequences taken out. It is git remote get-url's answer but for url.<base>.insteadOf,
// which it does not apply, and a remote named only in .git/remotes or .git/branches, which it does
// not read. A name that is empty or starts with - is an ErrValue and starts nothing; a remote with
// no url is a *fs.PathError matching fs.ErrNotExist. No name enters git's argv.
func (g *Git) RemoteURL(ctx context.Context, root, name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("%w: no remote's name", errValue)
	}
	if err := dashed(name); err != nil {
		return "", err
	}
	s, err := g.open(ctx, root, false)
	if err != nil {
		return "", err
	}
	out, err := s.run(ctx, verbRemoteURLs(), Input{})
	missing := &fs.PathError{Op: "remote url", Path: name, Err: fs.ErrNotExist}
	if silent(err) {
		return "", missing
	}
	if err != nil {
		return "", answer("git config could not be read", err)
	}
	url, found, err := parseRemoteURL(out, name)
	switch {
	case err != nil:
		return "", &Failed{What: "git config printed what it does not print", Err: err}
	case !found:
		return "", missing
	}
	return url, nil
}

// parseRemoteURL reads NUL-ended entries of a key, a newline and a value, each key a remote's url,
// and answers the first value of remote.<name>.url, told as Programs tells a url. A key with no
// value sets no url.
func parseRemoteURL(out []byte, name string) (string, bool, error) {
	recs, err := records(out)
	if err != nil {
		return "", false, err
	}
	for _, r := range recs {
		key, value, ok := bytes.Cut(r, []byte{'\n'})
		if !strings.HasPrefix(string(key), "remote.") || !strings.HasSuffix(string(key), ".url") {
			return "", false, fmt.Errorf("a key that was not asked for: %q", clip(string(key)))
		}
		if !ok || string(key) != "remote."+name+".url" {
			continue
		}
		if !utf8.Valid(value) {
			return "", false, fmt.Errorf("the url of %q is not UTF-8", clip(name))
		}
		return clean(noUserinfo(string(value))), true, nil
	}
	return "", false, nil
}
