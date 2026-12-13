package gitrun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// maxMessage is the most CommitTree takes as a commit's message.
const maxMessage = 64 << 10

// WriteTree answers the full name of the tree git write-tree writes from an index: the
// repository's own for index "", or the file index names, given to git as GIT_INDEX_FILE. root is
// the top of its work tree; a root below it is a *NotReady, BelowTop.
//
// A given index is an absolute, clean path of a regular file, not itself a link, whose folder,
// read through its links, is in the repository's own git dir (a linked work tree's own, not the
// common one) or below os.TempDir(), each read through its links too; one below os.TempDir() is
// not in the repository's work tree nor in a folder named .git. Anything else is an ErrValue, and
// write-tree never starts. A folder of os.MkdirTemp's is the place for one: git writes the index
// back through a lock file it opens exclusively and a rename, so no link put in a shared temporary
// folder after the check redirects the write.
//
// write-tree writes the index's cache tree back, which fires post-index-change, so it runs as
// gitrun's own Writes verb with an empty hooks folder and the hook read. As every index write, it
// is a *NotReady, FilterConfig, when the repository's own configuration defines a clean, smudge
// or process filter, and write-tree never starts (Run says why). An index with an
// unmerged path, one naming an object the repository lacks, or a file git does not read as an
// index, is git's exit 128, a *Failed that says so.
func (g *Git) WriteTree(ctx context.Context, root, index string) (string, error) {
	if index != "" {
		if err := regularIndex(index); err != nil {
			return "", err
		}
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return "", err
	}
	if err := s.onTop(ctx); err != nil {
		return "", err
	}
	var in Input
	if index != "" {
		if err := s.indexPlace(ctx, root, index); err != nil {
			return "", err
		}
		if in.Index, err = Path().Value(index); err != nil {
			return "", fmt.Errorf("%w: %w", errValue, err)
		}
	}
	out, err := s.withHooks(ctx, verbWriteTree(index != ""), in)
	if ex, ok := errors.AsType[*Exited](err); ok && ex.Code == 128 {
		return "", &Failed{What: "git write-tree failed: the index holds an unmerged path, names an object the repository lacks or is not one git reads", Err: err}
	}
	if err != nil {
		return "", answer("git write-tree failed", err)
	}
	id, err := parseOIDLine(out)
	if err != nil {
		return "", &Failed{What: "git write-tree printed what it does not print", Err: err}
	}
	return id.text, nil
}

// regularIndex is nil for an absolute, clean path of a regular file that is not itself a link,
// and an ErrValue for any other.
func regularIndex(index string) error {
	if err := checkPath(index); err != nil {
		return fmt.Errorf("%w: the index: %w", errValue, err)
	}
	fi, err := os.Lstat(index)
	if err != nil {
		return fmt.Errorf("%w: the index: %w", errValue, err)
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: the index %q is not a regular file: %v", errValue, clip(index), fi.Mode().Type())
	}
	return nil
}

// indexPlace is nil when index's folder, read through its links, is in the repository's own git
// dir, or below os.TempDir() and neither in the work tree at root nor in a folder named .git, each
// of them read through its links; an ErrValue otherwise.
func (s *session) indexPlace(ctx context.Context, root, index string) error {
	out, err := s.run(ctx, verbGitDir(), Input{})
	if err != nil {
		return answer("git rev-parse --absolute-git-dir failed", err)
	}
	dir, ok := strings.CutSuffix(string(out), "\n")
	if err := checkPath(filepath.FromSlash(dir)); !ok || err != nil {
		return &Failed{What: "git rev-parse printed what it does not print", Err: fmt.Errorf("%q", clip(string(out)))}
	}
	resolved := func(p string) (string, error) {
		r, err := filepath.EvalSymlinks(p)
		if err != nil {
			return "", fmt.Errorf("%w: the index's place: %w", errValue, err)
		}
		return r, nil
	}
	folder, err := resolved(filepath.Dir(index))
	if err != nil {
		return err
	}
	at := filepath.Join(folder, filepath.Base(index))
	gitDir, err := resolved(filepath.FromSlash(dir))
	if err != nil {
		return err
	}
	if holds(gitDir, at) {
		return nil
	}
	tmp, err := resolved(os.TempDir())
	if err != nil {
		return err
	}
	top, err := resolved(root)
	if err != nil {
		return err
	}
	if holds(tmp, folder) && !holds(top, at) && !inGitFolder(tmp, folder) {
		return nil
	}
	return fmt.Errorf("%w: the index %q is neither in the repository's own git dir nor below the temporary folder, out of the work tree and any .git folder", errValue, clip(index))
}

