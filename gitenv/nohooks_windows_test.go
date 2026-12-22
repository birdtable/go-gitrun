//go:build windows

package gitenv_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
)

// noHookFolder is the core.hooksPath ReadArgs gives on Windows: a path below kernel32.dll in the
// system folder, which the test finds by the environment and ReadArgs never does.
func noHookFolder(t *testing.T) string {
	t.Helper()
	got := hooksPathOf(t, gitenv.ReadArgs("/work"))
	file, err := os.Stat(filepath.Dir(got))
	if err != nil || !file.Mode().IsRegular() {
		t.Fatalf("core.hooksPath is %q, want a path below a file: %v", got, err)
	}
	want, err := os.Stat(filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll"))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(file, want) {
		t.Fatalf("core.hooksPath is %q, want a path below the system's kernel32.dll", got)
	}
	return got
}

// hooksPathOf is the core.hooksPath args sets.
func hooksPathOf(t *testing.T, args []string) string {
	t.Helper()
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "core.hooksPath="); ok {
			return v
		}
	}
	t.Fatalf("%q sets no core.hooksPath", args)
	return ""
}

// driveRoot is the root of a drive of the test's own, a letter subst gives a folder of its own until
// the test ends, so nothing is written at the root of a real drive.
func driveRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	subst := filepath.Join(os.Getenv("SystemRoot"), "System32", "subst.exe")
	var said []string
	for letter := 'Z'; letter >= 'G'; letter-- {
		drive := string(letter) + ":"
		out, err := exec.CommandContext(t.Context(), subst, drive, dir).CombinedOutput() //nolint:gosec // Windows' own subst, on the test's own folder and letter
		if err != nil {
			said = append(said, string(out)) // the letter is taken
			continue
		}
		t.Cleanup(func() {
			// t's own context has ended by now
			ctx := context.WithoutCancel(t.Context())
			if out, err := exec.CommandContext(ctx, subst, drive, "/D").CombinedOutput(); err != nil { //nolint:gosec // Windows' own subst, on the test's own folder and letter
				t.Errorf("subst %s /D: %v\n%s", drive, err, out)
			}
		})
		return drive + `\`
	}
	t.Fatalf("no drive letter is free: %q", said)
	return ""
}

// isMSYS is whether kv sets MSYS, in any case of the name, as Windows reads it.
func isMSYS(kv string) bool {
	name, _, _ := strings.Cut(kv, "=")
	return strings.EqualFold(name, "MSYS")
}

// worktreeAddRuns is whether a worktree add of the folder to, run with args before its own, runs the
// post-checkout hook that writes marker, and git's failure where it fails, as it does when a hook it
// found fails. git has environ without MSYS: where that holds winsymlinks:nativestrict, git takes -C
// to the folder's real path, off the test's own drive, and would look for its hook on another.
func worktreeAddRuns(t *testing.T, environ []string, marker, to string, args []string) (ran bool, failed error) {
	t.Helper()
	if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if out, err := gitIn(t, gitenv.Env(slices.DeleteFunc(slices.Clone(environ), isMSYS)), append(args, "worktree", "add", "-q", "--detach", to)...); err != nil {
		failed = fmt.Errorf("git %.200q: %w\n%s", args, err, out)
	}
	_, err := os.Stat(marker)
	return err == nil, failed
}

// ReadArgs runs no hook, whatever folders the drive holds. The hook is worktree add's post-checkout
// and not a commit's: a commit changes into the work tree by its real path, which is off the test's
// own drive, and would look for its hook on the drive behind it. The control is the same worktree add
// with the hook's folder named as core.hooksPath, where git runs it, so one that fails under ReadArgs
// alone is a hook git found. Both have an environment planted with MSYS, and the hook writes the
// variables it was started with, so the control shows that git had none.
//
// What it costs when this fails: a git started with ReadArgs runs a hook.
func TestReadArgsRunsNoHookWhateverFoldersTheDriveHolds(t *testing.T) {
	t.Parallel()
	root := driveRoot(t)
	hooks := filepath.Join(root, "dev", "null")
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "ran")
	script := "#!/bin/sh\nset > '" + filepath.ToSlash(marker) + "'\n"
	if err := os.WriteFile(filepath.Join(hooks, "post-checkout"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "repo")
	setup(t, "init", "-q", "-b", "main", dir)
	setup(t, "-C", dir, "commit", "-q", "--allow-empty", "-m", "one")
	environ := append(os.Environ(), "Msys=winsymlinks:nativestrict")
	ran, failed := worktreeAddRuns(t, environ, marker, filepath.Join(root, "control"), []string{"-C", dir, "-c", "core.hooksPath=" + filepath.ToSlash(hooks)})
	if !ran || failed != nil {
		t.Fatalf("the control ran no hook, or its worktree add failed, so the case proves nothing: %v", failed)
	}
	had, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(had)) {
		if isMSYS(line) {
			t.Fatalf("git had %q, so it can leave the test's own drive and the case proves nothing", line)
		}
	}
	ran, failed = worktreeAddRuns(t, environ, marker, filepath.Join(root, "under"), gitenv.ReadArgs(dir))
	if ran {
		t.Error("a hook ran under ReadArgs")
	}
	if failed != nil {
		t.Errorf("a hook was found under ReadArgs: the worktree add failed: %v", failed)
	}
}

// Where the system names no folder, the hooks path is absolute and one no folder can be made at.
//
// What it costs when this fails: where the system folder cannot be read, a git started with ReadArgs
// can run a hook.
func TestWithNoSystemFolderTheHooksPathIsOneNoFolderCanHave(t *testing.T) {
	t.Parallel()
	got := gitenv.BelowKernel32("")
	if !filepath.IsAbs(got) {
		t.Errorf("the hooks path is %.40q, want an absolute one", got)
	}
	if err := os.MkdirAll(got, 0o700); err == nil {
		t.Errorf("a folder was made at the hooks path %.40q", got)
	}
}
