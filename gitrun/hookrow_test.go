package gitrun

import (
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

// TestEachSubcommandHasAHookRowOrNone: every subcommand a Verb may run has a row of hookRows (in a
// form, for worktree, merge and stash) or is on hookUnrowed, and nothing else is on either; each
// row names events of hookEvents() alone, none twice; each form a caller's Writes verb of worktree
// or merge takes, and each of gitrun's own Writes verbs that the hook read precedes, has a row; a
// subcommand at a slot, or worktree out of a form, has none. Planted failure: hookRows without its
// worktree remove row.
//
// What it costs when this fails: a subcommand or form has no row and is refused where it need not
// be, or a row names an event git does not have, and hookExempt reads a table that is not git's.
func TestEachSubcommandHasAHookRowOrNone(t *testing.T) {
	t.Parallel()
	rows, unrowed, events := hookRows(), hookUnrowed(), hookEvents()
	forms := []string{"worktree", "merge", "stash"}
	for _, sub := range subcommands() {
		rowed := false
		for key := range rows {
			rowed = rowed || strings.Fields(key)[0] == sub
		}
		switch on := slices.Contains(unrowed, sub); {
		case !rowed && !on:
			t.Errorf("%s has no row of hookRows and is not on hookUnrowed", sub)
		case rowed && on && !slices.Contains(forms, sub):
			t.Errorf("%s has a row of hookRows and is on hookUnrowed", sub)
		}
	}
	for key, row := range rows {
		if !slices.Contains(subcommands(), strings.Fields(key)[0]) {
			t.Errorf("the row %q is of no subcommand", key)
		}
		for i, e := range row {
			if !slices.Contains(events, e) || slices.Contains(row[:i], e) {
				t.Errorf("the row %q names %q, which is no event of hookEvents() or is named twice", key, e)
			}
		}
	}
	for _, sub := range unrowed {
		if !slices.Contains(subcommands(), sub) || slices.Contains(unrowed[:slices.Index(unrowed, sub)], sub) {
			t.Errorf("hookUnrowed names %q, which is no subcommand or is named twice", sub)
		}
	}
	path := Slot(Path())
	for _, c := range []struct {
		name string
		v    Verb
		ok   bool
	}{
		{"a caller's worktree add", Verb{Args: []Arg{Word("worktree"), Word("add"), Word("--"), path}}, true},
		{"a caller's worktree move", Verb{Args: []Arg{Word("worktree"), Word("move"), Word("--"), path, path}}, true},
		{"a caller's worktree remove", Verb{Args: []Arg{Word("worktree"), Word("remove"), Word("--"), path}}, true},
		{"a caller's merge --ff-only", Verb{Args: words("merge", "--ff-only", "x")}, true},
		{"Status", verbStatus(), true},
		{"RemoveWorktree", verbRemoveWorktree(), true},
		{"Snapshot", verbSnapshot(), true},
		{"WorkDiffers", verbWorkDiffers(), true},
		{"WriteTree", verbWriteTree(true), true},
		{"a subcommand at a slot", Verb{Args: []Arg{Slot(Path())}}, false},
		{"worktree prune", Verb{Args: words("worktree", "prune")}, false},
		{"worktree with its word at a slot", Verb{Args: []Arg{Word("worktree"), path}}, false},
		{"merge alone", Verb{Args: words("merge")}, false},
	} {
		if _, ok := hookRow(c.v); ok != c.ok {
			t.Errorf("%s: a row %t, want %t", c.name, ok, c.ok)
		}
	}
}

// TestAHookOffItsVerbsRowIsNoReasonOn256: on git 2.56, the only git CI runs, a Writes verb whose
// configuration names a hook only on events off its row of hookRows runs, after the hook read and
// the version: worktree move, whose row is empty, with a pre-commit or a pre-receive hook, an empty
// event before one, hook.jobs beside it or a dotted name; update-ref with a pre-commit hook. It is
// a *NotReady, HookConfig, after those two reads and nothing more, where any of hookExempt's
// conditions fails: on 2.54, 2.55, 2.57 or 3.0; a Writes ls-files, which has no row; an event in another
// case or one git does not have; a command with no event, or with an empty one alone; a key of a
// name that is an event's, in any case; hook.command or hook.event with no name; an event key with
// no value, before one of pre-commit. update-ref with a hook on reference-transaction, its row, is
// refused, beside a pre-commit hook too, and switched off with hook.<name>.enabled too. Planted
// failure: hookExempt without each condition in turn.
//
// What it costs when this fails: a verb runs where git may fire a hook the configuration names for
// it, a program of the repository's or the account's choosing; or a verb stays refused where #27's
// account hooks, commit and push ones, can never fire.
func TestAHookOffItsVerbsRowIsNoReasonOn256(t *testing.T) {
	t.Parallel()
	read := func(s string) []fake.Step { return []fake.Step{fake.OutBytes([]byte(s))} }
	hook := func(name, event string) string {
		return "hook." + name + ".command\n/bin/probe\x00hook." + name + ".event\n" + event + "\x00"
	}
	move := Verb{Name: "probe-move", Args: []Arg{Word("worktree"), Word("move"), Word("--"), Slot(Path()), Slot(Path())}, Max: maxStdout, Writes: true}
	ref := Verb{Name: "probe-ref", Args: words("update-ref", "refs/heads/x", oid), Max: maxStdout, Writes: true}
	listing := Verb{Name: "probe-ls", Args: words("ls-files"), Max: maxStdout, Writes: true}
	for _, c := range []struct {
		name, line, read string
		v                Verb
		refused          bool
	}{
		{"2.56.0, worktree move, pre-commit", "git version 2.56.0\n", hook("p", "pre-commit"), move, false},
		{"2.56.0 (Apple Git-160), worktree move, pre-receive", "git version 2.56.0 (Apple Git-160)\n", hook("p", "pre-receive"), move, false},
		{"2.56.1.windows.1, worktree move, pre-commit and pre-receive", "git version 2.56.1.windows.1\n", hook("p", "pre-commit") + hook("q", "pre-receive"), move, false},
		{"2.56.0, worktree move, an empty event, then pre-commit", "git version 2.56.0\n", "hook.p.event\n\x00" + hook("p", "pre-commit"), move, false},
		{"2.56.0, worktree move, hook.jobs beside", "git version 2.56.0\n", "hook.jobs\n2\x00" + hook("p", "pre-commit"), move, false},
		{"2.56.0, worktree move, a dotted name", "git version 2.56.0\n", hook("a.b", "pre-commit"), move, false},
		{"2.56.0, update-ref, pre-commit", "git version 2.56.0\n", hook("p", "pre-commit"), ref, false},
		{"2.54.0, worktree move, pre-commit", "git version 2.54.0\n", hook("p", "pre-commit"), move, true},
		{"2.55.0, worktree move, pre-commit", "git version 2.55.0\n", hook("p", "pre-commit"), move, true},
		{"2.57.0, worktree move, pre-commit", "git version 2.57.0\n", hook("p", "pre-commit"), move, true},
		{"3.0.0, worktree move, pre-commit", "git version 3.0.0\n", hook("p", "pre-commit"), move, true},
		{"2.56.0, Writes ls-files, no row", "git version 2.56.0\n", hook("p", "pre-commit"), listing, true},
		{"2.56.0, worktree move, an event in upper case", "git version 2.56.0\n", hook("p", "PRE-COMMIT"), move, true},
		{"2.56.0, worktree move, an event git does not have", "git version 2.56.0\n", hook("p", "pre-frobnicate"), move, true},
		{"2.56.0, worktree move, a command with no event", "git version 2.56.0\n", "hook.p.command\n/bin/probe\x00", move, true},
		{"2.56.0, worktree move, a command with an empty event alone", "git version 2.56.0\n", hook("p", ""), move, true},
		{"2.56.0, worktree move, an event's name switched off", "git version 2.56.0\n", "hook.pre-commit.enabled\nfalse\x00" + hook("p", "pre-commit"), move, true},
		{"2.56.0, worktree move, a hook of an event's name", "git version 2.56.0\n", hook("Reference-Transaction", "pre-commit"), move, true},
		{"2.56.0, worktree move, hook.command and hook.event", "git version 2.56.0\n", "hook.command\n/bin/probe\x00hook.event\npre-commit\x00", move, true},
		{"2.56.0, worktree move, an event with no value, then pre-commit", "git version 2.56.0\n", "hook.p.command\n/bin/probe\x00hook.p.event\x00hook.p.event\npre-commit\x00", move, true},
		{"2.56.0, update-ref, reference-transaction", "git version 2.56.0\n", hook("p", "reference-transaction"), ref, true},
		{"2.56.0, update-ref, pre-commit and reference-transaction", "git version 2.56.0\n", hook("p", "pre-commit") + hook("q", "reference-transaction"), ref, true},
		{"2.56.0, update-ref, reference-transaction switched off", "git version 2.56.0\n", hook("p", "reference-transaction") + "hook.p.enabled\nfalse\x00", ref, true},
	} {
		r := &runs{}
		g := bandGit(t, versioned(t, c.line, read(c.read)...), r)
		var vals []Value
		if c.v.Name == move.Name {
			vals = []Value{value(t, Path(), t.TempDir()), value(t, Path(), filepath.Join(t.TempDir(), "to"))}
		}
		_, err := g.Run(t.Context(), t.TempDir(), c.v, Input{Hooks: value(t, Path(), t.TempDir())}, vals...)
		want := []string{"config-hooks", "version", c.v.Name}
		if c.refused {
			want = want[:2]
			if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != HookConfig || nr.Found == "" {
				t.Errorf("%s: %v, want NotReady HookConfig with the version found", c.name, err)
			}
		} else if err != nil {
			t.Errorf("%s: %v, want the run", c.name, err)
		}
		if got := r.verbs(); !slices.Equal(got, want) {
			t.Errorf("%s: the runs were %q, want %q", c.name, got, want)
		}
	}
}

// hookCase is a verb of one row of hookRows, row, with what it runs on set up in a repository of
// its own: the folder it runs in, the verb and its values.
type hookCase struct {
	row   string
	setup func(t *testing.T) (dir string, v Verb, vals []Value)
}

// hookCases is a verb for each row of hookRows, and for worktree remove a caller's and
// RemoveWorktree's, each run in a repository of one commit (a.txt) whose configuration names the
// identity commit-tree takes: init into a new folder; config of a new key; hash-object -w of a.txt;
// commit-tree of HEAD's tree; ls-remote and clone of another such repository by its file:// url;
// update-ref and tag of HEAD; read-tree of HEAD; update-index --force-write-index --refresh;
// write-tree; status --porcelain; WorkDiffers of a.txt against HEAD; Snapshot with a.txt changed;
// fetch of another repository's HEAD into refs/heads/fetched; merge --ff-only of a branch a commit
// ahead, which adds b.txt; worktree add of a new tree, which makes its branch; worktree move and
// remove of a clean linked tree.
func hookCases() []hookCase {
	text := NewKind("text", func(string) error { return nil }, nil)
	caller := func(name string, transports []string, args ...Arg) Verb {
		return Verb{Name: name, Args: args, Max: maxListing, Writes: true, Transports: transports}
	}
	repo := func(t *testing.T) string {
		t.Helper()
		r := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		hostGit(t, r, "config", "user.name", "probe")
		hostGit(t, r, "config", "user.email", "probe@invalid")
		return r
	}
	rev := func(t *testing.T, r, name string) string {
		t.Helper()
		return strings.TrimSpace(hostGit(t, r, "rev-parse", name))
	}
	url := func(p string) string { return "file:///" + strings.TrimPrefix(slash(p), "/") }
	linked := func(t *testing.T, r string) string {
		t.Helper()
		w := filepath.Join(t.TempDir(), "w")
		hostGit(t, r, "worktree", "add", "-q", "--detach", w)
		return w
	}
	plain := func(row, name string, args ...string) hookCase {
		return hookCase{row, func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			return repo(t), caller(name, nil, words(args...)...), nil
		}}
	}
	return []hookCase{
		{"init", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			d := t.TempDir()
			return d, caller("probe-init", nil, Word("init"), Word("-q"), Slot(Path())), []Value{value(t, Path(), filepath.Join(d, "x"))}
		}},
		plain("config", "probe-config", "config", "probe.key", "v"),
		plain("hash-object", "probe-hash-object", "hash-object", "-w", "a.txt"),
		{"commit-tree", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			r := repo(t)
			return r, caller("probe-commit-tree", nil, words("commit-tree", "-m", "probe", rev(t, r, "HEAD^{tree}"))...), nil
		}},
		{"ls-remote", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			return repo(t), caller("probe-ls-remote", []string{"file"}, Word("ls-remote"), Slot(text)), []Value{value(t, text, url(repo(t)))}
		}},
		plain("update-ref", "probe-update-ref", "update-ref", "refs/heads/probe", "HEAD"),
		plain("tag", "probe-tag", "tag", "probe", "HEAD"),
		plain("read-tree", "probe-read-tree", "read-tree", "HEAD"),
		plain("update-index", "probe-update-index", "update-index", "--force-write-index", "--refresh"),
		plain("write-tree", "probe-write-tree", "write-tree"),
		plain("status", "probe-status", "status", "--porcelain"),
		{"diff", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			r := repo(t)
			return r, verbWorkDiffers(), []Value{value(t, OID(), rev(t, r, "HEAD")), value(t, treePath(), "a.txt")}
		}},
		{"stash create", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			r := repo(t)
			writeFile(t, filepath.Join(r, "a.txt"), "b\n", 0o600)
			return r, verbSnapshot(), nil
		}},
		{"fetch", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			return repo(t), caller("probe-fetch", []string{"file"}, Word("fetch"), Word("-q"), Slot(text), Word("+HEAD:refs/heads/fetched")), []Value{value(t, text, url(repo(t)))}
		}},
		{"merge --ff-only", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			r := repo(t)
			hostGit(t, r, "checkout", "-q", "-b", "ahead")
			writeFile(t, filepath.Join(r, "b.txt"), "b\n", 0o600)
			hostGit(t, r, "add", "b.txt")
			hostGit(t, r, "commit", "-q", "-m", "ahead")
			hostGit(t, r, "checkout", "-q", "-")
			return r, caller("probe-merge", nil, words("merge", "--ff-only", "-q", "ahead")...), nil
		}},
		{"clone", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			return t.TempDir(), caller("probe-clone", []string{"file"}, Word("clone"), Word("-q"), Word("--"), Slot(text), Slot(Path())),
				[]Value{value(t, text, url(repo(t))), value(t, Path(), filepath.Join(t.TempDir(), "c"))}
		}},
		{"worktree add", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			return repo(t), caller("probe-worktree-add", nil, Word("worktree"), Word("add"), Word("-q"), Word("--"), Slot(Path())), []Value{value(t, Path(), filepath.Join(t.TempDir(), "w"))}
		}},
		{"worktree move", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			r := repo(t)
			return r, caller("probe-worktree-move", nil, Word("worktree"), Word("move"), Word("--"), Slot(Path()), Slot(Path())),
				[]Value{value(t, Path(), linked(t, r)), value(t, Path(), filepath.Join(t.TempDir(), "m"))}
		}},
		{"worktree remove", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			r := repo(t)
			return r, caller("probe-worktree-remove", nil, Word("worktree"), Word("remove"), Word("--"), Slot(Path())), []Value{value(t, Path(), linked(t, r))}
		}},
		{"worktree remove", func(t *testing.T) (string, Verb, []Value) {
			t.Helper()
			r := repo(t)
			return r, verbRemoveWorktree(), []Value{value(t, Path(), linked(t, r))}
		}},
	}
}

