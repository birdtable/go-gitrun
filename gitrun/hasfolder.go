package gitrun

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// HasFolder answers, for each of folders, whether rev's tree holds a folder at that path, read from
// the tree's top whatever the root; a blob, a link, a submodule and no entry are false. The calling
// app gives the root, rev and folders, and configures nothing else; a partial clone is refused. A
// name matches byte for byte, as git's tree does: on a checkout that folds case or Unicode form, a
// folder under another spelling reads false, so a caller that refuses on any spelling asks for each.
// A folder checkTreePath refuses is an ErrBadPath, and no folder an empty map, before anything runs.
//
// The answer is one run of cat-file --batch-check, with no listing of the tree: the folders reach
// git on its stdin, never its argv, each as <rev>:<folder>/, whose last slash git resolves only to an
// entry of a folder's mode, and which it never reads as a revision of another form. A first line,
// <rev>^{tree}, tells a rev that names no tree, a *Missing, from a folder that is not there.
//
// A repository that names a promisor remote is a *NotReady, Promisor, and no folder is read: a
// partial clone may lack a folder's tree, which git answers as no folder. On git 2.44 or later that
// configuration is read once per root on a Git, an answer of none kept for its last 64 roots, so a
// promisor remote named later goes unseen there; on an older git, Ready reads it at every call.
func (g *Git) HasFolder(ctx context.Context, root, revision string, folders ...string) (map[string]bool, error) {
	r, err := rev(revision)
	if err != nil {
		return nil, err
	}
	for _, f := range folders {
		if err := checkTreePath(f); err != nil {
			return nil, fmt.Errorf("%w: %w", errBadPath, err)
		}
	}
	if len(folders) == 0 {
		return map[string]bool{}, nil
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return nil, err
	}
	if err := s.whole(ctx); err != nil {
		return nil, err
	}
	var in strings.Builder
	in.WriteString(r.text + "^{tree}\n")
	for _, f := range folders {
		in.WriteString(r.text + ":" + f + "/\n")
	}
	out, err := s.run(ctx, verbTypes(), keptFolders(r, Input{Stdin: []byte(in.String())}))
	if err != nil {
		return nil, s.lacking(ctx, "git cat-file failed", err)
	}
	return s.folders(ctx, r, folders, out)
}

// whole is nil when the session's repository names no promisor remote, and a *NotReady, Promisor,
// when it names one. On a git before 2.44 Ready has read that already and refused such a repository;
// on a later one it is read here, once per root on a Git, and only an answer of none is kept.
func (s *session) whole(ctx context.Context) error {
	if !s.noLazy {
		return nil
	}
	if _, ok := s.g.whole.get(s.dir); ok {
		return nil
	}
	read := verbPromisor()
	read.Bare = s.bare
	keys, err := configKeys(s.g.own(ctx, s.path, s.dir, read))
	if err != nil {
		return answer("git config failed", err)
	}
	if len(keys) > 0 {
		return &NotReady{Reason: Promisor}
	}
	s.g.whole.put(s.dir, struct{}{})
	return nil
}

// folders reads what cat-file --batch-check=%(objectname) %(objecttype) printed for HasFolder's
// lines: first the tree r names, then each of folders, in order. A line is an object name and its
// type, or the line given and "missing", or "ambiguous" for a short name that names more than one.
func (s *session) folders(ctx context.Context, r Value, folders []string, out []byte) (map[string]bool, error) {
	odd := func(err error) error { return &Failed{What: "git cat-file printed what it does not print", Err: err} }
	next := func(given string) (string, error) {
		line, rest, ok := bytes.Cut(out, []byte{'\n'})
		if !ok {
			return "", odd(fmt.Errorf("no line for %q", clip(given)))
		}
		out = rest
		return string(line), nil
	}
	top := r.text + "^{tree}"
	line, err := next(top)
	if err != nil {
		return nil, err
	}
	if line == top+" missing" || line == top+" ambiguous" {
		if err := s.notShallow(ctx); err != nil {
			return nil, err
		}
		return nil, &Missing{Rev: r.text}
	}
	if err := isTree(line); err != nil {
		return nil, odd(err)
	}
	has := make(map[string]bool, len(folders))
	for _, f := range folders {
		given := r.text + ":" + f + "/"
		line, err := next(given)
		if err != nil {
			return nil, err
		}
		if line == given+" missing" {
			has[f] = false
			continue
		}
		if err := isTree(line); err != nil {
			return nil, odd(err)
		}
		has[f] = true
	}
	if len(out) > 0 {
		return nil, odd(fmt.Errorf("%q past the last name", clip(string(out))))
	}
	return has, nil
}

// isTree is nil for a line of an object name and the type tree.
func isTree(line string) error {
	id, kind, ok := strings.Cut(line, " ")
	if !ok {
		return fmt.Errorf("%q is no object name and type", clip(line))
	}
	if kind != "tree" {
		return fmt.Errorf("type %q where a tree's was asked for", clip(kind))
	}
	_, err := oidValue(id)
	return err
}
