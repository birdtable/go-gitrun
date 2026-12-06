package gittest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEachSetupHelperRunsNoProgramTheRepositoryNames: three repositories, a work repository by Init,
// a bare remote by InitBare and a non-bare one by Init, each hold a hook for every event in their
// hooks folder, a hook.<name>.command for every event, an uploadpack.packObjectsHook, a file system
// monitor, an editor, a sequence editor, a signing program with commit and tag signing on, merge's
// check of signatures, and a diff.external, each the one program that leaves a mark; the work
// repository's remote also names it as its receive-pack and upload-pack. Each setup helper then runs
// in turn, and none leaves a mark: commits, a mode, a removal, a branch and its checkout, a merge,
// both kinds of tag, a config value, a remote, a push to each remote, a clone and a shallow clone,
// a work tree and a detached HEAD. Each does its work: the push lands, the mode is 100755, the
// merge has two parents, the tag is annotated, the shallow clone is shallow.
//
// What it costs when this fails: a test of hatch's sets up its repository with a helper and a hook
// or program the test planted, to show the product does not run it, runs during the setup, so the
// test shows a mark the product did not leave; or a remote's pre-receive hook a test planted for
// the product's push runs on the setup's push.
func TestEachSetupHelperRunsNoProgramTheRepositoryNames(t *testing.T) {
	t.Parallel()
	prog, mark := markProgram(t)
	work, remote, nonBare := filepath.Join(t.TempDir(), "work"), filepath.Join(t.TempDir(), "remote.git"), filepath.Join(t.TempDir(), "non-bare")
	Init(t, work)
	InitBare(t, remote)
	Init(t, nonBare)
	for _, gitDir := range []string{filepath.Join(work, ".git"), remote, filepath.Join(nonBare, ".git")} {
		plantPrograms(t, gitDir, prog)
	}

	Write(t, work, map[string]string{"a.txt": "a\n", "b.txt": "b\n", ".gitattributes": "* diff=marked\n"})
	first := Commit(t, work, "first")
	SetExec(t, work, "a.txt", true)
	Remove(t, work, "b.txt")
	Commit(t, work, "a.txt executable, b.txt gone")
	Branch(t, work, "side", "")
	Checkout(t, work, "side")
	Write(t, work, map[string]string{"side.txt": "side\n"})
	Commit(t, work, "on side")
	Checkout(t, work, "main")
	Write(t, work, map[string]string{"main.txt": "main\n"})
	Commit(t, work, "on main")
	merged := Merge(t, work, "side", "merge side")
	Tag(t, work, "light", "", "")
	Tag(t, work, "annotated", "an annotated tag", first)
	SetConfig(t, work, "a.b", "c")
	AddRemote(t, work, "origin", remote)
	appendTo(t, filepath.Join(work, ".git", "config"), "[remote \"origin\"]\n\treceivepack = "+quoted(filepath.ToSlash(prog))+
		"\n\tuploadpack = "+quoted(filepath.ToSlash(prog))+"\n")
	Push(t, work, "origin", "main:main")
	Push(t, work, nonBare, "main:refs/heads/pushed")
	clone, shallow := filepath.Join(t.TempDir(), "clone"), filepath.Join(t.TempDir(), "shallow")
	Clone(t, remote, clone, 0)
	Clone(t, remote, shallow, 1)
	AddWorktree(t, work, filepath.Join(t.TempDir(), "tree"), "side")
	Detach(t, work, first)

	if b, err := os.ReadFile(mark); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a setup helper ran the repository's program (%q, %v)", b, err)
	}
	env := Git(t.TempDir())
	for _, c := range []struct{ dir, rev string }{{remote, "main"}, {nonBare, "pushed"}, {clone, "HEAD"}, {shallow, "HEAD"}} {
		if got := must(t, env, c.dir, "rev-parse", c.rev); got != merged {
			t.Errorf("%s's %s is %s, and want the merge %s", c.dir, c.rev, got, merged)
		}
	}
	for _, c := range []struct{ dir, want string }{{clone, "false"}, {shallow, "true"}} {
		if got := must(t, env, c.dir, "rev-parse", "--is-shallow-repository"); got != c.want {
			t.Errorf("%s is shallow: %s, and want %s", c.dir, got, c.want)
		}
	}
	for args, want := range map[string]string{
		"ls-tree --format=%(objectmode) main a.txt": "100755",
		"ls-tree --name-only main b.txt":            "",
		"rev-parse " + merged + "^2":                must(t, env, work, "rev-parse", "side"),
		"cat-file -t annotated":                     "tag",
		"rev-parse annotated^{commit}":              first,
		"rev-parse light":                           merged,
		"config --local --get a.b":                  "c",
		"rev-parse HEAD":                            first,
	} {
		if got := must(t, env, work, strings.Fields(args)...); got != want {
			t.Errorf("git %s in the work repository: %q, and want %q", args, got, want)
		}
	}
}

