package gitrun

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// TestHookKeysNamesEachHookKeyOfTheFile: HookKeys of a file answers each hook, include and
// includeIf key it sets, as git config --name-only prints it (the section and variable in lower
// case, a subsection as written, one with a dot in it whole), in the file's order, a key set twice
// twice, and no other key; an include key beside a hook key is answered, and the file it names,
// which sets a hook key, is not read. A file that sets none is an empty list. A missing file is a
// *fs.PathError matching fs.ErrNotExist; a link, a folder and a file past 64 KiB are a *Failed,
// and a relative path an error, each with nothing run; a key holding an escape sequence is a
// *Failed. What config prints that the read does not ask for is refused.
//
// What it costs when this fails: hatch's arm reads a global configuration as setting no hook
// while git, following its include or reading a key HookKeys left out, runs one beside the armed
// hooks; or a key's escape sequence reaches the person's terminal in hatch's report.
func TestHookKeysNamesEachHookKeyOfTheFile(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)
	dir := t.TempDir()
	included := filepath.Join(dir, "included")
	writeFile(t, included, "[hook \"inc\"]\n\tcommand = /bin/inc\n", 0o600)
	file := func(name, body string) string {
		p := filepath.Join(dir, name)
		writeFile(t, p, body, 0o600)
		return p
	}
	for _, c := range []struct {
		name, body string
		want       []string
	}{
		{
			"hook, include and includeIf keys among others",
			"[user]\n\tname = a\n[hook \"x\"]\n\tcommand = /bin/a\n\tevent = pre-commit\n[core]\n\thooksPath = /h\n" +
				"[hook \"Y.Z\"]\n\tEvent = pre-push\n[include]\n\tpath = " + slash(included) + "\n" +
				"[includeIf \"gitdir:/x/\"]\n\tpath = /y\n[hook \"x\"]\n\tevent = post-commit\n",
			[]string{"hook.x.command", "hook.x.event", "hook.Y.Z.event", "include.path", "includeif.gitdir:/x/.path", "hook.x.event"},
		},
		{"an include beside a hook key", "[include]\n\tpath = " + slash(included) + "\n[hook \"a\"]\n\tcommand = /bin/a\n", []string{"include.path", "hook.a.command"}},
		{"no such key", "[user]\n\tname = a\n[hooks]\n\tx = y\n[core]\n\thooksPath = /h\n", []string{}},
		{"an empty file", "", []string{}},
	} {
		r := &runs{}
		got, err := newGit(t, git, r).HookKeys(t.Context(), file(strings.ReplaceAll(c.name, " ", "-"), c.body))
		if err != nil || !slices.Equal(got, c.want) || got == nil {
			t.Errorf("HookKeys of %s: %q, %v, want %q (never nil)", c.name, got, err, c.want)
		}
		if !slices.Equal(r.verbs(), []string{"config-hook-keys"}) {
			t.Errorf("HookKeys of %s ran %q, want the config read alone", c.name, r.verbs())
		}
	}

	r := &runs{}
	g := newGit(t, git, r)
	if got, err := g.HookKeys(t.Context(), file("escape", "[hook \"a\x1b[31mb\"]\n\tcommand = /bin/a\n")); !isFailed(err) {
		t.Errorf("HookKeys of a key holding an escape sequence: %q, %v, want a *Failed", got, err)
	}
	r = &runs{}
	g = newGit(t, git, r)
	missing := filepath.Join(dir, "missing")
	if got, err := g.HookKeys(t.Context(), missing); !errors.Is(err, fs.ErrNotExist) || !isPathError(err) {
		t.Errorf("HookKeys of a missing file: %q, %v, want a *fs.PathError matching fs.ErrNotExist", got, err)
	}
	big := file("big", "[user]\n\tname = "+strings.Repeat("a", maxConfigFile)+"\n")
	folder := filepath.Join(dir, "folder")
	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{"a folder": folder, "a file past 64 KiB": big} {
		if got, err := g.HookKeys(t.Context(), p); !isFailed(err) {
			t.Errorf("HookKeys of %s: %q, %v, want a *Failed", name, got, err)
		}
	}
	if got, err := g.HookKeys(t.Context(), "config"); err == nil {
		t.Errorf("HookKeys of a relative path: %q, want an error", got)
	}
	if got := r.verbs(); len(got) > 0 {
		t.Errorf("HookKeys of a file it does not read ran %q", got)
	}
	t.Run("a link", func(t *testing.T) {
		t.Parallel()
		target, linked := filepath.Join(dir, "target"), filepath.Join(dir, "linked")
		writeFile(t, target, "[hook \"a\"]\n\tcommand = /bin/a\n", 0o600)
		testenv.Link(t, target, linked)
		r := &runs{}
		if got, err := newGit(t, git, r).HookKeys(t.Context(), linked); !isFailed(err) || len(r.verbs()) > 0 {
			t.Errorf("HookKeys of a link: %q, %v, ran %q, want a *Failed and nothing run", got, err, r.verbs())
		}
	})

	for name, out := range map[string]string{
		"no NUL at the end":         "hook.a.command",
		"another section":           "core.hookspath\x00",
		"a section's name alone":    "hook.\x00",
		"a subsection, no variable": "hook.a.\x00",
		"an empty key":              "hook.a.command\x00\x00",
		"a key not UTF-8":           "hook.\xff.command\x00",
		"a line break":              "hook.a\nb.command\x00",
	} {
		if got, err := parseHookKeys([]byte(out)); err == nil {
			t.Errorf("parseHookKeys of %s: %q, want an error", name, got)
		}
	}
}

// isPathError is whether err is a *fs.PathError.
func isPathError(err error) bool {
	_, ok := errors.AsType[*fs.PathError](err)
	return ok
}