// inGitFolder is whether folder, below tmp, is or is in a folder named .git in any case.
func inGitFolder(tmp, folder string) bool {
	rel, err := filepath.Rel(tmp, folder)
	if err != nil {
		return true
	}
	for part := range strings.SplitSeq(rel, string(os.PathSeparator)) {
		if strings.EqualFold(part, ".git") {
			return true
		}
	}
	return false
}

// CommitTree answers the full name of a commit git commit-tree writes of tree, with parent its one
// parent, or none for parent "", and message, given on stdin, its message. tree is a revision
// peeled with ^{tree} and parent one peeled with ^{commit}, each resolved before the commit is
// made: one that names none is a *Missing. The author and committer are gitrun <gitrun@invalid>,
// whatever the repository's user.*, author.* and committer.* say, and no GIT_AUTHOR_ or
// GIT_COMMITTER_ variable of the process reaches git; the commit is unsigned, whatever
// commit.gpgSign and gpg.program say. It moves no ref.
//
// A tree or parent that starts with -, and a message past 64 KiB or holding a NUL, are an
// ErrValue and start nothing. commit-tree fires no hook, so it runs as gitrun's own Writes verb
// with an empty hooks folder and no hook read.
func (g *Git) CommitTree(ctx context.Context, root, tree, parent, message string) (string, error) {
	return g.commitTree(ctx, root, tree, parent, message, nil)
}

// CommitTreeAs is CommitTree with who its author and committer, both, in place of gitrun
// <gitrun@invalid>. A zero who is the repository's user.name and user.email, from any scope of its
// configuration, and the account's under WithHome, as Who reads them: neither set, or one half set
// empty, is a *NotReady, NoIdentity, naming what is missing, and never gitrun <gitrun@invalid>. As
// CommitTree's, no GIT_AUTHOR_ or GIT_COMMITTER_ variable of the process reaches git, and the
// repository's author.* and committer.* yield to who.
//
// A who with one half empty, or a half holding <, >, a newline or a NUL, is an ErrValue and starts
// nothing; so is one read from the configuration that holds < or >. The rest is CommitTree's.
func (g *Git) CommitTreeAs(ctx context.Context, root, tree, parent, message string, who Identity) (string, error) {
	return g.commitTree(ctx, root, tree, parent, message, &who)
}

// commitTree is CommitTree's, with who, when not nil, CommitTreeAs's.
func (g *Git) commitTree(ctx context.Context, root, tree, parent, message string, who *Identity) (string, error) {
	rt, rp, err := commitArgs(tree, parent, message, who)
	if err != nil {
		return "", err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return "", err
	}
	t, err := s.resolveAs(ctx, rt, treeOf())
	if err != nil {
		return "", err
	}
	vals := []Value{t}
	if parent != "" {
		p, err := s.resolve(ctx, rp)
		if err != nil {
			return "", err
		}
		vals = []Value{p, t}
	}
	in := Input{Stdin: []byte(message)}
	if who != nil {
		if in.who, err = s.as(ctx, *who); err != nil {
			return "", err
		}
	}
	out, err := s.withHooks(ctx, verbCommitTree(parent != ""), in, vals...)
	if err != nil {
		return "", s.lacking(ctx, "git commit-tree failed", err)
	}
	id, err := parseOIDLine(out)
	if err != nil {
		return "", &Failed{What: "git commit-tree printed what it does not print", Err: err}
	}
	return id.text, nil
}

// commitArgs is commitTree's tree and parent as revisions, rp the zero Value for no parent, once
// each of tree, parent, message and who has passed its check; a check that fails starts nothing.
func commitArgs(tree, parent, message string, who *Identity) (rt, rp Value, err error) {
	if err := dashed(tree, parent); err != nil {
		return rt, rp, err
	}
	if err := checkMessage(message); err != nil {
		return rt, rp, err
	}
	if rt, err = rev(tree); err != nil {
		return rt, rp, err
	}
	if parent != "" {
		if rp, err = rev(parent); err != nil {
			return rt, rp, err
		}
	}
	if who != nil {
		err = checkGiven(*who)
	}
	return rt, rp, err
}

// checkMessage is nil for a message of at most maxMessage bytes that holds no NUL, an ErrValue
// otherwise.
func checkMessage(message string) error {
	if len(message) > maxMessage || strings.IndexByte(message, 0) >= 0 {
		return fmt.Errorf("%w: a message is at most %d bytes and holds no NUL", errValue, maxMessage)
	}
	return nil
}