// Each repository gittest makes, by Repo, Init, InitBare and Clone at depth 0 and at depth 1, holds
// gc.auto 0 and maintenance.auto false in its own configuration file.
//
// What it costs when this fails: a test's own git in that repository starts git's background
// maintenance, which takes and drops maintenance.lock there, so a copy of the folder fails on a file
// that went between its walk and its stat, and the maintenance outlives the test and writes in a
// TempDir its cleanup is removing.
func TestEachRepositoryGittestMakesHoldsNoMaintenance(t *testing.T) {
	t.Parallel()
	from := Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	for name, config := range map[string]func(t *testing.T) string{
		"Repo": func(*testing.T) string { return filepath.Join(from, ".git", "config") },
		"Init": func(t *testing.T) string {
			t.Helper()
			dir := filepath.Join(t.TempDir(), "work")
			Init(t, dir)
			return filepath.Join(dir, ".git", "config")
		},
		"InitBare": func(t *testing.T) string {
			t.Helper()
			dir := filepath.Join(t.TempDir(), "remote.git")
			InitBare(t, dir)
			return filepath.Join(dir, "config")
		},
		"Clone at depth 0": func(t *testing.T) string {
			t.Helper()
			dir := filepath.Join(t.TempDir(), "clone")
			Clone(t, from, dir, 0)
			return filepath.Join(dir, ".git", "config")
		},
		"Clone at depth 1": func(t *testing.T) string {
			t.Helper()
			dir := filepath.Join(t.TempDir(), "shallow")
			Clone(t, from, dir, 1)
			return filepath.Join(dir, ".git", "config")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			holdsNoMaintenance(t, config(t))
		})
	}
}

// What it costs when this fails: a value that starts with - reaches git as an option, so a helper
// deletes a branch, aborts a merge, or names a program as its upload-pack, where the test meant a
// name; or a message, a value of the test's, that starts with - is refused, or read as an option.
// Serial: it puts a stand-in git first on PATH with t.Setenv.
func TestASetupValueThatStartsWithADashFailsTheTest(t *testing.T) {
	work, other := filepath.Join(t.TempDir(), "work"), filepath.Join(t.TempDir(), "other")
	Init(t, work)
	Init(t, other)
	Write(t, work, map[string]string{"a.txt": "a\n"})
	Commit(t, work, "-m a message that starts with a dash")
	Branch(t, work, "side", "")
	Checkout(t, work, "side")
	Write(t, work, map[string]string{"b.txt": "b\n"})
	Commit(t, work, "b")
	Checkout(t, work, "main")
	Write(t, work, map[string]string{"c.txt": "c\n"})
	Commit(t, work, "c")
	Merge(t, work, "side", "--no-commit")
	Tag(t, work, "t", "-a a tag message", "")
	SetConfig(t, work, "a.b", "--global")
	env := Git(t.TempDir())
	for args, want := range map[string]string{
		"log -1 --format=%s main^2~1":                           "-m a message that starts with a dash",
		"log -1 --format=%s main":                               "--no-commit",
		"for-each-ref --format=%(contents:subject) refs/tags/t": "-a a tag message",
		"config --local --get a.b":                              "--global",
	} {
		if got := must(t, env, work, strings.Fields(args)...); got != want {
			t.Errorf("git %s: %q, and want the value with its dash, %q", args, got, want)
		}
	}

	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"git", "git.exe"} { // the name Unix looks up, and the one Windows does
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")) // the stand-in first: a git a helper starts leaves its file
	tree := filepath.Join(t.TempDir(), "tree")
	for name, call := range map[string]func(*fatalTB){
		"Init's folder":                          func(tb *fatalTB) { Init(tb, "-q") },
		"InitBare's relative folder":             func(tb *fatalTB) { InitBare(tb, "remote.git") },
		"Branch's name":                          func(tb *fatalTB) { Branch(tb, work, "-D", "") },
		"Branch's rev":                           func(tb *fatalTB) { Branch(tb, work, "x", "--all") },
		"Branch's name with a line break":        func(tb *fatalTB) { Branch(tb, work, "a\nb", "") },
		"Checkout's rev":                         func(tb *fatalTB) { Checkout(tb, work, "-b") },
		"Detach's rev":                           func(tb *fatalTB) { Detach(tb, work, "--orphan=x") },
		"Tag's name":                             func(tb *fatalTB) { Tag(tb, work, "-d", "", "") },
		"Tag's rev":                              func(tb *fatalTB) { Tag(tb, work, "x", "m", "--contains") },
		"Merge's rev":                            func(tb *fatalTB) { Merge(tb, work, "--abort", "m") },
		"Merge's message with a NUL":             func(tb *fatalTB) { Merge(tb, work, "side", "a\x00b") },
		"SetConfig's key":                        func(tb *fatalTB) { SetConfig(tb, work, "--global", "x") },
		"SetConfig's key with a carriage return": func(tb *fatalTB) { SetConfig(tb, work, "a.b\rc", "x") },
		"AddRemote's name":                       func(tb *fatalTB) { AddRemote(tb, work, "-f", other) },
		"AddRemote's url":                        func(tb *fatalTB) { AddRemote(tb, work, "o", "--upload-pack=x") },
		"Clone's from":                           func(tb *fatalTB) { Clone(tb, "--upload-pack=x", tree, 0) },
		"Clone's relative from":                  func(tb *fatalTB) { Clone(tb, "work", tree, 1) },
		"Clone's relative to":                    func(tb *fatalTB) { Clone(tb, work, "tree", 0) },
		"Push's remote":                          func(tb *fatalTB) { Push(tb, work, "--receive-pack=x", "main") },
		"Push's refspec":                         func(tb *fatalTB) { Push(tb, work, other, "--all") },
		"AddWorktree's path":                     func(tb *fatalTB) { AddWorktree(tb, work, "-f", "main") },
		"AddWorktree's rev":                      func(tb *fatalTB) { AddWorktree(tb, work, tree, "--orphan") },
		"Remove's path":                          func(tb *fatalTB) { Remove(tb, work, "a.txt", "-r") },
		"SetExec's path":                         func(tb *fatalTB) { SetExec(tb, work, "--chmod=-x", true) },
	} {
		ft := &fatalTB{TB: t}
		done := make(chan struct{})
		go func() {
			defer close(done)
			call(ft)
		}()
		<-done
		if !ft.failed || !strings.Contains(ft.msg, "no git was run") {
			t.Errorf("%s: failed %v, %q, and want the test failed before git starts", name, ft.failed, ft.msg)
		}
	}
	ft := &fatalTB{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		Write(ft, work, map[string]string{"../x": ""})
	}()
	<-done
	if !ft.failed {
		t.Error("Write took a path out of its folder")
	}
	if _, err := os.Stat(filepath.Join(dir, standInRan)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a helper given a refused value started git: %v", err)
	}
}

