package gitrun

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/go-testkit/fake"
)

// TestASubcommandOutOfItsFormStartsNothing: clone, ls-remote, worktree, merge, diff-tree, blame,
// merge-tree, stash, diff and archive, under Writes and with Transports where they take it, are ErrUnknownVerb and start
// nothing out of the form each runs in, or with an option refused for it: clone with -c, -u,
// --recurse-submodules, --recursive, --template, --separate-git-dir or --bundle-uri, whole, cut
// short, negated, with = or in a cluster of one -; fetch with --recurse-submodules or
// --recurse-submodules-default, and read-tree with --recurse-submodules, whole, cut short, negated or
// with =; status with --ignore-submodules but as =all, whole, cut short, negated, with no value or
// at a slot; ls-remote with --upload-pack or --exec; merge
// without --ff-only first, or with --no-ff, -s, -X, --autostash, --abort, --quit or --continue;
// worktree but add, move or remove -- <Path>, RemoveWorktree's own Args among them, remove with
// --force or -f anywhere, a second word or no --, or on Input.Index, or a path out of a Path slot
// after --; diff-tree and blame but as
// gitrun's closed verbs, argument for argument, the patch, changes and names reads' each one word
// off, and PatchPaths' in a caller's Verb, or one word off, with no path, a path out of its
// :(literal) or :(exclude,literal) slot or an exclude before an include after its --, or a path
// before it;
// merge-tree in any caller's Verb, MergeTree's own Args among them, and in gitrun's own a word
// off; stash the same, Snapshot's own Args among them, and in gitrun's own a -c pair off; diff
// the same, WorkDiffers' own Args among them, and in gitrun's own a word off; archive the same,
// --remote among them, Archive's own Args among them, and in gitrun's own a word off or added;
// Transports on cat-file. Each form runs, fetch and read-tree with no recursion option among them,
// status with no --ignore-submodules and as Status's own Args, with --ignore-submodules=all.
//
// What it costs when this fails: clone -u or ls-remote --upload-pack runs a program of the
// caller's verb's choosing for the remote's end; clone -c sets a hook or a filter in the repository
// it makes before its checkout; clone --recurse-submodules clones and checks out what a remote's
// .gitmodules names; fetch or read-tree --recurse-submodules runs git in each submodule, whose
// own configuration names a hook no read before the verb sees; status with --ignore-submodules
// but as =all, after gitrun's pin, runs git status in each populated submodule, whose own
// configuration's clean filter runs; merge without --ff-only, or with a strategy, merges content through the
// repository's merge driver; worktree remove --force deletes a work tree with changes no commit
// holds, and a remove on Input.Index has git's clean check read that index over the tree's own;
// diff-tree or blame with
// --textconv or --ext-diff runs the repository's diff program; a caller's merge-tree runs the merge
// driver the repository's configuration defines, with no read before it to refuse one; a caller's
// stash runs a submodule's clean filter, or moves refs/stash; a caller's diff runs the clean filter
// the repository's configuration defines, with no read before it to refuse one; a caller's archive
// runs a smudge filter or a tar.<format>.command program, or reaches a remote's upload-archive.
func TestASubcommandOutOfItsFormStartsNothing(t *testing.T) {
	t.Parallel()
	text := NewKind("text", func(string) error { return nil }, nil)
	path := Slot(Path())
	clone := func(args ...Arg) Verb {
		return Verb{Name: "clone", Args: append(append([]Arg{Word("clone")}, args...), Word("--"), Slot(text), path), Max: maxStdout, Writes: true, Transports: []string{"file"}}
	}
	lsRemote := func(args ...Arg) Verb {
		return Verb{Name: "ls-remote", Args: append(append([]Arg{Word("ls-remote")}, args...), Slot(text)), Max: maxStdout, Writes: true, Transports: []string{"file"}}
	}
	verb := func(args ...Arg) Verb { return Verb{Name: "probe", Args: args, Max: maxStdout, Writes: true} }
	merge := func(args ...Arg) Verb { return verb(append(words("merge", "--ff-only"), args...)...) }
	cases := map[string]Verb{
		"clone -c x.y=z":                    clone(Word("-c"), Word("x.y=z")),
		"clone -cx.y=z":                     clone(Word("-cx.y=z")),
		"clone -qc x.y=z":                   clone(Word("-qc"), Word("x.y=z")),
		"clone --config x.y=z":              clone(Word("--config"), Word("x.y=z")),
		"clone --config=x.y=z":              clone(Word("--config=x.y=z")),
		"clone --conf=x.y=z":                clone(Word("--conf=x.y=z")),
		"clone --config= joined":            clone(Joined("--config=", text)),
		"clone -c joined":                   clone(Joined("-c", text)),
		"clone -q joined":                   clone(Joined("-q", text)),
		"clone -u prog":                     clone(Word("-u"), Word("prog")),
		"clone -uprog":                      clone(Word("-uprog")),
		"clone -nu prog":                    clone(Word("-nu"), Word("prog")),
		"clone --upload-pack=prog":          clone(Word("--upload-pack=prog")),
		"clone --upl prog":                  clone(Word("--upl"), Word("prog")),
		"clone --no-upload-pack":            clone(Word("--no-upload-pack")),
		"clone --recurse-submodules":        clone(Word("--recurse-submodules")),
		"clone --recurse-submodules=x":      clone(Word("--recurse-submodules=x")),
		"clone --recurse":                   clone(Word("--recurse")),
		"clone --recursive":                 clone(Word("--recursive")),
		"clone --no-recurse-submodules":     clone(Word("--no-recurse-submodules")),
		"clone --template=/t":               clone(Word("--template=/t")),
		"clone --templ /t":                  clone(Word("--templ"), Word("/t")),
		"clone --no-template":               clone(Word("--no-template")),
		"clone --separate-git-dir=/g":       clone(Word("--separate-git-dir=/g")),
		"clone --bundle-uri=x":              clone(Word("--bundle-uri=x")),
		"clone with no --":                  verb(Word("clone"), Slot(text), path),
		"clone with no Path slot last":      verb(Word("clone"), Word("--"), Slot(text), Word("dest")),
		"clone with a word after its Path":  verb(Word("clone"), Word("--"), Slot(text), path, Word("x")),
		"clone with two --":                 verb(Word("clone"), Word("--"), Word("--"), Slot(text), path),
		"clone with Transports ext":         func() Verb { v := clone(); v.Transports = []string{"ext"}; return v }(),
		"fetch --recurse-submodules":        verb(Word("fetch"), Word("--recurse-submodules"), Word("origin")),
		"fetch --recurse-submodules=yes":    verb(Word("fetch"), Word("--recurse-submodules=yes"), Word("origin")),
		"fetch --recurse":                   verb(Word("fetch"), Word("--recurse"), Word("origin")),
		"fetch --no-recurse-submodules":     verb(Word("fetch"), Word("--no-recurse-submodules"), Word("origin")),
		"fetch --recurse-submodules-def":    verb(Word("fetch"), Word("--recurse-submodules-default=yes"), Word("origin")),
		"fetch --recurse-submodules joined": verb(Word("fetch"), Joined("--recurse-submodules=", text), Word("origin")),
		"read-tree --recurse-submodules":    verb(Word("read-tree"), Word("--recurse-submodules"), Word("HEAD")),
		"read-tree --recurse":               verb(Word("read-tree"), Word("--recurse"), Word("HEAD")),
		"status --ignore-submodules=none":   verb(Word("status"), Word("--ignore-submodules=none")),
		"status --ignore-submodules":        verb(Word("status"), Word("--ignore-submodules")),
		"status --ignore-sub=dirty":         verb(Word("status"), Word("--ignore-sub=dirty")),
		"status --no-ignore-submodules":     verb(Word("status"), Word("--no-ignore-submodules")),
		"status --ignore-submodules joined": verb(Word("status"), Joined("--ignore-submodules=", text)),
		"status =all, then =none":           verb(Word("status"), Word("--ignore-submodules=all"), Word("--ignore-submodules=none")),
		"ls-remote --upload-pack=prog":      lsRemote(Word("--upload-pack=prog")),
		"ls-remote --upload-pack prog":      lsRemote(Word("--upload-pack"), Word("prog")),
		"ls-remote --up=prog":               lsRemote(Word("--up=prog")),
		"ls-remote --exec=prog":             lsRemote(Word("--exec=prog")),
		"ls-remote --ex prog":               lsRemote(Word("--ex"), Word("prog")),
		"ls-remote --exec= joined":          lsRemote(Joined("--exec=", text)),
		"merge":                             verb(Word("merge")),
		"merge HEAD":                        verb(Word("merge"), Word("HEAD")),
		"merge -m --ff-only":                verb(Word("merge"), Word("-m"), Word("--ff-only"), Word("HEAD")),
		"merge --ff":                        verb(Word("merge"), Word("--ff"), Word("HEAD")),
		"merge --ff-only --no-ff":           merge(Word("--no-ff"), Word("HEAD")),
		"merge --ff-only --ff":              merge(Word("--ff"), Word("HEAD")),
		"merge --ff-only -s ours":           merge(Word("-s"), Word("ours"), Word("HEAD")),
		"merge --ff-only -sours":            merge(Word("-sours"), Word("HEAD")),
		"merge --ff-only -qs ours":          merge(Word("-qs"), Word("ours"), Word("HEAD")),
		"merge --ff-only --strategy=ours":   merge(Word("--strategy=ours"), Word("HEAD")),
		"merge --ff-only --strat ours":      merge(Word("--strat"), Word("ours"), Word("HEAD")),
		"merge --ff-only -X ours":           merge(Word("-X"), Word("ours"), Word("HEAD")),
		"merge --ff-only --strategy-opt=x":  merge(Word("--strategy-opt=x"), Word("HEAD")),
		"merge --ff-only --autostash":       merge(Word("--autostash"), Word("HEAD")),
		"merge --ff-only --no-autostash":    merge(Word("--no-autostash"), Word("HEAD")),
		"merge --ff-only --abort":           merge(Word("--abort")),
		"merge --ff-only --quit":            merge(Word("--quit")),
		"merge --ff-only --continue":        merge(Word("--continue")),
		"merge --ff-only -s joined":         merge(Joined("-s", text)),
		"worktree":                          verb(Word("worktree")),
		"worktree remove --force":           verb(Word("worktree"), Word("remove"), Word("--force"), Word("--"), path),
		"worktree remove -f":                verb(Word("worktree"), Word("remove"), Word("-f"), Word("--"), path),
		"worktree remove -f -f":             verb(Word("worktree"), Word("remove"), Word("-f"), Word("-f"), Word("--"), path),
		"worktree remove, -f past its Path": verb(Word("worktree"), Word("remove"), Word("--"), path, Word("-f")),
		"worktree remove, two Paths":        verb(Word("worktree"), Word("remove"), Word("--"), path, path),
		"worktree remove with no --":        verb(Word("worktree"), Word("remove"), path),
		"worktree remove, a word for Path":  verb(Word("worktree"), Word("remove"), Word("--"), Word("/x")),
		"worktree remove on Input.Index": func() Verb {
			v := verb(Word("worktree"), Word("remove"), Word("--"), path)
			v.Index = true
			return v
		}(),
		"worktree prune":                   verb(Word("worktree"), Word("prune")),
		"worktree list":                    verb(Word("worktree"), Word("list")),
		"worktree list --porcelain":        verb(Word("worktree"), Word("list"), Word("--porcelain")),
		"worktree add with no --":          verb(Word("worktree"), Word("add"), path),
		"worktree add, a word for a Path":  verb(Word("worktree"), Word("add"), Word("--"), Word("/x")),
		"worktree add, two past its Path":  verb(Word("worktree"), Word("add"), Word("--"), path, Word("HEAD"), Word("x")),
		"worktree add, -- after its Path":  verb(Word("worktree"), Word("add"), path, Word("--"), Word("HEAD")),
		"worktree move, one Path":          verb(Word("worktree"), Word("move"), Word("--"), path),
		"worktree move, a word for a Path": verb(Word("worktree"), Word("move"), Word("--"), path, Word("/x")),
		"worktree -- add":                  verb(Word("worktree"), Word("--"), Word("add"), path),
		"diff-tree":                        verb(Word("diff-tree"), Word("-r"), Word("HEAD"), Word("HEAD")),
		"diff-tree --textconv":             verb(append(words("diff-tree", "--textconv", "-r", "--name-only", "--no-renames", "-z", "--no-ext-diff", "--no-textconv", "--end-of-options"), Slot(OID()), Slot(OID()))...),
		"diff-tree's verb but a kind":      verb(append(words("diff-tree", "-r", "--name-only", "--no-renames", "-z", "--no-ext-diff", "--no-textconv", "--end-of-options"), Slot(OID()), Slot(Rev()))...),
		"blame":                            verb(Word("blame"), Word("HEAD"), Word("--"), Word("a.txt")),
		"blame's verb but a Path slot":     verb(append(append(words("blame", "--line-porcelain", "--no-textconv", "--ignore-revs-file="), Slot(OID()), Word("--")), path)...),
		"blame's verb but another kind":    verb(append(append(words("blame", "--line-porcelain", "--no-textconv", "--ignore-revs-file="), Slot(OID()), Word("--")), Slot(NewKind("path of a tree", checkTreePath, nil)))...),
		"a Transports cat-file":            {Name: "cat-file", Args: words("cat-file", "--batch-command"), Max: maxStdout, Writes: true, Transports: []string{"file"}},
		"merge-tree":                       verb(Word("merge-tree"), Word("--write-tree"), Word("HEAD"), Word("HEAD")),
		"merge-tree, gitrun's own Args":    verb(verbMergeTree().Args...),
		"worktree remove, its own Args":    verb(verbRemoveWorktree().Args...),
		"merge-tree, gitrun's own but -z": func() Verb {
			v := verbMergeTree()
			v.Args = slices.DeleteFunc(slices.Clone(v.Args), func(a Arg) bool { return a == Word("-z") })
			return v
		}(),
		"stash":                    verb(Word("stash")),
		"stash create":             verb(Word("stash"), Word("create")),
		"stash push":               verb(Word("stash"), Word("push")),
		"stash, gitrun's own Args": verb(verbSnapshot().Args...),
		"stash, gitrun's own but -c": func() Verb {
			v := verbSnapshot()
			v.Args = slices.Clone(v.Args[2:])
			return v
		}(),
		"diff":                    verb(Word("diff"), Word("--quiet"), Word("HEAD")),
		"diff, gitrun's own Args": verb(verbWorkDiffers().Args...),
		"diff, gitrun's own but --no-textconv": func() Verb {
			v := verbWorkDiffers()
			v.Args = slices.DeleteFunc(slices.Clone(v.Args), func(a Arg) bool { return a == Word("--no-textconv") })
			return v
		}(),
		"archive":                    verb(Word("archive"), Word("--format=tar"), Word("HEAD")),
		"archive --remote":           verb(Word("archive"), Word("--remote=x"), Word("--format=tar"), Word("HEAD")),
		"archive, gitrun's own Args": verb(verbArchive(1).Args...),
		"archive, gitrun's own but --format=tar": func() Verb {
			v := verbArchive(1)
			v.Args = slices.DeleteFunc(slices.Clone(v.Args), func(a Arg) bool { return a == Word("--format=tar") })
			return v
		}(),
		"archive, gitrun's own and --worktree-attributes": func() Verb {
			v := verbArchive(1)
			v.Args = slices.Insert(slices.Clone(v.Args), 2, Word("--worktree-attributes"))
			return v
		}(),
	}
	// each patch, changes and names read's closed verb one word off: each word dropped, cut short,
	// with = or negated, and --textconv added
	for _, own := range []Verb{verbPatch(), verbCommitPatch(), verbChanges(), verbNames(NoRenames), verbNames(NewPaths)} {
		for i, a := range own.Args {
			if a.slot || i == 0 {
				continue
			}
			for _, w := range []string{"", a.word[:len(a.word)-1], a.word + "=x", "--no-" + strings.TrimLeft(a.word, "-")} {
				args := slices.Clone(own.Args)
				if w == "" {
					args = slices.Delete(args, i, i+1)
				} else {
					args[i] = Word(w)
				}
				cases[fmt.Sprintf("%s, %q as %q", own.Name, a.word, w)] = verb(args...)
			}
		}
		cases[own.Name+" --textconv"] = verb(append(words("diff-tree", "--textconv"), own.Args[1:]...)...)
	}
	// PatchPaths' closed verb: its own Args in a caller's Verb, which has no literal; and with
	// literal, each word off as above, no path, a path written alone, after ./ or ../ or after magic
	// but its own, an exclude before an include, and a path before its --
	paths := verbPatchPaths(1, 1)
	cases["range-patch-paths, its Args in a caller's Verb"] = verb(paths.Args...)
	literal := func(args ...Arg) Verb { v := verb(args...); v.literal = true; return v }
	for i, a := range paths.Args {
		if a.slot || i == 0 {
			continue
		}
		for _, w := range []string{"", a.word[:len(a.word)-1], a.word + "=x", "--no-" + strings.TrimLeft(a.word, "-")} {
			args := slices.Clone(paths.Args)
			if w == "" {
				args = slices.Delete(args, i, i+1)
			} else {
				args[i] = Word(w)
			}
			cases[fmt.Sprintf("range-patch-paths, %q as %q", a.word, w)] = literal(args...)
		}
	}
	n := len(paths.Args)
	cases["range-patch-paths, no path"] = literal(paths.Args[:n-2]...)
	cases["range-patch-paths, a path alone"] = literal(append(slices.Clone(paths.Args[:n-1]), Slot(treePath()))...)
	for _, pre := range []string{"./", "../", ":!", ":^", ":(exclude)", ":(glob)", ":(icase,literal)", ":(top,literal)", ":(attr:x,literal)", ":(exclude,glob)"} {
		cases[fmt.Sprintf("range-patch-paths, a path after %q", pre)] = literal(append(slices.Clone(paths.Args[:n-1]), Joined(pre, treePath()))...)
	}
	cases["range-patch-paths, an exclude before an include"] = literal(append(slices.Clone(paths.Args[:n-2]), paths.Args[n-1], paths.Args[n-2])...)
	cases["range-patch-paths, a path before --"] = literal(slices.Insert(slices.Clone(paths.Args[:n-1]), n-3, paths.Args[n-1])...)
	logPath, log := logged(t)
	r := &runs{}
	g := newGit(t, logPath, r)
	root := t.TempDir()
	hooks := Input{Hooks: value(t, Path(), t.TempDir())}
	for name, v := range cases {
		for _, writes := range []bool{true, false} {
			v.Writes = writes
			if _, err := g.Run(t.Context(), root, v, hooks); !errors.Is(err, ErrUnknownVerb) {
				t.Errorf("%s, Writes %t: %v, want ErrUnknownVerb", name, writes, err)
			}
		}
	}
	startedNothing(t, "a subcommand out of its form", log, r)

	dir := value(t, Path(), t.TempDir())
	forms := []struct {
		v    Verb
		vals []Value
	}{
		{clone(Word("-q"), Word("--reference-if-able"), Word("/r"), Word("--depth"), Word("1")), []Value{value(t, text, "file:///r"), dir}},
		{lsRemote(Word("--refs")), []Value{value(t, text, "origin")}},
		{verb(Word("fetch"), Word("-q"), Word("origin")), nil},
		{verb(Word("read-tree"), Word("HEAD")), nil},
		{verb(Word("status"), Word("--porcelain")), nil},
		{verb(verbStatus().Args...), nil},
		{verb(Word("merge"), Word("--ff-only"), Word("-q"), Slot(OID())), []Value{value(t, OID(), oid)}},
		{verb(Word("worktree"), Word("add"), Word("-q"), Word("--detach"), Word("--"), path, Word("HEAD")), []Value{dir}},
		{verb(Word("worktree"), Word("add"), Word("--"), path), []Value{dir}},
		{verb(Word("worktree"), Word("move"), Word("-f"), Word("--"), path, path), []Value{dir, dir}},
		{verb(Word("worktree"), Word("remove"), Word("--"), path), []Value{dir}},
	}
	g = newGit(t, standIn(t, fake.When("* version", fake.Out(gitVersion)), unhooked()), &runs{})
	for _, c := range forms {
		if _, err := g.Run(t.Context(), root, c.v, hooks, c.vals...); err != nil {
			t.Errorf("%s: %v", argText(c.v), err)
		}
	}
}