// eventHooks is a home whose configuration, as a Git WithHome of it reads it (.gitconfig) and as
// gittest.Git of it does (gitconfig), names one hook for each of events, probe-<event>, each adding
// its event's name to mark and succeeding, and mark.
func eventHooks(t *testing.T, events ...string) (home, mark string) {
	t.Helper()
	home, dir := t.TempDir(), t.TempDir()
	mark = filepath.Join(dir, "mark")
	var config strings.Builder
	for _, e := range events {
		prog := filepath.Join(dir, e)
		writeFile(t, prog, fmt.Sprintf("#!/bin/sh\necho '%s' >> '%s'\ncat >/dev/null\nexit 0\n", e, slash(mark)), 0o700)
		fmt.Fprintf(&config, "[hook \"probe-%s\"]\n\tcommand = %s\n\tevent = %s\n", e, slash(prog), e)
	}
	for _, name := range []string{".gitconfig", "gitconfig"} {
		writeFile(t, filepath.Join(home, name), config.String(), 0o600)
	}
	return home, mark
}

// TestAHookOffItsVerbsRowRunsNoProgram: a real git's run of each hookCases verb through gitrun,
// where the account's configuration names a pre-commit and a pre-receive hook, leaves no mark of
// either, and runs on git 2.56 (hookExempt) and before 2.54, and is a *NotReady, HookConfig,
// on 2.54, 2.55 and past 2.56. Each verb whose row names an event, with a hook on that event in its
// place, is a *NotReady, HookConfig, on 2.54 and later, leaves no mark, and never starts.
// Planted failure: hookExempt answering false (the first), or true (the second).
//
// What it costs when this fails: the account's commit and push hooks, which none of these verbs
// fires, still refuse them on the gits whose table says so; or a hook on an event a verb fires runs
// on the caller's behalf.
func TestAHookOffItsVerbsRowRunsNoProgram(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)
	found, err := newGit(t, git, &runs{}).readVersion(t.Context(), git, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exempt := found.major == 2 && found.minor == 56
	for _, c := range hookCases() {
		t.Run(c.row+" off its row", func(t *testing.T) {
			t.Parallel()
			dir, v, vals := c.setup(t)
			home, mark := eventHooks(t, "pre-commit", "pre-receive")
			r := &runs{}
			_, err := newGit(t, git, r, WithHome(home)).Run(t.Context(), dir, v, Input{Hooks: value(t, Path(), t.TempDir())}, vals...)
			noMark(t, c.row, mark, err)
			nr, refused := errors.AsType[*NotReady](err)
			switch {
			case found.atLeast(2, 54) && !exempt && (!refused || nr.Reason != HookConfig):
				t.Errorf("%s on git %s: %v, want NotReady HookConfig", c.row, found.text, err)
			case (exempt || !found.atLeast(2, 54)) && err != nil:
				t.Errorf("%s on git %s: %v, want the run", c.row, found.text, err)
			}
		})
		if row := hookRows()[c.row]; len(row) > 0 {
			t.Run(c.row+" on its row", func(t *testing.T) {
				t.Parallel()
				dir, v, vals := c.setup(t)
				home, mark := eventHooks(t, row[0])
				r := &runs{}
				_, err := newGit(t, git, r, WithHome(home)).Run(t.Context(), dir, v, Input{Hooks: value(t, Path(), t.TempDir())}, vals...)
				noMark(t, c.row, mark, err)
				nr, refused := errors.AsType[*NotReady](err)
				switch {
				case found.atLeast(2, 54) && (!refused || nr.Reason != HookConfig):
					t.Errorf("%s with a %s hook on git %s: %v, want NotReady HookConfig", c.row, row[0], found.text, err)
				case found.atLeast(2, 54) && slices.Contains(r.verbs(), v.Name):
					t.Errorf("%s with a %s hook on git %s: the runs were %q, and the verb started", c.row, row[0], found.text, r.verbs())
				}
			})
		}
	}
}

