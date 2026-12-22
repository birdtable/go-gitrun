//go:build !windows

package gitrun

import "testing"

// TestProgramFoldersAreNoneHereAndGitIsNotStarted: where git brings no folder of its own the answer is
// none and no error, and git is not started. Planted failure: hasProgramFolders true here.
//
// What it costs when this fails: a caller on Linux or macOS is told its git is broken.
func TestProgramFoldersAreNoneHereAndGitIsNotStarted(t *testing.T) {
	t.Parallel()
	path, log := logged(t)
	r := &runs{}
	if got, err := newGit(t, path, r).ProgramFolders(t.Context()); err != nil || got != nil {
		t.Errorf("ProgramFolders: %q, %v, want none, nil", got, err)
	}
	startedNothing(t, "ProgramFolders", log, r)
}
