package gitrun

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"
)

// plantGit writes a stand-in git, which Find never runs, at dir's git file name, and answers its path.
func plantGit(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, gitName)
	writeFile(t, path, "#!/bin/sh\n", 0o755)
	return path
}

// wantFound fails t unless find answered want with no error, and New takes want.
func wantFound(t *testing.T, got string, err error, want string) {
	t.Helper()
	if err != nil || got != want {
		t.Fatalf("find: %q, %v; want %q and no error", got, err, want)
	}
	if _, err := New(got); err != nil {
		t.Errorf("New(%q), the path find answered: %v", got, err)
	}
}

// wantRefused fails t unless find answered no path and an error that matches ErrProgram and names
// each of places whole.
func wantRefused(t *testing.T, got string, err error, places ...string) {
	t.Helper()
	if !errors.Is(err, ErrProgram) || got != "" {
		t.Fatalf("find: %q, %v; want ErrProgram and no path", got, err)
	}
	wantNamed(t, err, places...)
}

// wantNamed fails t unless err's text names each of places whole, as given or quoted.
func wantNamed(t *testing.T, err error, places ...string) {
	t.Helper()
	for _, p := range places {
		if !strings.Contains(err.Error(), p) && !strings.Contains(err.Error(), strconv.Quote(p)) {
			t.Errorf("the error does not name %q: %v", p, err)
		}
	}
}

// TestFindAnswersTheGitOnPathBeforeAListedOne: with a git on PATH and another at a listed place, Find
// answers PATH's, a path New takes.
//
// What it costs when this fails: a caller whose PATH names the git it chose runs another one.
func TestFindAnswersTheGitOnPathBeforeAListedOne(t *testing.T) {
	onPathGit, listed := plantGit(t, t.TempDir()), plantGit(t, t.TempDir())
	t.Setenv("PATH", filepath.Dir(onPathGit))
	got, err := find(append(onPath(), place{path: listed}))
	wantFound(t, got, err, onPathGit)
}

// TestWithNoGitOnPathFindAnswersTheFirstListedOne: with no git on PATH, Find skips a listed place
// that holds none and answers the first that does.
//
// What it costs when this fails: a program a login unit starts, with a minimal PATH, finds no git
// that the host holds at /opt/homebrew/bin/git.
func TestWithNoGitOnPathFindAnswersTheFirstListedOne(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	missing := filepath.Join(t.TempDir(), gitName)
	first, second := plantGit(t, t.TempDir()), plantGit(t, t.TempDir())
	got, err := find(append(onPath(), place{path: missing}, place{path: first}, place{path: second}))
	wantFound(t, got, err, first)
}

// TestWithAnEmptyPathFindAnswersThisSystemsListedGit: with PATH empty, Find answers the first of this
// system's own places that trust takes as a program, or, where none does, an error naming each. On
// Linux, macOS and Windows CI, each runner's git is at one of them.
//
// What it costs when this fails: the list Find reads on this system is not the one its doc names, or
// Find does not reach it.
func TestWithAnEmptyPathFindAnswersThisSystemsListedGit(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	want := ""
	var looked []string
	for _, p := range places(os.Getenv) {
		if p.skip != nil {
			continue
		}
		looked = append(looked, p.path)
		if want == "" && usable(p.path) == nil {
			want = p.path
		}
	}
	got, err := Find()
	if want == "" {
		if err == nil {
			t.Fatalf("Find with no git at %q: %q, want an error", looked, got)
		}
		wantNamed(t, err, append(looked, "PATH: is empty")...)
		return
	}
	wantFound(t, got, err, want)
}

