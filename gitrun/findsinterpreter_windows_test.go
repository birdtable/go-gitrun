package gitrun

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestFindsInterpreterOfTheHostsGit: the host's own git finds sh, by its bare name and by a #! line's
// path, and no program of a name no install has, and each answer starts exec-path alone. Planted
// failure: FindsInterpreter answering false here as elsewhere.
//
// What it costs when this fails: every hook that begins with #!/bin/sh is reported as one Windows
// can't run.
func TestFindsInterpreterOfTheHostsGit(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"sh":                         true,
		"/bin/sh":                    true,
		"/bin/a-name-no-install-has": false,
	} {
		r := &runs{}
		got, err := newGit(t, gittest.GitPath(t), r).FindsInterpreter(t.Context(), name)
		if err != nil || got != want {
			t.Errorf("FindsInterpreter of %q by the host's git: %t, %v, want %t, nil", name, got, err, want)
		}
		if v := r.verbs(); !slices.Equal(v, []string{"exec-path"}) {
			t.Errorf("FindsInterpreter of %q started %q, want exec-path alone", name, v)
		}
	}
}

// TestFindsInterpreterLooksInTheGitsOwnFolders: of a planted install, a program in either folder is
// found and one in neither is not; with no usr\bin the answer is a *Failed. Planted failure:
// findsProgram with a fixed list of names in place of the look.
//
// What it costs when this fails: an install with fewer programs than another, as a MinGit, is said to
// have them all.
func TestFindsInterpreterLooksInTheGitsOwnFolders(t *testing.T) {
	t.Parallel()
	top, answer := execPathOf(t, "ucrt64", "usr")
	writeFile(t, filepath.Join(top, "ucrt64", "bin", "a-name-no-list-has.exe"), "", 0o600)
	writeFile(t, filepath.Join(top, "usr", "bin", "sh.exe"), "", 0o600)
	g := newGit(t, answering(t, answer+"\n"), &runs{})
	for name, want := range map[string]bool{
		"/usr/bin/a-name-no-list-has": true,
		"/bin/SH":                     true,
		"/usr/bin/perl":               false,
	} {
		if got, err := g.FindsInterpreter(t.Context(), name); err != nil || got != want {
			t.Errorf("FindsInterpreter of %q in a planted install: %t, %v, want %t, nil", name, got, err, want)
		}
	}
	_, noUsr := execPathOf(t, "ucrt64")
	if got, err := newGit(t, answering(t, noUsr+"\n"), &runs{}).FindsInterpreter(t.Context(), "sh"); !isFailed(err) || got {
		t.Errorf("FindsInterpreter with no usr\\bin: %t, %v, want false and a *Failed", got, err)
	}
}
