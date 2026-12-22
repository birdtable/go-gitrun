package gitrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestAVerbThatCanWriteRunsOnlyWithWrites: without Writes, a subcommand off gitrun's read-only list,
// every config but gitrun's own closed verbs word for word, rev-list with --output or
// --show-signature, ls-files with --modified, cat-file with --filters, whole, cut short or with =,
// ls-files with -m alone or in a cluster, a word or a slot's fixed text holding %G, %(signature or
// %(*signature, for-each-ref's --sort by signature in each form git takes, and rev-list's --pretty
// or --format with %+G, %-G or "% G" or a name that is not one of git's own, whole and in lower
// case, are ErrUnknownVerb, and git is not
// started; each read-only subcommand, and gitrun's own config verb, runs without it, and each
// refused verb runs with Writes and a hooks folder, after the one version read a Writes verb's
// first run takes.
//
// What it costs when this fails: a caller's update-ref, tag or read-tree without Writes runs with
// no core.hooksPath, and the repository's reference-transaction or post-index-change hook runs a
// program of the repository's choosing; config -z a.b c --get sets a.b; rev-list --output empties
// a file of the caller's; ls-files -m runs the clean filter the repository's attributes name; a
// read checks a signature with whatever program the repository names.
func TestAVerbThatCanWriteRunsOnlyWithWrites(t *testing.T) {
	t.Parallel()
	// a subcommand with a caller's form runs in it; diff-tree, blame, merge-tree, stash, diff, archive and mktag have
	// none, and their own verbs are their readers' tests'
	forms := map[string][]Arg{
		"clone":    append(words("clone", "--", "x"), Slot(Path())),
		"worktree": append(words("worktree", "add", "--"), Slot(Path())),
		"merge":    words("merge", "--ff-only"),
	}
	var refused []Verb
	for _, sub := range subcommands() {
		if sub == "diff-tree" || sub == "blame" || sub == "merge-tree" || sub == "stash" || sub == "diff" || sub == "archive" || sub == "mktag" || slices.Contains(reads(), sub) {
			continue
		}
		args, ok := forms[sub]
		if !ok {
			args = words(sub)
		}
		refused = append(refused, Verb{Name: sub, Args: args, Max: maxStdout})
	}
	verb := func(sub string, args ...Arg) Verb {
		return Verb{Name: sub, Args: append([]Arg{Word(sub)}, args...), Max: maxStdout}
	}
	refused = append(refused,
		verb("config", Word("-z"), Word("a.b"), Word("c"), Word("--get")),
		verb("config", Word("--type=bool"), Word("a.b"), Word("true"), Word("--get")),
		verb("config", Word("a.b"), Word("c"), Word("--get")),
		verb("config", Word("--list")),
		verb("config", Word("--local"), Word("-z"), Word("--includes"), Word("--name-only"), Word("--get-regexp"), Word(`^(hook|include|includeif)\.`)),
		verb("config", Word("--local"), Word("-z"), Word("--get-all"), Word("core.hooksPath"), Word("/x")),
		verb("config", Word("--list"), Word("--show-scope")),
		verb("config", Word("--list"), Word("--show-scope"), Word("-z"), Word("a.b"), Word("c")),
		verb("config", Word("--list"), Word("--show-scope"), Joined("-z", Rev())),
		verb("config", Word("--get"), Word("a.b")),
		verb("config", Word("-z"), Word("--get-regexp"), Word(`^user\.`)),
		verb("config", Word("-z"), Word("--get-regexp"), Word(`^(extensions\.partialclone|remote\..+\.(promisor|partialclonefilter))$`), Word("x")),
		verb("config", Word("-z"), Word("--get-regexp"), Word(`^(extensions\.partialclone|remote\..+\.promisor)$`)),
		verb("config", Word("-z"), Word("--get-regexp"), Slot(Rev())),
		verb("rev-list", Word("--output=x"), Word("HEAD")),
		verb("rev-list", Word("--output"), Word("x"), Word("HEAD")),
		verb("rev-list", Word("--out"), Word("x"), Word("HEAD")),
		verb("rev-list", Joined("--output=", Path()), Word("HEAD")),
		verb("rev-list", Joined("--o", Rev()), Word("HEAD")),
		verb("rev-list", Joined("--outp", Rev()), Word("HEAD")),
		verb("rev-list", Word("--show-signature"), Word("HEAD")),
		verb("rev-list", Word("--show-sig"), Word("HEAD")),
		verb("rev-list", Joined("--sh", Rev()), Word("HEAD")),
		verb("rev-list", Word("--format=%G?"), Word("HEAD")),
		verb("rev-list", Word("--pretty=format:%H %GG"), Word("HEAD")),
		verb("rev-list", Joined("--format=%G", Rev()), Word("HEAD")),
		verb("for-each-ref", Word("--format=%(signature)")),
		verb("for-each-ref", Word("--format=%(signature:key)")),
		verb("for-each-ref", Joined("--format=%(signature", Rev())),
		verb("for-each-ref", Word("--format=%(*signature)")),
		verb("for-each-ref", Word("--format=%(*signature:grade)")),
		verb("for-each-ref", Joined("--format=%(*signature", Rev())),
		verb("rev-list", Word("--format=%+G?"), Word("HEAD")),
		verb("rev-list", Word("--format=%-G?"), Word("HEAD")),
		verb("rev-list", Word("--pretty=format:%H% G?"), Word("HEAD")),
		verb("rev-list", Joined("--format=%+G", Rev()), Word("HEAD")),
		verb("rev-list", Word("--pretty=custom"), Word("HEAD")),
		verb("rev-list", Word("--format=custom"), Word("HEAD")),
		verb("rev-list", Word("--pretty=mediu"), Word("HEAD")),
		verb("rev-list", Word("--pretty=RAW"), Word("HEAD")),
		verb("rev-list", Word("--pre=custom"), Word("HEAD")),
		verb("for-each-ref", Word("--sort=signature")),
		verb("for-each-ref", Word("--sort=-signature")),
		verb("for-each-ref", Word("--sort=*signature")),
		verb("for-each-ref", Word("--sort=-*signature")),
		verb("for-each-ref", Word("--sort=signature:grade")),
		verb("for-each-ref", Word("--sort=version:signature")),
		verb("for-each-ref", Word("--sort=-v:*signature:key")),
		verb("for-each-ref", Word("--so=signature")),
		verb("for-each-ref", Word("--sort"), Word("signature")),
		verb("for-each-ref", Word("--so"), Word("-*signature")),
		verb("for-each-ref", Joined("--sort=signature:", Rev())),
		verb("for-each-ref", Word("--sort"), Joined("signature:", Rev())),
		verb("ls-files", Word("-m")),
		verb("ls-files", Word("-dm")),
		verb("ls-files", Word("-mz")),
		verb("ls-files", Word("--modified")),
		verb("ls-files", Word("--mod")),
		verb("ls-files", Joined("-d", Rev())),
		verb("ls-files", Joined("--modi", Rev())),
		verb("cat-file", Word("--batch"), Word("--filters")),
		verb("cat-file", Word("--filt"), Word("HEAD:a")),
		verb("cat-file", Joined("--f", Rev()), Word("HEAD:a")),
	)
	// HookKeys' and FormatPretty's closed config reads one word off: each word dropped, cut short,
	// with = or negated, and --includes for HookKeys' --no-includes
	for _, own := range []Verb{verbHookKeys(), verbFormatPretty()} {
		for i, a := range own.Args {
			if i == 0 {
				continue
			}
			for _, w := range []string{"", a.word[:len(a.word)-1], a.word + "=x", "--no-" + strings.TrimLeft(a.word, "-")} {
				args := slices.Clone(own.Args)
				if w == "" {
					args = slices.Delete(args, i, i+1)
				} else {
					args[i] = Word(w)
				}
				refused = append(refused, Verb{Name: own.Name, Args: args, Max: maxStdout, Stdin: own.Stdin})
			}
		}
	}
	hookKeys := verbHookKeys()
	refused = append(refused, Verb{Name: hookKeys.Name, Args: slices.Concat(words("config", "-z", "--includes"), hookKeys.Args[3:]), Max: maxStdout, Stdin: true})
	allowed := []Verb{
		{Name: "config-hook-keys", Args: verbHookKeys().Args, Max: maxListing, Stdin: true},
		{Name: "config-format-pretty", Args: verbFormatPretty().Args, Max: maxStdout},
		{Name: "config-promisor", Args: verbPromisor().Args, Max: maxStdout},
		{Name: "config-programs", Args: verbPrograms().Args, Max: maxListing},
		{Name: "config-remote-urls", Args: verbRemoteURLs().Args, Max: maxStdout},
		{Name: "worktree-list", Args: verbWorktrees().Args, Max: maxStdout},
		verb("rev-list", Word("--objects"), Word("--"), Slot(Rev())),
		verb("rev-list", Joined("^", Rev())),
		verb("rev-list", Word("--format=%H %P %g"), Word("HEAD")),
		verb("cat-file", Word("--batch-check"), Word("--follow-symlinks")),
		verb("cat-file", Joined("HEAD:", Rev())),
		verb("for-each-ref", Joined("--format=", Rev())),
		verb("for-each-ref", Word("--format=%(refname) %(objectname)")),
		verb("for-each-ref", Word("--sort=-committerdate")),
		verb("for-each-ref", Word("--sort"), Word("version:refname")),
		verb("for-each-ref", Word("--sort"), Slot(Rev())),
		verb("for-each-ref", Word("--sort=refname"), Word("signature")),
		verb("rev-list", Word("--pretty"), Word("HEAD")),
		verb("rev-list", Word("--pretty="), Word("HEAD")),
		verb("rev-list", Word("--pretty=format:custom"), Word("HEAD")),
		verb("rev-list", Word("--pretty=tformat:custom"), Word("HEAD")),
		verb("rev-list", Word("HEAD"), Word("--"), Word("50% Growth")),
		verb("ls-files", Word("-sz")),
		verb("ls-files", Word("--deleted")),
		verb("ls-files", Word("--format=%(path)")),
	}
	for _, sub := range reads() {
		allowed = append(allowed, Verb{Name: sub, Args: words(sub), Max: maxStdout})
	}
	for _, name := range []string{"raw", "medium", "short", "email", "mboxrd", "fuller", "full", "oneline", "reference"} {
		allowed = append(allowed, verb("rev-list", Word("--pretty="+name), Word("HEAD")), verb("rev-list", Word("--format="+name), Word("HEAD")))
	}
	for _, args := range append(scopeVerbs(), verbHooksPaths().Args) {
		allowed = append(allowed, Verb{Name: "config-scope", Args: args, Max: maxStdout})
	}
	vals := func(v Verb) []Value {
		var out []Value
		for _, a := range v.Args {
			switch {
			case !a.slot:
			case a.kind == Path():
				out = append(out, value(t, Path(), t.TempDir()))
			default:
				out = append(out, value(t, Rev(), "main"))
			}
		}
		return out
	}
	path, log := logged(t)
	r := &runs{}
	g := newGit(t, path, r)
	dir := t.TempDir()
	for _, v := range refused {
		if _, err := g.Run(t.Context(), dir, v, Input{}, vals(v)...); !errors.Is(err, ErrUnknownVerb) {
			t.Errorf("%q without Writes: %v, want ErrUnknownVerb", argText(v), err)
		}
	}
	startedNothing(t, "a verb that can write, without Writes", log, r)
	hooks := Input{Hooks: value(t, Path(), t.TempDir())}
	for _, v := range refused {
		v.Writes = true
		if _, err := g.Run(t.Context(), dir, v, hooks, vals(v)...); err != nil {
			t.Errorf("%q with Writes: %v", argText(v), err)
		}
	}
	for _, v := range allowed {
		if _, err := g.Run(t.Context(), dir, v, Input{}, vals(v)...); err != nil {
			t.Errorf("%q without Writes: %v", argText(v), err)
		}
	}
	want := 2*len(refused) + len(allowed)
	for _, v := range refused {
		if writesIndex(v) {
			want++
		}
	}
	if got := len(r.list()); got != want {
		t.Errorf("%d runs were seen, want %d: a hook read and the verb for each Writes verb, a filter read besides for each that writes an index, and each other verb", got, want)
	}
}

