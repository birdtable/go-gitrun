//go:build !windows

package gitrun

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/trust"
)

// TestFindSkipsAGitNobodyMayRunAndAnswersALinkAsFound: a listed git whose mode lets nobody run it is
// skipped, named with ErrProgram; a link to a trusted git is answered as the link's path, never its
// target; and a program root owns is taken.
//
// What it costs when this fails: Find answers a file no run can start, or a Homebrew git by its
// Cellar path, which the next brew upgrade removes, or refuses the system's own git.
func TestFindSkipsAGitNobodyMayRunAndAnswersALinkAsFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	nobodyRuns := plantGit(t, t.TempDir())
	if err := os.Chmod(nobodyRuns, 0o644); err != nil {
		t.Fatal(err)
	}
	good := plantGit(t, t.TempDir())
	link := filepath.Join(t.TempDir(), "bin", gitName)
	if err := os.MkdirAll(filepath.Dir(link), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}
	got, err := find(append(onPath(), place{path: nobodyRuns}, place{path: link}, place{path: good}))
	wantFound(t, got, err, link)
	got, err = find([]place{{path: nobodyRuns}})
	wantRefused(t, got, err, nobodyRuns)

	if root := rootOwnedProgram(t); root != "" {
		got, err = find([]place{{path: root}})
		wantFound(t, got, err, root)
	}
}

// rootOwnedProgram is a program of the system's own that trust takes, owned by an account other
// than this one, or "" when none of them is one.
func rootOwnedProgram(t *testing.T) string {
	t.Helper()
	me, err := trust.Account()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/usr/bin/true", "/bin/true", "/bin/sh"} {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		owner, err := trust.OwnerOf(f)
		_ = f.Close()
		if err != nil || owner == me {
			continue
		}
		if _, err := trust.Path(p, trust.Program, trust.Who{}); err == nil {
			return p
		}
	}
	t.Log("no program of another account's found that trust takes, to stand for the system's git")
	return ""
}