// TestNoProgramTheRepositoryNamesRunsForANewSubcommand: a real git's clone, ls-remote, worktree
// add, move and remove and merge --ff-only, run through gitrun under Writes, in a repository whose
// configuration, attributes, hooks folders and template name a program for every key of the docs'
// table, each leaving a mark that names its key, leave no mark but a filter's, which the table
// holds only where the repository's own configuration defines it. worktree add and remove and merge
// --ff-only, which write an index or run status in a tree, are a *NotReady, FilterConfig, while
// the repository's filter stands, and run once its section is removed, the home's filter then the
// user's own. A remote
// whose url insteadOf makes ext:: is refused by GIT_ALLOW_PROTOCOL, and a post-checkout hook the
// configuration names makes each a *NotReady, HookConfig, on 2.54 and past 2.56, and on 2.55 and
// 2.56 each whose row of hookRows names post-checkout (clone, worktree add), the others no
// HookConfig and no mark. merge.autoStash, with a change in
// the work tree the merge would take and the repository's filter removed, leaves no merge driver's
// mark: --no-autostash stands over it, so the merge fails and merges nothing.
//
// What it costs when this fails: a caller who clones, merges or adds a work tree in a repository
// it does not own runs a program the repository's configuration chose, on the caller's account.
func TestNoProgramTheRepositoryNamesRunsForANewSubcommand(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)
	hooks := func() Input { return Input{Hooks: value(t, Path(), t.TempDir())} }
	text := NewKind("text", func(string) error { return nil }, nil)
	verb := func(transports []string, args ...Arg) Verb {
		return Verb{Name: "probe", Args: args, Max: maxListing, Writes: true, Transports: transports}
	}
	notHeld := []string{"filter.probe.clean", "filter.probe.smudge", "filter.probe.process"}
	runIn := func(t *testing.T, name string, v Verb, vals func(repo, rem string) []Value, ok bool) {
		t.Helper()
		owns := []bool{false}
		if writesIndex(v) {
			owns = append(owns, true)
		}
		for _, own := range owns {
			repo, rem, home, mark := everyKey(t)
			if !own && writesIndex(v) {
				hostGit(t, repo, "config", "--remove-section", "filter.probe")
			}
			g := newGit(t, git, &runs{}, WithHome(home))
			_, err := g.Run(t.Context(), repo, v, hooks(), vals(repo, rem)...)
			onlyNotHeld(t, name, mark, notHeld, err)
			if own {
				if nr, isNR := errors.AsType[*NotReady](err); !isNR || nr.Reason != FilterConfig {
					t.Errorf("%s, the repository's own filter: %v, want a *NotReady, FilterConfig", name, err)
				}
				continue
			}
			if ok && err != nil {
				t.Errorf("%s: %v, want the run", name, err)
			}
			if !ok && err == nil {
				t.Errorf("%s: <nil>, want it to fail", name)
			}
		}
	}
	file := func(p string) string { return "file:///" + strings.TrimPrefix(slash(p), "/") }
	none := func(string, string) []Value { return nil }
	cases := []struct {
		name string
		v    Verb
		vals func(repo, rem string) []Value
		ok   bool
	}{
		{"clone", verb([]string{"file"}, Word("clone"), Word("-q"), Word("--"), Slot(text), Slot(Path())),
			func(repo, _ string) []Value {
				return []Value{value(t, text, file(repo)), value(t, Path(), filepath.Join(t.TempDir(), "c"))}
			}, true},
		{"ls-remote by url", verb([]string{"file"}, Word("ls-remote"), Slot(text)),
			func(_, rem string) []Value { return []Value{value(t, text, file(rem))} }, true},
		{"ls-remote origin, which insteadOf makes ext::", verb([]string{"file"}, Word("ls-remote"), Word("origin")), none, false},
		{"worktree add", verb(nil, Word("worktree"), Word("add"), Word("-q"), Word("--detach"), Word("--"), Slot(Path()), Word("ahead")),
			func(string, string) []Value { return []Value{value(t, Path(), filepath.Join(t.TempDir(), "w"))} }, true},
		{"merge --ff-only", verb(nil, Word("merge"), Word("--ff-only"), Word("-q"), Word("ahead")), none, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runIn(t, c.name, c.v, c.vals, c.ok)
		})
	}

	t.Run("worktree move", func(t *testing.T) {
		t.Parallel()
		from, to := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "m")
		repo, _, home, mark := everyKey(t, func(repo string) { hostGit(t, repo, "worktree", "add", "-q", "--detach", from, "HEAD") })
		g := newGit(t, git, &runs{}, WithHome(home))
		_, err := g.Run(t.Context(), repo, verb(nil, Word("worktree"), Word("move"), Word("--"), Slot(Path()), Slot(Path())), hooks(), value(t, Path(), from), value(t, Path(), to))
		onlyNotHeld(t, "worktree move", mark, notHeld, err)
		if err != nil {
			t.Errorf("worktree move: %v, want the run", err)
		}
	})

	t.Run("worktree remove", func(t *testing.T) {
		t.Parallel()
		for _, own := range []bool{true, false} {
			tree := filepath.Join(t.TempDir(), "w")
			repo, _, home, mark := everyKey(t, func(repo string) { hostGit(t, repo, "worktree", "add", "-q", "--detach", tree, "HEAD") })
			if !own {
				hostGit(t, repo, "config", "--remove-section", "filter.probe")
			}
			g := newGit(t, git, &runs{}, WithHome(home))
			_, err := g.Run(t.Context(), repo, verb(nil, Word("worktree"), Word("remove"), Word("--"), Slot(Path())), hooks(), value(t, Path(), tree))
			onlyNotHeld(t, "worktree remove", mark, notHeld, err)
			if nr, isNR := errors.AsType[*NotReady](err); own && (!isNR || nr.Reason != FilterConfig) {
				t.Errorf("worktree remove, the repository's own filter: %v, want a *NotReady, FilterConfig", err)
			}
			if !own && err != nil {
				t.Errorf("worktree remove: %v, want the run", err)
			}
		}
	})

	t.Run("clone, the home naming origin's url, which insteadOf makes ext::", func(t *testing.T) {
		t.Parallel()
		repo, rem, home, mark := everyKey(t)
		b, err := os.ReadFile(filepath.Join(repo, ".git", "config"))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(home, ".gitconfig"), string(b), 0o600)
		g := newGit(t, git, &runs{}, WithHome(home))
		_, err = g.Run(t.Context(), repo, cases[0].v, hooks(), cases[0].vals(repo, rem)...)
		onlyNotHeld(t, "clone, origin's url ext::", mark, nil, err)
		if err == nil {
			t.Error("clone, origin's url ext::: <nil>, want ext refused")
		}
	})

	t.Run("merge --ff-only with merge.autoStash and a change in the way", func(t *testing.T) {
		t.Parallel()
		repo, _, home, mark := everyKey(t)
		hostGit(t, repo, "config", "--remove-section", "filter.probe")
		appendConfig(t, repo, "[merge]\n\tautoStash = true\n")
		writeFile(t, filepath.Join(repo, "a.txt"), "c\n", 0o600)
		g := newGit(t, git, &runs{}, WithHome(home))
		_, err := g.Run(t.Context(), repo, verb(nil, Word("merge"), Word("--ff-only"), Word("-q"), Word("ahead")), hooks())
		onlyNotHeld(t, "merge --ff-only, autoStash", mark, notHeld, err)
		if err == nil {
			t.Error("merge --ff-only over a change in the way, autoStash: <nil>, want it to fail with no stash")
		}
	})

	t.Run("merge-tree, gitrun's own verb, and MergeTree", func(t *testing.T) {
		t.Parallel()
		for _, named := range []bool{false, true} {
			repo, _, home, mark := everyKey(t)
			if named {
				appendConfig(t, repo, fmt.Sprintf("[hook \"probe\"]\n\tcommand = %s\n\tevent = post-checkout\n", slash(markProgram(t, filepath.Dir(mark), mark, "hook.probe.command"))))
			}
			g := newGit(t, git, &runs{}, WithHome(home))
			s, err := g.open(t.Context(), repo, true)
			if err != nil {
				t.Fatal(err)
			}
			head := value(t, OID(), strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD")))
			ahead := value(t, OID(), strings.TrimSpace(hostGit(t, repo, "rev-parse", "ahead")))
			_, err = s.withHooks(t.Context(), verbMergeTree(), Input{}, head, ahead)
			onlyNotHeld(t, fmt.Sprintf("merge-tree, a named hook %t", named), mark, nil, err)
			if err != nil {
				t.Errorf("merge-tree, a named hook %t: %v, want the run", named, err)
			}
			_, err = g.MergeTree(t.Context(), repo, "HEAD", "ahead")
			onlyNotHeld(t, fmt.Sprintf("MergeTree, a named hook %t", named), mark, nil, err)
			if _, ok := errors.AsType[*NotReady](err); !ok {
				t.Errorf("MergeTree, a named hook %t: %v, want a *NotReady for the driver and filters the repository defines", named, err)
			}
		}
	})

	t.Run("a hook the configuration names", func(t *testing.T) {
		t.Parallel()
		for _, c := range cases {
			if !c.ok {
				continue
			}
			repo, rem, home, mark := everyKey(t)
			appendConfig(t, repo, fmt.Sprintf("[hook \"probe\"]\n\tcommand = %s\n\tevent = post-checkout\n", slash(markProgram(t, filepath.Dir(mark), mark, "hook.probe.command"))))
			g := newGit(t, git, &runs{}, WithHome(home))
			found, err := g.version(t.Context(), git, repo)
			if err != nil {
				t.Fatal(err)
			}
			_, err = g.Run(t.Context(), repo, c.v, hooks(), c.vals(repo, rem)...)
			onlyNotHeld(t, c.name+", a named hook", mark, notHeld, err)
			row, exempt := hookTable(found, c.v)
			fires := !exempt || slices.Contains(row, "post-checkout")
			nr, ok := errors.AsType[*NotReady](err)
			switch {
			case found.atLeast(2, 54) && fires && (!ok || nr.Reason != HookConfig):
				t.Errorf("%s, a named hook, on git %s: %v, want a *NotReady, HookConfig", c.name, found.text, err)
			case (!found.atLeast(2, 54) || !fires) && ok && nr.Reason == HookConfig:
				t.Errorf("%s, a named post-checkout hook, on git %s, its row %q: %v, want no HookConfig", c.name, found.text, row, err)
			}
		}
	})
}