// TestAProgramTheRepositoryNamesForItselfIsRefusedForEveryVerb: cat-file with --textconv, tag
// with --trailer and init with --template or --no-template, whole, cut short or with =, or at a
// slot a value could complete to one, are ErrUnknownVerb with Writes and without, held refusing
// them, and git is not started.
//
// What it costs when this fails: cat-file --textconv runs the program the repository's
// diff.<driver>.textconv names for a path its attributes give that driver, tag --trailer runs the
// shell line its trailer.<key>.cmd names, and init --template copies a folder's config, hooks among
// it, past the empty one gitrun gives; each key's name is the repository's own, so no pin of
// gitrun's can stand over it, and a Writes verb runs more than filters and a transport's program.
func TestAProgramTheRepositoryNamesForItselfIsRefusedForEveryVerb(t *testing.T) {
	t.Parallel()
	verb := func(sub string, args ...Arg) Verb {
		return Verb{Name: sub, Args: append([]Arg{Word(sub)}, args...), Max: maxStdout}
	}
	path, log := logged(t)
	r := &runs{}
	g := newGit(t, path, r)
	hooks := Input{Hooks: value(t, Path(), t.TempDir())}
	for _, c := range []struct {
		v    Verb
		vals []Value
	}{
		{verb("cat-file", Word("--textconv"), Word("HEAD:a")), nil},
		{verb("cat-file", Word("--text"), Word("HEAD:a")), nil},
		{verb("cat-file", Word("--te"), Word("HEAD:a")), nil},
		{verb("cat-file", Word("--t"), Word("HEAD:a")), nil},
		{verb("cat-file", Word("--batch"), Word("--textconv")), nil},
		{verb("cat-file", Joined("--tex", Rev()), Word("HEAD:a")), []Value{value(t, Rev(), "tconv")}},
		{verb("tag", Word("-a"), Word("-m"), Word("x"), Word("--trailer"), Word("a=b"), Word("v1")), nil},
		{verb("tag", Word("-a"), Word("-m"), Word("x"), Word("--trailer=a=b"), Word("v1")), nil},
		{verb("tag", Word("-a"), Word("-m"), Word("x"), Word("--trai"), Word("a=b"), Word("v1")), nil},
		{verb("tag", Word("-a"), Word("-m"), Word("x"), Joined("--tr", Rev()), Word("v1")), []Value{value(t, Rev(), "ailer=a")}},
		{verb("init", Word("-q"), Word("--template=/t"), Word("x")), nil},
		{verb("init", Word("-q"), Word("--template"), Word("/t"), Word("x")), nil},
		{verb("init", Word("-q"), Word("--tem"), Word("/t"), Word("x")), nil},
		{verb("init", Word("-q"), Joined("--te", Rev()), Word("x")), []Value{value(t, Rev(), "mplate")}},
		{verb("init", Word("-q"), Word("--no-template"), Word("x")), nil},
		{verb("init", Word("-q"), Word("--no-te"), Word("x")), nil},
		{verb("init", Word("-q"), Word("--no-t"), Word("x")), nil},
		{verb("init", Word("-q"), Joined("--no-", Rev()), Word("x")), []Value{value(t, Rev(), "template")}},
	} {
		if _, err := g.Run(t.Context(), t.TempDir(), c.v, Input{}, c.vals...); !errors.Is(err, ErrUnknownVerb) {
			t.Errorf("%q without Writes: %v, want ErrUnknownVerb", argText(c.v), err)
		}
		c.v.Writes = true
		if err := held(c.v); !errors.Is(err, ErrUnknownVerb) {
			t.Errorf("%q with Writes, held: %v, want ErrUnknownVerb", argText(c.v), err)
		}
		if _, err := g.Run(t.Context(), t.TempDir(), c.v, hooks, c.vals...); !errors.Is(err, ErrUnknownVerb) {
			t.Errorf("%q with Writes: %v, want ErrUnknownVerb", argText(c.v), err)
		}
	}
	startedNothing(t, "a program the repository names for itself", log, r)
}

