package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// writesIndex is whether v, a Writes verb, writes an index: update-index, read-tree, write-tree,
// merge, and worktree add, which writes the new work tree's. Snapshot's stash create and
// WorkDiffers' diff write one too, and read the filters themselves before they start. git reads
// each racily clean entry's file again when it writes an index, through the filter an attribute
// names, so each of them can run a filter whatever its words are.
func writesIndex(v Verb) bool {
	i, _ := configPairs(v.Args, len(v.Transports) > 0)
	if i >= len(v.Args) {
		return false
	}
	switch v.Args[i].word {
	case "update-index", "read-tree", "write-tree", "merge":
		return true
	}
	return addsWorktree(v)
}

// addsWorktree is whether v is worktree add, whose checkout runs in a git of its own under the new
// work tree's git dir and on the branch it checks out, not the git dir and branch a read before it
// runs under.
func addsWorktree(v Verb) bool {
	i, _ := configPairs(v.Args, len(v.Transports) > 0)
	return i+1 < len(v.Args) && v.Args[i].word == "worktree" && v.Args[i+1] == Word("add")
}

// removesWorktree is whether v is a caller's worktree remove -- <Path> (form), which git never
// forces, so its clean check runs status in the tree: a git of its own, under the tree's git dir,
// which reads the racily clean entries' files through their filter and reads the tree's own
// configuration, its config.worktree where extensions.worktreeConfig is on. gitrun's own
// RemoveWorktree is forced, and runs no status.
func removesWorktree(v Verb) bool {
	i, _ := configPairs(v.Args, len(v.Transports) > 0)
	return !v.own && i+1 < len(v.Args) && v.Args[i].word == "worktree" && v.Args[i+1] == Word("remove")
}

// treeFiltersOff is filtersOff at tree, the folder a caller's worktree remove names, as the status
// git's clean check runs there reads it: with GIT_DIR at the tree's .git and GIT_WORK_TREE at the
// tree, as git starts that status, so the read finds no git dir by discovery and so passes no
// ownership check that git's status, given GIT_DIR, never makes. It reads the tree's worktree
// scope, its config.worktree, and judges its conditional includes for that git dir and branch. A
// read that lists no local scope read no repository's configuration, and is a *NotReady,
// NoRepository. Where the same read's last core.ignoreCase is true, the tree's file system is
// probed (caseApart), and one that keeps case apart is a *NotReady, IgnoreCase: git's status there
// takes a file whose name differs from a tracked one's only in case as tracked. A tree that is no
// folder, or holds no .git, is not read: git runs no status there. What is written between this
// read and the verb is not held.
func (g *Git) treeFiltersOff(ctx context.Context, path, tree string, v Verb, in Input) error {
	at, child, ok := treeRun(tree, v, in)
	if !ok {
		return nil
	}
	out, err := g.filtersOff(ctx, path, tree, at, child, true)
	if err != nil || !ignoresCase(out) {
		return err
	}
	return caseApart(tree)
}

// ignoresCase is whether the last core.ignoreCase in out, config --list --show-scope -z's output
// that parsePrograms read, is true, as git reads the key: the last value of any scope holds, a key
// with no value is true, and a value that is not false, no, off, 0 or empty is taken as true, as
// git would take it or refuse to run at all.
func ignoresCase(out []byte) bool {
	on := false
	for len(out) > 0 {
		_, rest, _ := bytes.Cut(out, []byte{0})
		entry, rest, _ := bytes.Cut(rest, []byte{0})
		out = rest
		key, value, valued := bytes.Cut(entry, []byte{'\n'})
		if !strings.EqualFold(string(key), "core.ignorecase") {
			continue
		}
		v := strings.ToLower(strings.TrimSpace(string(value)))
		n, err := strconv.ParseInt(v, 0, 64)
		on = !valued || !slices.Contains([]string{"false", "no", "off", ""}, v) && (err != nil || n != 0)
	}
	return on
}

