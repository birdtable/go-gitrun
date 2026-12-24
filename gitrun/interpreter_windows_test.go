package gitrun

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestInterpreterOfTheHostsGit: the host's own git brings sh, by its bare name and by a #! line's path,
// and no program of a name no install has; what it looks for is the .exe alone, never the path; and
// each answer starts exec-path alone. Planted failure: look as written here too; and, apart, false
// here as elsewhere.
//
// What it costs when this fails: every hook that begins with #!/bin/sh is reported as one Windows
// can't run.
func TestInterpreterOfTheHostsGit(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]interpreter{
		"sh":                         {"sh.exe", true},
		"/bin/sh":                    {"sh.exe", true},
		"/bin/sh.exe -e":             {"sh.exe", true},
		"/bin/a-name-no-install-has": {"a-name-no-install-has.exe", false},
	} {
		r := &runs{}
		look, brings, err := newGit(t, gittest.GitPath(t), r).Interpreter(t.Context(), name)
		if got := (interpreter{look, brings}); err != nil || got != want {
			t.Errorf("Interpreter of %q by the host's git: %+v, %v, want %+v, nil", name, got, err, want)
		}
		if v := r.verbs(); !slices.Equal(v, []string{"exec-path"}) {
			t.Errorf("Interpreter of %q started %q, want exec-path alone", name, v)
		}
	}
}

// interpreter is an answer of Interpreter with no error.
type interpreter struct {
	look   string
	brings bool
}

// TestInterpreterLooksInTheGitsOwnFolders: of a planted install, a program in either folder is found
// and one in neither is not, each with the .exe to look for; with busybox.exe there sh is found, as
// sh.exe; and another name beside busybox.exe, as every name with no usr\bin, is a *Failed with
// nothing to look for. Planted failure: findsProgram with a fixed list of names in place of the look.
//
// What it costs when this fails: an install with fewer programs than another, as a MinGit, is said to
// have them all.
func TestInterpreterLooksInTheGitsOwnFolders(t *testing.T) {
	t.Parallel()
	top, answer := execPathOf(t, "ucrt64", "usr")
	writeFile(t, filepath.Join(top, "ucrt64", "bin", "a-name-no-list-has.exe"), "", 0o600)
	writeFile(t, filepath.Join(top, "usr", "bin", "sh.exe"), "", 0o600)
	g := newGit(t, answering(t, answer+"\n"), &runs{})
	for name, want := range map[string]interpreter{
		"/usr/bin/a-name-no-list-has": {"a-name-no-list-has.exe", true},
		"/bin/SH":                     {"SH.exe", true},
		"/usr/bin/perl":               {"perl.exe", false},
	} {
		look, brings, err := g.Interpreter(t.Context(), name)
		if got := (interpreter{look, brings}); err != nil || got != want {
			t.Errorf("Interpreter of %q in a planted install: %+v, %v, want %+v, nil", name, got, err, want)
		}
	}
	top, answer = execPathOf(t, "mingw64", "usr")
	writeFile(t, filepath.Join(top, "mingw64", "bin", "busybox.exe"), "", 0o600)
	g = newGit(t, answering(t, answer+"\n"), &runs{})
	if look, brings, err := g.Interpreter(t.Context(), "/bin/sh"); err != nil || look != "sh.exe" || !brings {
		t.Errorf("Interpreter of /bin/sh beside busybox.exe: %q, %t, %v, want \"sh.exe\", true, nil", look, brings, err)
	}
	if look, brings, err := g.Interpreter(t.Context(), "/usr/bin/awk"); !isFailed(err) || look != "" || brings {
		t.Errorf("Interpreter of /usr/bin/awk beside busybox.exe: %q, %t, %v, want \"\", false and a *Failed", look, brings, err)
	}
	_, noUsr := execPathOf(t, "ucrt64")
	if look, brings, err := newGit(t, answering(t, noUsr+"\n"), &runs{}).Interpreter(t.Context(), "sh"); !isFailed(err) || look != "" || brings {
		t.Errorf("Interpreter with no usr\\bin: %q, %t, %v, want \"\", false and a *Failed", look, brings, err)
	}
}
