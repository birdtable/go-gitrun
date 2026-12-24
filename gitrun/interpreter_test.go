package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestInterpreterReadsTheNameAsGitDoes: the program is what follows the last slash of the whole
// text, or the last backslash where it has no slash, up to a space. Planted failure: interpreterName
// cutting at the first space before it looks for the slash.
//
// What it costs when this fails: a caller is told of another program than the one git starts.
func TestInterpreterReadsTheNameAsGitDoes(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"sh":                              "sh",
		"sh.exe":                          "sh.exe",
		"/bin/sh":                         "sh",
		" /bin/sh":                        "sh",
		"/bin/sh -e":                      "sh",
		"/bin/sh -e /x/y":                 "y",
		"/usr/bin/env python":             "env",
		"C:/Program Files/Git/bin/sh.exe": "sh.exe",
		`C:\Program Files\Git\bin\sh`:     "sh",
		`C:\Git/bin/sh`:                   "sh",
	} {
		if got, err := interpreterName(name); err != nil || got != want {
			t.Errorf("the interpreter of %q: %q, %v, want %q, nil", name, got, err, want)
		}
	}
}

// TestInterpreterRefusesANameBeforeGitIsStarted: a name of which nothing is left, or what is left of
// which holds a colon or a backslash, and one with a control character or that is not UTF-8, is an
// ErrValue with nothing to look for, and git is not started. Planted failure: interpreterName without the check each name fails.
//
// What it costs when this fails: a name reaches another file than one of the folder, as a colon's does
// on Windows, or a line cut short is answered as if it were whole.
func TestInterpreterRefusesANameBeforeGitIsStarted(t *testing.T) {
	t.Parallel()
	path, log := logged(t)
	r := &runs{}
	g := newGit(t, path, r)
	for _, name := range []string{"", " ", "/bin/", "/bin/ sh", "sh:x", "C:sh", "/bin/sh:x", `/bin/a\sh`, "/bin/sh\r", "/bin/sh\n", "s\x00h", "\xff"} {
		if look, brings, err := g.Interpreter(t.Context(), name); !errors.Is(err, ErrValue) || look != "" || brings {
			t.Errorf("Interpreter of %q: %q, %t, %v, want \"\", false, ErrValue", name, look, brings, err)
		}
	}
	startedNothing(t, "Interpreter", log, r)
}

// TestWhatIsLookedForOnEachSystem: git for Windows looks for the name with .exe, or as it is where it
// ends so in any case; every other system takes the path of the line, up to the first space. Each rule
// is held on every system. Planted failure: exeName adding .exe to a name that has it.
//
// What it costs when this fails: a caller looks along the PATH for a file git never tries, and reports
// a hook that runs as broken.
func TestWhatIsLookedForOnEachSystem(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, windows, elsewhere string }{
		{"node", "node.exe", "node"},
		{"/usr/local/bin/node", "node.exe", "/usr/local/bin/node"},
		{"/bin/sh -e", "sh.exe", "/bin/sh"},
		{"  /bin/sh  -e", "sh.exe", "/bin/sh"},
		{"/usr/bin/env python", "env.exe", "/usr/bin/env"},
		{"/usr/bin/python3.12", "python3.12.exe", "/usr/bin/python3.12"},
		{"C:/Git/bin/sh.exe", "sh.exe", "C:/Git/bin/sh.exe"},
		{"/bin/SH.EXE", "SH.EXE", "/bin/SH.EXE"},
	} {
		prog, err := interpreterName(c.name)
		if err != nil {
			t.Errorf("the interpreter of %q: %v", c.name, err)
			continue
		}
		if got := exeName(prog); got != c.windows {
			t.Errorf("git for Windows looks for %q as %q, want %q", c.name, got, c.windows)
		}
		if got := interpreterPath(c.name); got != c.elsewhere {
			t.Errorf("every other system looks for %q as %q, want %q", c.name, got, c.elsewhere)
		}
	}
}

// programFolder is a folder of its own that holds an empty file under each of names.
func programFolder(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		writeFile(t, filepath.Join(dir, n), "", 0o600)
	}
	return dir
}

// TestAnInterpreterIsLookedForInTheFolders: a program is found in either folder by its .exe alone, its
// ending written or not, whatever its name is; a file with no .exe, a folder of the name and a name
// that is not there are not found; sh is found where busybox.exe is. Planted failure: findsProgram
// with a fixed list of names in place of the look.
//
// What it costs when this fails: a hook git runs is reported as one with no interpreter, or one git
// can't run as fine.
func TestAnInterpreterIsLookedForInTheFolders(t *testing.T) {
	t.Parallel()
	first, second := programFolder(t, "a-name-no-list-has.exe", "script"), programFolder(t, "sh.exe")
	if err := os.Mkdir(filepath.Join(second, "folder.exe"), 0o700); err != nil {
		t.Fatal(err)
	}
	folders := []string{first, second}
	busybox := []string{programFolder(t, "busybox.exe"), programFolder(t)}
	for _, c := range []struct {
		name    string
		folders []string
		prog    string
		want    bool
	}{
		{"one in the first folder", folders, "a-name-no-list-has", true},
		{"one in the second", folders, "sh", true},
		{"one with its ending written", folders, "sh.exe", true},
		{"a file with no .exe", folders, "script", false},
		{"a folder of the name", folders, "folder", false},
		{"perl, which is not there", folders, "perl", false},
		{"sh beside busybox.exe", busybox, "sh", true},
		{"sh.exe beside busybox.exe, which git takes as written", busybox, "sh.exe", false},
		{"busybox itself", busybox, "busybox", true},
		{"no folders", nil, "sh", false},
	} {
		if got, err := findsProgram(c.folders, c.prog); err != nil || got != c.want {
			t.Errorf("%s: %t, %v, want %t, nil", c.name, got, err, c.want)
		}
	}
	if got, err := findsProgram(busybox, "awk"); !isFailed(err) || got {
		t.Errorf("awk beside busybox.exe: %t, %v, want false and a *Failed", got, err)
	}
}

// TestAFolderThatCannotBeLookedAtIsNoFalse: with a folder that is gone, or a file in a folder's
// place, a program the other folder lacks is a *Failed, and one it holds is found. Planted failure:
// holdsFile without its listing of the folder.
//
// What it costs when this fails: a person whose git is there and can't be read is told it has no sh.
func TestAFolderThatCannotBeLookedAtIsNoFalse(t *testing.T) {
	t.Parallel()
	whole := programFolder(t, "sh.exe")
	for name, bad := range map[string]string{
		"a folder that is gone":      filepath.Join(whole, "gone"),
		"a file in a folder's place": filepath.Join(whole, "sh.exe"),
	} {
		for _, folders := range [][]string{{bad, whole}, {whole, bad}} {
			if got, err := findsProgram(folders, "perl"); !isFailed(err) || got {
				t.Errorf("perl with %s: %t, %v, want false and a *Failed", name, got, err)
			}
			if got, err := findsProgram(folders, "sh"); err != nil || !got {
				t.Errorf("sh with %s: %t, %v, want true, nil", name, got, err)
			}
		}
	}
}