// caseApart is nil where the file system at tree folds case, so core.ignoreCase=true is the value
// git sets there itself, and a *NotReady, IgnoreCase, where it keeps case apart: a file written in
// tree under a lower-case name of gitrun's that Lstat does not find under its upper-case name. A
// probe that cannot be written, Lstat-ed or taken out again is a *Failed, and the remove never
// starts.
func caseApart(tree string) error {
	f, err := os.CreateTemp(tree, ".gitrun-case-")
	if err != nil {
		return &Failed{What: "the tree's file system could not be probed for case", Err: err}
	}
	name := f.Name()
	_, statErr := os.Lstat(filepath.Join(tree, strings.ToUpper(filepath.Base(name))))
	if err := errors.Join(f.Close(), os.Remove(name)); err != nil {
		return &Failed{What: "the tree's case probe could not be taken out", Err: err}
	}
	switch {
	case statErr == nil:
		return nil
	case errors.Is(statErr, fs.ErrNotExist):
		return &NotReady{Reason: IgnoreCase}
	}
	return &Failed{What: "the tree's file system could not be probed for case", Err: statErr}
}

// treeRun is v and in as a read at tree runs: not Bare, with GIT_DIR at the tree's .git and
// GIT_WORK_TREE at the tree, as git's clean check starts its status there. ok is false for a tree
// that is no folder or holds no .git, where git runs no status.
func treeRun(tree string, v Verb, in Input) (at Verb, child Input, ok bool) {
	if fi, err := os.Stat(tree); err != nil || !fi.IsDir() {
		return Verb{}, Input{}, false
	}
	dotGit := filepath.Join(tree, ".git")
	if _, err := os.Lstat(dotGit); err != nil {
		return Verb{}, Input{}, false
	}
	at, child = v, in
	at.Bare = false
	child.Env = append(slices.Clone(in.Env), "GIT_DIR="+dotGit, "GIT_WORK_TREE="+tree)
	return at, child, true
}

// treeBits is nil when no entry of the index at tree, the folder a caller's worktree remove names,
// hides a change from git's clean check; otherwise a *NotReady, HiddenEntry, Found the first such
// entry's path. git's status skips the file of an entry marked assume-unchanged, which
// core.ignoreStat=true marks every entry when a tree is added, and of an entry marked
// skip-worktree, so a change to it is no change to the check, and the tree is removed with it. It
// reads ls-files -v -z run as treeRun runs it: an entry whose tag is lower case (assume-unchanged)
// is one; an S entry (skip-worktree) is one when its file is in the tree, and not when it is
// absent, as a sparse checkout leaves it, with nothing to lose; a file Lstat cannot tell is there
// or not is taken as there. A listing past maxListing is ErrPastCap, so a tree with that much in
// its index is refused every caller's remove. A tree treeRun does not read is not read. What is written between this read and the verb is not held.
func (g *Git) treeBits(ctx context.Context, path, tree string, v Verb, in Input) error {
	at, child, ok := treeRun(tree, v, in)
	if !ok {
		return nil
	}
	read := verbIndexBits()
	read.Bare, read.NoAccount, read.NoHome = at.Bare, at.NoAccount, at.NoHome
	rest, err := fill(read, nil)
	if err != nil {
		return err
	}
	out, err := g.start(ctx, path, tree, read, Input{Home: child.Home, Env: child.Env}, argv(read, Input{}, rest, false))
	if err != nil {
		return answer("git ls-files -v could not read the tree's index", err)
	}
	found, err := hiddenEntry(out, func(p string) bool {
		_, err := os.Lstat(filepath.Join(tree, filepath.FromSlash(p)))
		return !errors.Is(err, fs.ErrNotExist)
	})
	if err != nil {
		return &Failed{What: "git ls-files -v printed what it does not print", Err: err}
	}
	if found != "" {
		return &NotReady{Reason: HiddenEntry, Found: found}
	}
	return nil
}

// verbIndexBits is git ls-files -v listing the index's entries, each with its tag, NUL-ended:
// ls-files without --modified, on the read list, reading no file of the tree. Objects, since with a
// sparse index ls-files reads a tree to list each entry.
func verbIndexBits() Verb {
	return Verb{Name: "index-bits", Args: words("ls-files", "-v", "-z"), Max: maxListing, Objects: true}
}