// markProgram is a shell program, which git runs as a hook, a command, an editor or a transport,
// that adds a line to mark each time it runs and exits 0, so the run goes on and the mark is what
// shows it.
func markProgram(t *testing.T) (prog, mark string) {
	t.Helper()
	dir := t.TempDir()
	prog, mark = filepath.Join(dir, "prog"), filepath.Join(dir, "mark")
	body := "#!/bin/sh\necho \"$0 $*\" >> " + quoted(filepath.ToSlash(mark)) + "\nexit 0\n"
	if err := os.WriteFile(prog, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return prog, mark
}

// plantPrograms puts, in the git folder gitDir, prog as the hook of every event in its hooks folder
// and as every program its configuration can name that a setup helper might start: a
// hook.<name>.command for every event, uploadpack.packObjectsHook, core.fsmonitor, both editors,
// gpg.program with commit and tag signing on, merge.verifySignatures, diff.external and the textconv
// of a diff driver.
func plantPrograms(t *testing.T, gitDir, prog string) {
	t.Helper()
	hooks := filepath.Join(gitDir, "hooks")
	if err := os.MkdirAll(hooks, 0o750); err != nil {
		t.Fatal(err)
	}
	p := quoted(filepath.ToSlash(prog))
	body, err := os.ReadFile(prog)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("[hook \"planted\"]\n\tcommand = " + p + "\n")
	for _, e := range hookEvents() {
		if err := os.WriteFile(filepath.Join(hooks, e), body, 0o700); err != nil {
			t.Fatal(err)
		}
		b.WriteString("\tevent = " + e + "\n")
	}
	b.WriteString("[uploadpack]\n\tpackObjectsHook = " + p + "\n[core]\n\tfsmonitor = " + p + "\n\teditor = " + p +
		"\n[sequence]\n\teditor = " + p + "\n[gpg]\n\tprogram = " + p + "\n[commit]\n\tgpgSign = true\n" +
		"[tag]\n\tgpgSign = true\n\tforceSignAnnotated = true\n[merge]\n\tverifySignatures = true\n" +
		"[diff]\n\texternal = " + p + "\n[diff \"marked\"]\n\ttextconv = " + p + "\n")
	appendTo(t, filepath.Join(gitDir, "config"), b.String())
}

// appendTo appends s to the file at p.
func appendTo(t *testing.T, p, s string) {
	t.Helper()
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