// hostGit runs the host's git in dir through proc, as gitrun starts git, with a test's environment,
// for a fixture, and is its output.
func hostGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := proc.Cmd{Path: gittest.GitPath(t), Args: args, Dir: dir, Env: gittest.Git(t.TempDir()), Timeout: time.Minute, MaxOutput: maxListing, Drain: drain}
	res, err := proc.Run(t.Context(), c)
	if err != nil || res.Code != 0 {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, res.Code, res.Stderr)
	}
	return string(res.Stdout)
}

// markProgram writes a program in dir that adds key to mark and fails, and is its path.
func markProgram(t *testing.T, dir, mark, key string) string {
	t.Helper()
	p := filepath.Join(dir, fmt.Sprintf("p%x", sha256.Sum256([]byte(key)))[:12])
	writeFile(t, p, fmt.Sprintf("#!/bin/sh\necho '%s' >> '%s'\nexec </dev/null\nexit 1\n", key, slash(mark)), 0o700)
	return p
}

// everyKey is a repository of three commits' history, a.txt changed on a branch ahead, with a
// home whose init.templateDir names a template, and the mark: the repository's configuration, the
// template's and the home's name a program for every key of the docs' table that takes one, each
// adding its key to mark; its attributes name the probe diff, merge and filter drivers for every
// path; its hooks folder, the folder its core.hooksPath names and the template's hold a program
// for every event; its remote origin's url is one url.<base>.insteadOf makes ext::, and the
// section of the url of rem, a repository of its own, names an uploadpack. The home's configuration is the same but for
// remote origin, which a clone's own origin would take as a second url, and for
// uploadpack.packObjectsHook: a file:// fetch or clone runs upload-pack here, under the account's
// own configuration, where the key is the account's to set and the table's row says so. Each of
// before runs on the repository before anything is planted.
func everyKey(t *testing.T, before ...func(repo string)) (repo, rem, home, mark string) {
	t.Helper()
	repo = gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	writeFile(t, filepath.Join(repo, ".gitattributes"), "* diff=probe merge=probe filter=probe\n", 0o600)
	hostGit(t, repo, "add", ".gitattributes")
	hostGit(t, repo, "commit", "-q", "-m", "attributes")
	hostGit(t, repo, "branch", "ahead")
	dir := t.TempDir()
	mark = filepath.Join(dir, "mark")
	p := func(key string) string { return slash(markProgram(t, dir, mark, key)) }
	ahead := filepath.Join(t.TempDir(), "ahead2")
	hostGit(t, repo, "worktree", "add", "-q", "--detach", ahead, "ahead")
	writeFile(t, filepath.Join(ahead, "a.txt"), "b\n", 0o600)
	hostGit(t, ahead, "commit", "-q", "-am", "ahead")
	hostGit(t, repo, "update-ref", "refs/heads/ahead", strings.TrimSpace(hostGit(t, ahead, "rev-parse", "HEAD")))
	hostGit(t, repo, "worktree", "remove", "--force", ahead)
	hostGit(t, repo, "worktree", "prune")
	for _, f := range before {
		f(repo)
	}
	rem = remote(t)
	hooksDir, tplDir := t.TempDir(), t.TempDir()
	for _, d := range []string{filepath.Join(repo, ".git", "hooks"), hooksDir, filepath.Join(tplDir, "hooks")} {
		for _, e := range hookEvents() {
			writeFile(t, filepath.Join(d, e), fmt.Sprintf("#!/bin/sh\necho 'hook %s' >> '%s'\nexit 1\n", e, slash(mark)), 0o700)
		}
	}
	keys := fmt.Sprintf(`[core]
	editor = %[1]s
	alternateRefsCommand = %[2]s
	fsmonitor = %[3]s
	hooksPath = %[4]s
	sshCommand = %[5]s
	askPass = %[6]s
	gitProxy = %[7]s
	pager = %[8]s
[sequence]
	editor = %[9]s
[gpg]
	program = %[10]s
[gpg "openpgp"]
	program = %[11]s
[gpg "x509"]
	program = %[12]s
[gpg "ssh"]
	program = %[13]s
	defaultKeyCommand = %[14]s
[gc]
	recentObjectsHook = %[15]s
[diff "probe"]
	textconv = %[16]s
	command = %[17]s
[trailer "probe"]
	cmd = %[18]s
	command = %[19]s
[filter "probe"]
	clean = %[20]s
	smudge = %[21]s
	process = %[22]s
[man]
	viewer = probe
[man "probe"]
	cmd = %[23]s
	path = %[24]s
[help]
	browser = probe
[web]
	browser = probe
[browser "probe"]
	cmd = %[25]s
	path = %[26]s
[credential]
	helper = %[27]s
[uploadpack]
	packObjectsHook = %[28]s
[sendemail]
	smtpServer = %[29]s
[imap]
	tunnel = %[30]s
[pager]
	clone = %[31]s
	merge = %[31]s
	worktree = %[31]s
	ls-remote = %[31]s
[diff]
	external = %[32]s
	tool = probe
[difftool "probe"]
	cmd = %[33]s
[merge]
	tool = probe
[mergetool "probe"]
	cmd = %[34]s
[interactive]
	diffFilter = %[35]s
[merge "probe"]
	driver = %[36]s %%O %%A %%B
[alias]
	clone = !%[37]s
	merge = !%[37]s
	worktree = !%[37]s
	ls-remote = !%[37]s
[submodule "probe"]
	update = !%[38]s
[guitool "probe"]
	cmd = %[39]s
[protocol]
	allow = always
[protocol "ext"]
	allow = always
[init]
	templateDir = %[40]s
[remote "origin"]
	url = probe:x
	pushurl = probe:x
	uploadpack = %[41]s
	receivepack = %[42]s
	vcs = probe
	proxy = http://127.0.0.1:9
[url "ext::%[43]s %%S #"]
	insteadOf = probe:
[remote %[44]q]
	uploadpack = %[41]s
[http]
	proxy = http://127.0.0.1:9
`,
		p("core.editor"), p("core.alternateRefsCommand"), p("core.fsmonitor"), slash(hooksDir), p("core.sshCommand"),
		p("core.askPass"), p("core.gitProxy"), p("core.pager"), p("sequence.editor"), p("gpg.program"),
		p("gpg.openpgp.program"), p("gpg.x509.program"), p("gpg.ssh.program"), p("gpg.ssh.defaultKeyCommand"),
		p("gc.recentObjectsHook"), p("diff.probe.textconv"), p("diff.probe.command"), p("trailer.probe.cmd"),
		p("trailer.probe.command"), p("filter.probe.clean"), p("filter.probe.smudge"), p("filter.probe.process"),
		p("man.probe.cmd"), p("man.probe.path"), p("browser.probe.cmd"), p("browser.probe.path"), p("credential.helper"),
		p("uploadpack.packObjectsHook"), p("sendemail.smtpServer"), p("imap.tunnel"), p("pager.<cmd>"), p("diff.external"),
		p("difftool.probe.cmd"), p("mergetool.probe.cmd"), p("interactive.diffFilter"), p("merge.probe.driver"),
		p("alias.*"), p("submodule.probe.update"), p("guitool.probe.cmd"), slash(tplDir), p("remote.origin.uploadpack"),
		p("remote.origin.receivepack"), p("url.<base>.insteadOf"), "file:///"+strings.TrimPrefix(slash(rem), "/"))
	appendConfig(t, repo, keys)
	appendConfig(t, rem, keys)
	writeFile(t, filepath.Join(tplDir, "config"), keys, 0o600)
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* diff=probe merge=probe filter=probe\n", 0o600)
	home = t.TempDir()
	origin, url := strings.Index(keys, "[remote \"origin\"]"), strings.Index(keys, "[url ")
	own := strings.Replace(keys[:origin]+keys[url:], "\tpackObjectsHook = "+p("uploadpack.packObjectsHook")+"\n", "", 1)
	writeFile(t, filepath.Join(home, ".gitconfig"), own, 0o600)
	return repo, rem, home, mark
}

// onlyNotHeld fails the test when mark names a key off notHeld; err is the run's, named alongside.
func onlyNotHeld(t *testing.T, what, mark string, notHeld []string, err error) {
	t.Helper()
	b, rerr := os.ReadFile(mark)
	if rerr != nil {
		return
	}
	for line := range strings.Lines(string(b)) {
		if key := strings.TrimSpace(line); !slices.Contains(notHeld, key) {
			t.Errorf("%s: the program of %q ran; the run gave %v", what, key, err)
		}
	}
}
