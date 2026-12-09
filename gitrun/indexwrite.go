package gitrun

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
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
// NoRepository. A tree that is no folder, or holds no .git, is not read: git runs no status there.
// What is written between this read and the verb is not held.
func (g *Git) treeFiltersOff(ctx context.Context, path, tree string, v Verb, in Input) error {
	if fi, err := os.Stat(tree); err != nil || !fi.IsDir() {
		return nil
	}
	dotGit := filepath.Join(tree, ".git")
	if _, err := os.Lstat(dotGit); err != nil {
		return nil
	}
	at := v
	at.Bare = false
	child := in
	child.Env = append(slices.Clone(in.Env), "GIT_DIR="+dotGit, "GIT_WORK_TREE="+tree)
	return g.filtersOff(ctx, path, tree, at, child, true)
}

// filtersOff is nil when the repository's own configuration (local or worktree scope), read
// every time as v's run reads it (its Bare, home and account), defines no clean, smudge or process
// filter, the read Programs runs, and, where local is true, lists the local scope (a *NotReady,
// NoRepository, where it does not); otherwise a *NotReady, FilterConfig, Found the key, as for
// Status. For worktree add, an include.path or includeIf.<condition>.path of those scopes is one
// too: its checkout reads the configuration under another git dir and branch than this read, so a
// conditional include this read does not follow can name a filter or a hook there. Nothing read
// reaches argv. The run's system scope is empty (GIT_CONFIG_NOSYSTEM), its command scope is
// gitrun's own pins, and its global scope is the account's only under WithHome, whose filter runs
// as git runs it, as for Status. What is written between this read and the verb is not held.
func (g *Git) filtersOff(ctx context.Context, path, dir string, v Verb, in Input, local bool) error {
	read := verbPrograms()
	read.Bare, read.NoAccount, read.NoHome = v.Bare, v.NoAccount, v.NoHome
	rest, err := fill(read, nil)
	if err != nil {
		return err
	}
	out, err := g.start(ctx, path, dir, read, Input{Home: in.Home, Env: in.Env}, argv(read, Input{}, rest, false))
	if err != nil {
		return answer("git config could not be read", err)
	}
	set, listed, err := parsePrograms(out)
	if err != nil {
		return &Failed{What: "git config printed what it does not print", Err: err}
	}
	if local && !listed {
		return &NotReady{Reason: NoRepository}
	}
	if err := defined(set, true, filterRows()...); err != nil {
		return err
	}
	if k := includeKey(out); k != "" && addsWorktree(v) {
		return &NotReady{Reason: FilterConfig, Found: k}
	}
	return nil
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
