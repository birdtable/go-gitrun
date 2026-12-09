package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/birdtable/go-testkit/fake"
)

// TestAGitUpgradedInPlaceHasItsHookKeysRead: one path, under one Git, is a git 2.53 and then a git
// 2.56, and the configuration names a hook on an event update-ref fires: by its files replaced by rename, as a package manager
// replaces them; by its steps file alone replaced, so the program's file is the one stat'ed before;
// and as a launcher, whose files stay as they were while the git it starts moves on, as macOS's
// /usr/bin/git does. The Writes verb run after is refused, HookConfig, 2.56.0 found, by a hook read
// and a version read run before it.
//
// What it costs when this fails: the version read for the path before is kept, so 2.56's hook keys
// are never read, and a write runs a hook the repository's configuration names.
func TestAGitUpgradedInPlaceHasItsHookKeysRead(t *testing.T) {
	t.Parallel()
	write := Verb{Name: "update-ref", Args: words("update-ref", "refs/heads/x", oid), Max: maxStdout, Writes: true}
	named := []fake.Step{fake.OutBytes([]byte("hook.probe.command\n/bin/probe\x00hook.probe.event\nreference-transaction\x00"))}
	// moved renames the files of upgraded, all or the steps file alone, over path's.
	moved := func(path, upgraded string, stepsOnly bool) func() {
		return func() {
			entries, err := os.ReadDir(filepath.Dir(upgraded))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if stepsOnly && filepath.Ext(e.Name()) != ".fake" {
					continue
				}
				if err := os.Rename(filepath.Join(filepath.Dir(upgraded), e.Name()), filepath.Join(filepath.Dir(path), e.Name())); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	files := versioned(t, "git version 2.53.2\n", named...)
	steps := versioned(t, "git version 2.53.2\n", named...)
	behind := filepath.Join(t.TempDir(), "2.56")
	launcher := standIn(t,
		fake.IfExists(behind, []fake.Step{fake.When("* version", fake.Out("git version 2.56.0\n"))}, nil),
		fake.When("* version", fake.Out("git version 2.53.2\n")),
		fake.When("* config -z --get-regexp *", named...),
		fake.PrintArgs())
	for _, c := range []struct {
		name    string
		path    string
		upgrade func()
	}{
		{"its files replaced", files, moved(files, versioned(t, "git version 2.56.0\n", named...), false)},
		{"its steps file alone replaced", steps, moved(steps, versioned(t, "git version 2.56.0\n", named...), true)},
		{"a launcher, the git it starts moved on", launcher, func() { writeFile(t, behind, "", 0o600) }},
	} {
		r := &runs{}
		g := newGit(t, c.path, r)
		if _, err := g.Run(t.Context(), t.TempDir(), write, Input{Hooks: value(t, Path(), t.TempDir())}); err != nil {
			t.Fatalf("%s: the write on 2.53.2: %v, want a run", c.name, err)
		}
		c.upgrade()
		_, err := g.Run(t.Context(), t.TempDir(), write, Input{Hooks: value(t, Path(), t.TempDir())})
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != HookConfig || nr.Found != "2.56.0" {
			t.Errorf("%s: the write after the upgrade to 2.56.0: %v, want NotReady HookConfig with 2.56.0 found", c.name, err)
		}
		if got, want := r.verbs(), []string{"config-hooks", "version", "update-ref", "config-hooks", "version"}; !slices.Equal(got, want) {
			t.Errorf("%s: the runs were %q, want %q", c.name, got, want)
		}
	}
}

// TestTheBandsFileIsTheSameOnlyUnchanged: the file the version was read from is the same only when
// it is one file, of one size and one modification time; and never when either was not stat'ed.
//
// What it costs when this fails: a git rewritten in place, or replaced by a file of the same size
// and time, keeps the version read before; or the version is read for every run.
func TestTheBandsFileIsTheSameOnlyUnchanged(t *testing.T) {
	t.Parallel()
	stat := func(f string) os.FileInfo {
		t.Helper()
		fi, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		return fi
	}
	file := func(data string) (string, os.FileInfo) {
		t.Helper()
		f := filepath.Join(t.TempDir(), "git")
		if err := os.WriteFile(f, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return f, stat(f)
	}
	at := func(f string, fi os.FileInfo) os.FileInfo {
		t.Helper()
		if err := os.Chtimes(f, fi.ModTime(), fi.ModTime()); err != nil {
			t.Fatal(err)
		}
		return stat(f)
	}
	f, before := file("2.53")
	if !sameFile(stat(f), before) {
		t.Error("the file unchanged is not the same")
	}
	if sameFile(nil, before) || sameFile(before, nil) {
		t.Error("a file not stat'ed is the same")
	}
	other, _ := file("2.56")
	if sameFile(at(other, before), before) {
		t.Error("another file of the same size and time is the same")
	}
	if err := os.WriteFile(f, []byte("2.56.0"), 0o600); err != nil {
		t.Fatal(err)
	}
	if sameFile(at(f, before), before) {
		t.Error("the file rewritten to another size, at the same time, is the same")
	}
	g, before := file("2.53")
	if err := os.Chtimes(g, before.ModTime(), before.ModTime().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if sameFile(stat(g), before) {
		t.Error("the file of the same size at another time is the same")
	}
}