// hiddenEntry is the path of the first entry in out, what ls-files -v -z prints, whose tag is a
// lower-case letter, or is S with present(path) true; "" when there is none. Each entry is a tag
// letter, a space and a path, ended by NUL; anything else is an error.
func hiddenEntry(out []byte, present func(string) bool) (string, error) {
	for len(out) > 0 {
		end := bytes.IndexByte(out, 0)
		if end < 0 {
			return "", fmt.Errorf("an entry not ended by NUL: %q", clip(string(out)))
		}
		entry := out[:end]
		out = out[end+1:]
		if len(entry) < 3 || entry[1] != ' ' || !isASCIILetter(entry[0]) {
			return "", fmt.Errorf("%q is no tag and path", clip(string(entry)))
		}
		p := string(entry[2:])
		switch tag := entry[0]; {
		case tag >= 'a' && tag <= 'z':
			return p, nil
		case tag == 'S' && present(p):
			return p, nil
		}
	}
	return "", nil
}

// isASCIILetter is whether b is an ASCII letter.
func isASCIILetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// filtersOff is nil when the repository's own configuration (local or worktree scope), read
// every time as v's run reads it (its Bare, home and account), defines no clean, smudge or process
// filter, the read Programs runs, and, where local is true, lists the local scope (a *NotReady,
// NoRepository, where it does not); otherwise a *NotReady, FilterConfig, Found the key, as for
// Status. For worktree add, an include.path or includeIf.<condition>.path of those scopes is one
// too: its checkout reads the configuration under another git dir and branch than this read, so a
// conditional include this read does not follow can name a filter or a hook there. Nothing read
// reaches argv. The run's system scope is empty (GIT_CONFIG_NOSYSTEM), its command scope is
// gitrun's own pins, and its global scope is the account's only under WithHome, whose filter runs
// as git runs it, as for Status. It answers the listing it read where it refuses nothing. What is
// written between this read and the verb is not held.
func (g *Git) filtersOff(ctx context.Context, path, dir string, v Verb, in Input, local bool) ([]byte, error) {
	read := verbPrograms()
	read.Bare, read.NoAccount, read.NoHome = v.Bare, v.NoAccount, v.NoHome
	rest, err := fill(read, nil)
	if err != nil {
		return nil, err
	}
	out, err := g.start(ctx, path, dir, read, Input{Home: in.Home, Env: in.Env}, argv(read, Input{}, rest, false))
	if err != nil {
		return nil, answer("git config could not be read", err)
	}
	set, listed, err := parsePrograms(out)
	if err != nil {
		return nil, &Failed{What: "git config printed what it does not print", Err: err}
	}
	if local && !listed {
		return nil, &NotReady{Reason: NoRepository}
	}
	if err := defined(set, true, filterRows()...); err != nil {
		return nil, err
	}
	if k := includeKey(out); k != "" && addsWorktree(v) {
		return nil, &NotReady{Reason: FilterConfig, Found: k}
	}
	return out, nil
}

// filterRows is the key table's rows of a filter a repository can define.
func filterRows() []string {
	return []string{"filter.<driver>.clean", "filter.<driver>.smudge", "filter.<driver>.process"}
}

// includeKey is the first include.path or includeif.<condition>.path key of the local or worktree
// scope in out, config --list --show-scope -z's output that parsePrograms read, cleaned as
// Programs cleans a key; "" when there is none.
func includeKey(out []byte) string {
	for len(out) > 0 {
		scope, rest, _ := bytes.Cut(out, []byte{0})
		entry, rest, _ := bytes.Cut(rest, []byte{0})
		out = rest
		key, _, _ := bytes.Cut(entry, []byte{'\n'})
		k := string(key)
		if (string(scope) == "local" || string(scope) == "worktree") && strings.HasSuffix(k, ".path") &&
			(k == "include.path" || strings.HasPrefix(k, "includeif.")) {
			return clean(k)
		}
	}
	return ""
}
