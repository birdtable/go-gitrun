package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-testkit/fake"
)

// TestAGitUpgradedInPlaceHasItsHookKeysRead: one path, under one Git, is a git 2.53 and then, its
// files replaced by rename as a package manager replaces them, a git 2.56 whose configuration names
// a hook. The Writes verb run after the upgrade is refused, HookConfig, with the hook read run before
// it.
//
// What it costs when this fails: the version read for the path before the upgrade is kept, so 2.56's
// hook keys are never read and a write runs a hook the repository's configuration names.
func TestAGitUpgradedInPlaceHasItsHookKeysRead(t *testing.T) {
	t.Parallel()
	write := Verb{Name: "update-ref", Args: words("update-ref", "refs/heads/x", oid), Max: maxStdout, Writes: true}
	named := []fake.Step{fake.OutBytes([]byte("hook.probe.command\n/bin/probe\x00hook.probe.event\npre-commit\x00"))}
	path := versioned(t, "git version 2.53.2\n", named...)
	upgraded := versioned(t, "git version 2.56.0\n", named...)
	r := &runs{}
	g := newGit(t, path, r)
	if _, err := g.Run(t.Context(), t.TempDir(), write, Input{Hooks: value(t, Path(), t.TempDir())}); err != nil {
		t.Fatalf("the write on 2.53.2: %v, want a run", err)
	}
	entries, err := os.ReadDir(filepath.Dir(upgraded))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := os.Rename(filepath.Join(filepath.Dir(upgraded), e.Name()), filepath.Join(filepath.Dir(path), e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	_, err = g.Run(t.Context(), t.TempDir(), write, Input{Hooks: value(t, Path(), t.TempDir())})
	if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != HookConfig || nr.Found != "2.56.0" {
		t.Errorf("the write after the upgrade to 2.56.0: %v, want NotReady HookConfig with 2.56.0 found", err)
	}
	if got, want := r.verbs(), []string{"version", "update-ref", "version", "config-hooks"}; !slices.Equal(got, want) {
		t.Errorf("the runs were %q, want %q", got, want)
	}
}