// TestEachHookRowNamesEveryEventItsRunFires: each hookCases verb, run as plain git with gitrun's
// argv and environment but for the hook.<event>.enabled pins, where the account's configuration
// names a hook for every event of hookEvents(), succeeds and fires no event off its row of hookRows,
// on the git each system's tests run, and before 2.54, which runs no hook a configuration names,
// fires none. On 2.54 and later update-ref's run must fire reference-transaction and clone's
// post-checkout, so a run where the probe's programs leave no mark fails rather than passing with
// the table unchecked; the events that fired are logged, and test.yml prints them on a pass too.
// Planted failure: clone's row without post-checkout; and, apart, the probe's programs writing
// no mark.
//
// What it costs when this fails: a row leaves out an event its verb fires on this git, and
// hookExempt runs the verb where a hook the configuration names for that event fires, but for the
// hook.<event>.enabled pin alone.
func TestEachHookRowNamesEveryEventItsRunFires(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)
	found, err := newGit(t, git, &runs{}).readVersion(t.Context(), git, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range hookCases() {
		t.Run(fmt.Sprintf("%s %d", c.row, i), func(t *testing.T) {
			t.Parallel()
			dir, v, vals := c.setup(t)
			home, mark := eventHooks(t, hookEvents()...)
			g := newGit(t, git, &runs{}, WithHome(home))
			in := Input{Hooks: value(t, Path(), t.TempDir())}
			rest, err := fill(v, vals)
			if err != nil {
				t.Fatal(err)
			}
			env, err := g.env(v, in, dir)
			if err != nil {
				t.Fatal(err)
			}
			var args []string
			for k, all := 0, argv(v, in, rest, bandOf(found) == bandNoLazy); k < len(all); k++ {
				if all[k] == "-c" && k+1 < len(all) && strings.HasPrefix(all[k+1], "hook.") && strings.HasSuffix(all[k+1], ".enabled=false") {
					k++
					continue
				}
				args = append(args, all[k])
			}
			res, err := proc.Run(t.Context(), proc.Cmd{Path: git, Args: args, Dir: dir, Env: env, Timeout: time.Minute, MaxOutput: maxListing, Drain: drain})
			if err != nil || res.Code != 0 {
				t.Fatalf("%s: %v, exit %d: %s", c.row, err, res.Code, res.Stderr)
			}
			b, err := os.ReadFile(mark)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			fired := strings.Fields(string(b))
			t.Logf("%s on git %s fired %q", c.row, found.text, fired)
			row := hookRows()[c.row]
			if !found.atLeast(2, 54) {
				row = nil
			}
			if must := map[string]string{"update-ref": "reference-transaction", "clone": "post-checkout"}[c.row]; must != "" && row != nil && !slices.Contains(fired, must) {
				t.Errorf("%s on git %s fired %q, want %s among them: the probe's hooks left no mark", c.row, found.text, fired, must)
			}
			for _, e := range fired {
				if !slices.Contains(row, e) {
					t.Errorf("%s on git %s fired %s, which is off its row %q", c.row, found.text, e, row)
				}
			}
		})
	}
}
