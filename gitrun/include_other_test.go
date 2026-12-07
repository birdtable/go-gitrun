//go:build !windows

package gitrun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
)

// includeRows are the rows of this system: a path that starts :(optional), which git includes as it
// stands, from the including file's folder, while --type=path prints no value for it, as a file's
// name may hold the colon here; and a stow-style `../` include, from a file in a linked folder, that
// git reads from where the link leads, once naming a hook and once naming none, which runs.
func includeRows() []includeRow {
	return []includeRow{
		{"clone, a path that starts :(optional)", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			writeFile(t, filepath.Join(f.home, ":(optional)hook.cfg"), hookedConfig(f.prog), 0o600)
			return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = :(optional)hook.cfg\n", slash(f.at))
		}, true},
		{"clone, a stow-style ../ include that names a hook", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			return stowed(t, f, hookedConfig(f.prog))
		}, true},
		{"clone, a stow-style ../ include that names no hook", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			return stowed(t, f, "[x]\n\ty = 1\n")
		}, false},
	}
}

// stowed is a home laid out as stow lays out dotfiles: its .gitconfig includes stow/config, where
// stow is a link to a folder of another tree, and that file includes ../common.cfg, which holds
// common: on this system, the file beside the link's target, not beside the link.
func stowed(t *testing.T, f includeFixture, common string) string {
	t.Helper()
	dots := t.TempDir()
	if err := os.Mkdir(filepath.Join(dots, "git"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dots, "git", "config"), "[include]\n\tpath = ../common.cfg\n", 0o600)
	writeFile(t, filepath.Join(dots, "common.cfg"), common, 0o600)
	if err := os.Symlink(filepath.Join(dots, "git"), filepath.Join(f.home, "stow")); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = stow/config\n", slash(f.at))
}

// TestAWritesVerbRefusesAnIncludedPipe: a Writes verb in a repository whose own configuration
// includes a pipe with no writer, behind a condition that does not hold where it runs (includeIf
// "onbranch:" of no branch), is on 2.54 and later a *NotReady, HookConfig, within seconds: the read
// opens the pipe with no wait for a writer and refuses it as no regular file.
//
// What it costs when this fails: the read before the verb waits on the pipe for a writer that never
// comes, past the verb's context, and the caller's run hangs.
func TestAWritesVerbRefusesAnIncludedPipe(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)
	repo, _, _ := planted(t)
	// mkfifo is at /usr/bin on Linux, macOS and the BSDs.
	c := proc.Cmd{Path: "/usr/bin/mkfifo", Args: []string{filepath.Join(repo, ".git", "pipe")}, Timeout: time.Minute, MaxOutput: maxListing, Drain: drain}
	if res, err := proc.Run(t.Context(), c); err != nil || res.Code != 0 {
		t.Fatalf("mkfifo: %v, exit %d: %s", err, res.Code, res.Stderr)
	}
	hostGit(t, repo, "config", "includeIf.onbranch:none.path", "pipe")
	g := newGit(t, git, &runs{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		v := Verb{Name: "update-ref", Args: words("update-ref", "refs/heads/x", "HEAD"), Max: maxStdout, Writes: true}
		_, err := g.Run(ctx, repo, v, Input{Hooks: value(t, Path(), t.TempDir())})
		done <- err
	}()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		t.Fatal("update-ref still waits on the included pipe after 5s")
	}
	found, err2 := g.version(t.Context(), git, repo)
	if err2 != nil {
		t.Fatal(err2)
	}
	nr, ok := errors.AsType[*NotReady](err)
	switch {
	case found.atLeast(2, 54) && (!ok || nr.Reason != HookConfig):
		t.Errorf("on git %s: %v, want a *NotReady, HookConfig", found.text, err)
	case !found.atLeast(2, 54) && err != nil:
		t.Errorf("on git %s: %v, want the run", found.text, err)
	}
}
