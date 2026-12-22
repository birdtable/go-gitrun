package gitrun

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-testkit/fake"
)

// execPathOf is a git install planted in a folder of its own, with bin beneath each of dirs, and what
// a git there answers to --exec-path under the first, with git's forward slashes.
func execPathOf(t *testing.T, dirs ...string) (top, answer string) {
	t.Helper()
	top = filepath.Join(t.TempDir(), "Git")
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(top, d, "bin"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return top, slash(filepath.Join(top, dirs[0], "libexec", "git-core"))
}

// answering is a stand-in git that prints out to --exec-path alone, and fails at any other run.
func answering(t *testing.T, out string) string {
	t.Helper()
	return standIn(t, fake.When("* --exec-path", fake.Out(out), fake.Exit(0)), fake.Exit(3))
}

// hostFolders is ProgramFolders of the host's git, which every row of a real git is held to: two
// folders, both there, sh.exe in one.
func hostFolders(t *testing.T) []string {
	t.Helper()
	r := &runs{}
	got, err := newGit(t, gittest.GitPath(t), r).ProgramFolders(t.Context())
	if err != nil || len(got) != 2 {
		t.Fatalf("ProgramFolders of the host's git: %q, %v, want two folders, nil", got, err)
	}
	if v := r.verbs(); !slices.Equal(v, []string{"exec-path"}) {
		t.Errorf("ProgramFolders started %q, want exec-path alone", v)
	}
	return got
}

// TestProgramFoldersOfTheHostsGitHoldSh: the folders of the host's own git are each there, and one
// holds sh.exe. The log names them, so a run shows which build the host has. Planted failure:
// programFolders without usr\bin.
//
// What it costs when this fails: a caller looks for git's sh in a folder that is not git's, and says
// the machine has none.
func TestProgramFoldersOfTheHostsGitHoldSh(t *testing.T) {
	t.Parallel()
	folders := hostFolders(t)
	t.Logf("the host's git, %s: %q", strings.TrimSpace(hostGit(t, t.TempDir(), "version")), folders)
	shells := 0
	for _, f := range folders {
		if fi, err := os.Stat(f); err != nil || !fi.IsDir() {
			t.Errorf("%q is no folder: %v", f, err)
		}
		if fi, err := os.Stat(filepath.Join(f, "sh.exe")); err == nil && fi.Mode().IsRegular() {
			shells++
		}
	}
	if shells == 0 {
		t.Errorf("none of %q holds sh.exe", folders)
	}
}

// TestProgramFoldersBehindAShimAreTheGitsOwn: a git started by a program in another folder, as a
// package manager's shim starts it, gives the folders the git itself gives. Planted failure:
// ProgramFolders reading the folders beside New's path.
//
// What it costs when this fails: a person who installed git with a package manager is told it has no sh.
func TestProgramFoldersBehindAShimAreTheGitsOwn(t *testing.T) {
	t.Parallel()
	want := hostFolders(t)
	shim := standIn(t, fake.Exec(gittest.GitPath(t)))
	if got, err := newGit(t, shim, &runs{}).ProgramFolders(t.Context()); err != nil || !slices.Equal(got, want) {
		t.Errorf("ProgramFolders behind a shim: %q, %v, want %q, nil", got, err, want)
	}
}

// TestProgramFoldersTakeNoExecPathOfTheProcess: with GIT_EXEC_PATH in this process naming a whole
// planted install, the folders are the git's own. Planted failure: env adding the process's
// GIT_EXEC_PATH.
//
// What it costs when this fails: whoever sets one variable picks the sh a caller finds.
func TestProgramFoldersTakeNoExecPathOfTheProcess(t *testing.T) {
	// serial: t.Setenv, which the variable of the process under test is
	want := hostFolders(t)
	_, planted := execPathOf(t, "mingw64", "usr")
	t.Setenv("GIT_EXEC_PATH", planted)
	if got := hostFolders(t); !slices.Equal(got, want) {
		t.Errorf("ProgramFolders under a planted GIT_EXEC_PATH: %q, want %q", got, want)
	}
}

// TestProgramFoldersTakeTheNameGitAnswers: the first folder's name is the one git answered, whatever
// it is, the answer's slashes are either kind, and what is given back has this system's. Planted
// failure: programFolders with mingw64 written out.
//
// What it costs when this fails: a build of git under another name, as the 64-bit one took, has no
// folders.
func TestProgramFoldersTakeTheNameGitAnswers(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"mingw64", "ucrt64", "clangarm64", "a build to come"} {
		top, answer := execPathOf(t, name, "usr")
		want := []string{filepath.Join(top, name, "bin"), filepath.Join(top, "usr", "bin")}
		for _, out := range []string{answer, filepath.FromSlash(answer)} {
			got, err := newGit(t, answering(t, out+"\n"), &runs{}).ProgramFolders(t.Context())
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("ProgramFolders of %q: %q, %v, want %q, nil", out, got, err, want)
			}
		}
	}
}

// TestProgramFoldersRefuseAnotherShape: an exec path that is not one absolute, clean line ending in
// libexec and git-core, one whose install is the top of its volume, one with either folder missing or
// a file, and a git that fails are each a *Failed that says which, and no folders. Planted failure:
// programFolders without the check each case names.
//
// What it costs when this fails: a caller takes a folder any account can make, or a list cut short,
// for git's own.
func TestProgramFoldersRefuseAnotherShape(t *testing.T) {
	t.Parallel()
	_, whole := execPathOf(t, "ucrt64", "usr")
	_, noUsr := execPathOf(t, "ucrt64")
	noOwnTop, noOwn := execPathOf(t, "ucrt64", "usr")
	if err := os.Remove(filepath.Join(noOwnTop, "ucrt64", "bin")); err != nil {
		t.Fatal(err)
	}
	fileTop, file := execPathOf(t, "ucrt64")
	writeFile(t, filepath.Join(fileTop, "usr", "bin"), "", 0o600)
	const line, ending = "not one absolute, clean path", "does not end in libexec and git-core"
	for _, c := range []struct{ name, git, why string }{
		{"a Unix path", answering(t, "/ucrt64/libexec/git-core\n"), line},
		{"a relative path", answering(t, "ucrt64/libexec/git-core\n"), line},
		{"two lines", answering(t, whole+"\n"+whole+"\n"), line},
		{"no newline", answering(t, whole), line},
		{"nothing", answering(t, "\n"), line},
		{"a path that is not clean", answering(t, whole+"/.\n"), line},
		{"another last folder", answering(t, whole+"-2\n"), ending},
		{"no libexec", answering(t, filepath.Dir(filepath.Dir(whole))+"/lib/git-core\n"), ending},
		{"an install at the top of its volume", answering(t, filepath.VolumeName(filepath.FromSlash(whole))+"/ucrt64/libexec/git-core\n"), "at the top of its volume"},
		{`no usr\bin`, answering(t, noUsr+"\n"), `\usr\bin: `},
		{"no bin of its own", answering(t, noOwn+"\n"), `\ucrt64\bin: `},
		{`a file at usr\bin`, answering(t, file+"\n"), "is no folder"},
		{"a git that fails", standIn(t, fake.Out(whole+"\n"), fake.Exit(1)), "git exited 1"},
	} {
		got, err := newGit(t, c.git, &runs{}).ProgramFolders(t.Context())
		if !isFailed(err) || got != nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("ProgramFolders of %s: %q, %v, want none and a *Failed saying %q", c.name, got, err, c.why)
		}
	}
}
