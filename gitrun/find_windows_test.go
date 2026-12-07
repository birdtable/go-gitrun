package gitrun

import (
	"errors"
	"path/filepath"
	"testing"
)

// TestFindReadsGitUnderProgramFilesAndSkipsItUnset: with no git on PATH, Find answers Git\cmd\git.exe
// under %ProgramFiles%; with the variable empty it names it unset, and with a relative value it
// refuses the path with ErrProgram.
//
// What it costs when this fails: a service on Windows, whose PATH may miss Git for Windows, finds
// no git, or one under a folder the environment names relative to the run's folder.
func TestFindReadsGitUnderProgramFilesAndSkipsItUnset(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	want := plantGit(t, filepath.Join(dir, "Git", "cmd"))
	t.Setenv("ProgramFiles", dir)
	got, err := Find()
	wantFound(t, got, err, want)

	t.Setenv("ProgramFiles", "")
	if got, err := Find(); err == nil || got != "" {
		t.Fatalf("Find with %%ProgramFiles%% unset: %q, %v; want an error and no path", got, err)
	} else {
		wantNamed(t, err, "PATH", `%ProgramFiles% is unset`)
	}

	t.Setenv("ProgramFiles", "Program Files")
	if got, err := Find(); !errors.Is(err, ErrProgram) || got != "" {
		t.Fatalf("Find with a relative %%ProgramFiles%%: %q, %v; want ErrProgram and no path", got, err)
	} else {
		wantNamed(t, err, filepath.Join("Program Files", "Git", "cmd", "git.exe"))
	}
}

// TestFindTakesNoGitCmdOnPath: a PATH entry that holds git.cmd and no git.exe gives no git, since
// PATHEXT is not read.
//
// What it costs when this fails: Find answers a batch file, which cmd.exe runs and parses.
func TestFindTakesNoGitCmdOnPath(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "git.cmd"), "@echo off\r\n", 0o755)
	t.Setenv("PATH", dir)
	got, err := find(onPath())
	if err == nil || got != "" {
		t.Fatalf("find with git.cmd alone on PATH: %q, %v; want an error and no path", got, err)
	}
	wantNamed(t, err, filepath.Join(dir, "git.exe"))
}