// TestUnderWritesNoHookOfTheRepositoryRuns: a real git, run through gitrun with Writes and an empty
// hooks folder, runs neither a hook in the repository's .git/hooks nor one in a folder its own
// core.hooksPath names, for each subcommand that runs one: update-ref, tag and fetch
// (reference-transaction), read-tree and update-index (post-index-change). Each hook does run when
// Input.Hooks is the folder that holds it, so the row would see one that ran.
//
// What it costs when this fails: a repository the caller does not own runs a program of its own
// choosing on the caller's account when the caller updates a ref or writes an index in it.
func TestUnderWritesNoHookOfTheRepositoryRuns(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})
	writes := func(name string, args ...string) Verb {
		return Verb{Name: name, Args: words(args...), Max: maxStdout, Writes: true}
	}
	fetch := writes("fetch", "fetch", "--quiet", ".", "+HEAD:refs/heads/fetched")
	fetch.Transports = []string{"file"}
	verbs := []Verb{
		writes("update-ref", "update-ref", "refs/heads/probe", "HEAD"),
		writes("tag", "tag", "probe", "HEAD"),
		fetch,
		writes("read-tree", "read-tree", "HEAD"),
		writes("update-index", "update-index", "--force-write-index", "--refresh"),
	}
	for _, where := range []string{".git/hooks", "core.hooksPath"} {
		for _, v := range verbs {
			for _, own := range []bool{false, true} {
				repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
				planted := filepath.Join(repo, ".git", "hooks")
				if where == "core.hooksPath" {
					planted = t.TempDir()
					plantConfig(t, repo, planted)
				}
				mark := filepath.Join(t.TempDir(), "ran")
				plantHooks(t, planted, mark)
				hooks := value(t, Path(), t.TempDir())
				if own {
					hooks = value(t, Path(), planted)
				}
				if _, err := g.Run(t.Context(), repo, v, Input{Hooks: hooks}); err != nil {
					t.Fatalf("%s, hooks in %s: %v", v.Name, where, err)
				}
				b, err := os.ReadFile(mark)
				if ran := err == nil; ran != own {
					t.Errorf("%s, hooks in %s, Input.Hooks the hooks' own folder %t: a hook ran %t (%q), want %t", v.Name, where, own, ran, b, own)
				}
			}
		}
	}
}

// plantHooks writes reference-transaction and post-index-change hooks in dir, each adding its name
// to mark.
func plantHooks(t *testing.T, dir, mark string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"reference-transaction", "post-index-change"} {
		body := fmt.Sprintf("#!/bin/sh\necho %s >> '%s'\n", name, filepath.ToSlash(mark))
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

// plantConfig sets repo's own core.hooksPath to dir, in its .git/config.
func plantConfig(t *testing.T, repo, dir string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(repo, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(f, "[core]\n\thooksPath = %s\n", filepath.ToSlash(dir)); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// argText is v's arguments as a failure names them: each word, and each slot as its fixed text
// before <kind>.
func argText(v Verb) string {
	out := make([]string, len(v.Args))
	for i, a := range v.Args {
		out[i] = a.word
		if a.slot {
			out[i] = a.pre + "<slot>"
		}
	}
	return strings.Join(out, " ")
}
