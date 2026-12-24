//go:build !windows

package gitrun

import (
	"os"
	"testing"
)

// TestFindsInterpreterIsFalseHereAndGitIsNotStarted: where the system takes the #! line's path as
// written the answer is false and no error, and git is not started. Planted failure: hasProgramFolders
// true here.
//
// What it costs when this fails: a caller on Linux or macOS is told its git is broken.
func TestFindsInterpreterIsFalseHereAndGitIsNotStarted(t *testing.T) {
	t.Parallel()
	path, log := logged(t)
	r := &runs{}
	g := newGit(t, path, r)
	for _, name := range []string{"sh", "/bin/sh"} {
		if got, err := g.FindsInterpreter(t.Context(), name); err != nil || got {
			t.Errorf("FindsInterpreter of %q: %t, %v, want false, nil", name, got, err)
		}
	}
	startedNothing(t, "FindsInterpreter", log, r)
}

// TestAFolderThatCannotBeListedIsNoFalse: in a folder this account may enter and not list, a program
// that is not there is a *Failed. An account that lists it all the same, as root does, gets false.
// Planted failure: holdsFile without its listing of the folder.
//
// What it costs when this fails: a folder the account can't read is answered as one with no sh.
func TestAFolderThatCannotBeListedIsNoFalse(t *testing.T) {
	t.Parallel()
	shut := programFolder(t)
	if err := os.Chmod(shut, 0o100); err != nil {
		t.Fatal(err)
	}
	_, unlisted := os.ReadDir(shut)
	got, err := findsProgram([]string{shut}, "sh")
	if got || isFailed(err) != (unlisted != nil) {
		t.Errorf("sh in a folder of mode 0100, listed with %v: %t, %v, want false, and a *Failed where it can't be listed", unlisted, got, err)
	}
}