// TestWithNoGitFindNamesEveryPlaceItLooked: with no git on PATH or at any listed place, Find's error
// names each PATH entry and each place, and matches fs.ErrNotExist, not ErrProgram.
//
// What it costs when this fails: a caller told only "no git" cannot say where to put one.
func TestWithNoGitFindNamesEveryPlaceItLooked(t *testing.T) {
	onPathDir := t.TempDir()
	t.Setenv("PATH", onPathDir)
	one, two := filepath.Join(t.TempDir(), gitName), filepath.Join(t.TempDir(), "bin", gitName)
	got, err := find(append(onPath(), place{path: one}, place{path: two}))
	if err == nil || got != "" {
		t.Fatalf("find with no git: %q, %v; want an error and no path", got, err)
	}
	wantNamed(t, err, "PATH", filepath.Join(onPathDir, gitName), one, two)
	if !errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrProgram) {
		t.Errorf("find with no git: %v; want fs.ErrNotExist, not ErrProgram", err)
	}
}

// TestFindTakesNoGitFromARelativePathEntry: a relative PATH entry, here ".", holding a git, is
// skipped, and the error names the entry and matches ErrProgram; an absolute entry after it is read.
//
// What it costs when this fails: a program run in a repository's folder starts the git.exe or git
// the repository holds.
func TestFindTakesNoGitFromARelativePathEntry(t *testing.T) {
	dir := t.TempDir()
	plantGit(t, dir)
	t.Chdir(dir)
	t.Setenv("PATH", ".")
	got, err := find(onPath())
	wantRefused(t, got, err, "PATH", `"."`)

	later := plantGit(t, t.TempDir())
	t.Setenv("PATH", "."+string(filepath.ListSeparator)+filepath.Dir(later))
	got, err = find(onPath())
	wantFound(t, got, err, later)
}

// TestFindSkipsAPathNewRefusesAndAFolder: a listed place New refuses (relative, unclean, or a git
// trust takes in a folder whose name holds an =) or that is a folder is skipped, with ErrProgram
// naming it, and Find answers the next.
//
// What it costs when this fails: Find answers a path New refuses, or a folder no run can start.
func TestFindSkipsAPathNewRefusesAndAFolder(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	base := t.TempDir()
	folder := filepath.Join(base, "folder", gitName)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatal(err)
	}
	good := plantGit(t, base)
	equals := plantGit(t, filepath.Join(base, "a=b"))
	unclean := base + string(filepath.Separator) + "folder" + string(filepath.Separator) + ".." + string(filepath.Separator) + gitName
	bad := append(onPath(), place{path: gitName}, place{path: unclean}, place{path: equals}, place{path: folder})
	got, err := find(append(bad, place{path: good}))
	wantFound(t, got, err, good)
	got, err = find(bad)
	wantRefused(t, got, err, gitName, unclean, equals, folder)
}

// TestFindSkipsAGitOthersMayWrite: a git on PATH or at a listed place that its group or others may
// write, or that lies in a folder others may write, is skipped, named with ErrProgram, and Find
// answers the next, on PATH as at a listed place.
//
// What it costs when this fails: a git another account can write, found on PATH or in a fallback
// place, is started as this process's account.
func TestFindSkipsAGitOthersMayWrite(t *testing.T) {
	groupWrites, othersWrite := plantGit(t, t.TempDir()), plantGit(t, t.TempDir())
	trusttest.Loosen(t, groupWrites, trusttest.GroupWrites)
	trusttest.Loosen(t, othersWrite, trusttest.OthersWrite)
	openDir := t.TempDir()
	inOpenDir := plantGit(t, filepath.Join(openDir, "bin"))
	trusttest.Loosen(t, openDir, trusttest.OthersWrite)
	good := plantGit(t, t.TempDir())

	t.Setenv("PATH", strings.Join([]string{filepath.Dir(groupWrites), filepath.Dir(good)}, string(filepath.ListSeparator)))
	got, err := find(onPath())
	wantFound(t, got, err, good)

	t.Setenv("PATH", "")
	bad := []place{{path: groupWrites}, {path: othersWrite}, {path: inOpenDir}}
	got, err = find(append(bad, place{path: good}))
	wantFound(t, got, err, good)
	got, err = find(bad)
	wantRefused(t, got, err, groupWrites, othersWrite, inOpenDir)
}
