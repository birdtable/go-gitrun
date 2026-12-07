package gitrun

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInitStartsOnlyWhereItsGitDirIsNewOrEmpty: a Writes init whose git dir is already there, and
// no empty folder, is a *NotReady, InitGitDir, naming it, with a fix: a config, HEAD or none, or a
// commondir alone, in the folder the words name, from its parent, by an absolute path or one under
// the run's folder, or after --; the run's folder when they name none; the folder itself with
// --bare, and a Bare verb's folder; a --separate-git-dir's, given whole or with =; and a .git that
// is a file, or a link to an empty folder. -b's value, given apart or joined, is not taken for the
// folder. Words gitrun does not read the folder from, a folder or --separate-git-dir out of the
// run's by .., a cut-short or negated option, a cluster, a --bare with =, and two folders, are
// ErrUnknownVerb. git is not started. (An empty folder runs: read_test's bare init is in one.)
//
// What it costs when this fails: a folder an archive or another process filled with .git/config
// and no HEAD, or a .git/commondir naming another git dir, is no repository to the hook read, and
// init reads that config as the new repository's and runs the hook it names, on git 2.54 and later.
func TestInitStartsOnlyWhereItsGitDirIsNewOrEmpty(t *testing.T) {
	t.Parallel()
	path, log := logged(t)
	r := &runs{}
	g := newGit(t, path, r)
	hooks := func() Input { return Input{Hooks: value(t, Path(), t.TempDir())} }
	type row struct {
		name  string
		in    string   // the folder the run starts in, under base
		cfg   string   // the config written, under base
		words []string // init's words; {} is base
		bare  bool
		want  Reason // 0 is ErrUnknownVerb
	}
	for _, c := range []row{
		{"the folder, by its path, from its parent", "", "x/.git/config", []string{"-q", "{}/x"}, false, InitGitDir},
		{"the folder, by its name, from its parent", "", "x/.git/config", []string{"-q", "x"}, false, InitGitDir},
		{"the folder, after --", "", "x/.git/config", []string{"-q", "--", "x"}, false, InitGitDir},
		{"no folder, run in it", "x", "x/.git/config", []string{"-q"}, false, InitGitDir},
		{"--bare, the folder itself", "", "x/config", []string{"--bare", "x"}, false, InitGitDir},
		{"a Bare verb's folder", "x", "x/config", []string{"-q"}, true, InitGitDir},
		{"--separate-git-dir", "", "s/config", []string{"--separate-git-dir", "{}/s", "x"}, false, InitGitDir},
		{"--separate-git-dir=", "", "s/config", []string{"--separate-git-dir={}/s", "x"}, false, InitGitDir},
		{"-b and its value", "", "x/.git/config", []string{"-b", "main", "x"}, false, InitGitDir},
		{"-b joined to its value", "", "x/.git/config", []string{"-bmain", "x"}, false, InitGitDir},
		{"a .git that is a file", "", "x/.git", []string{"-q", "x"}, false, InitGitDir},
		{"a .git that is a link to an empty folder", "", "x/.git@", []string{"-q", "x"}, false, InitGitDir},
		{"a .git holding only commondir", "", "x/.git/commondir", []string{"-q", "x"}, false, InitGitDir},
		{"a .git holding only commondir, run in it", "x", "x/.git/commondir", []string{"-q"}, false, InitGitDir},
		{"a --separate-git-dir holding only commondir", "", "s/commondir", []string{"--separate-git-dir={}/s", "x"}, false, InitGitDir},
		{"a folder out of the run's", "", "", []string{"-q", "../x"}, false, 0},
		{"a --separate-git-dir out of the run's", "", "", []string{"--separate-git-dir=../s", "x"}, false, 0},
		{"--quie", "", "", []string{"--quie", "x"}, false, 0},
		{"--no-bare", "", "", []string{"--no-bare", "x"}, false, 0},
		{"--bare=", "", "", []string{"--bare=1", "x"}, false, 0},
		{"a cluster", "", "", []string{"-qb", "main", "x"}, false, 0},
		{"two folders", "", "", []string{"x", "y"}, false, 0},
	} {
		base := t.TempDir()
		switch link, ok := strings.CutSuffix(c.cfg, "@"); {
		case ok:
			if err := os.MkdirAll(filepath.Join(base, "x"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), filepath.Join(base, filepath.FromSlash(link))); err != nil {
				t.Logf("%s: no link made, so the row is not run: %v", c.name, err)
				continue
			}
		case c.cfg != "":
			writeFile(t, filepath.Join(base, filepath.FromSlash(c.cfg)), "[core]\n\tbare = false\n", 0o600)
		}
		args := []Arg{Word("init")}
		for _, w := range c.words {
			args = append(args, Word(strings.ReplaceAll(w, "{}", base)))
		}
		v := Verb{Name: "init", Args: args, Max: maxStdout, Writes: true, Bare: c.bare}
		_, err := g.Run(t.Context(), filepath.Join(base, c.in), v, hooks())
		nr, ok := errors.AsType[*NotReady](err)
		switch {
		case c.want == 0 && !errors.Is(err, ErrUnknownVerb):
			t.Errorf("%s: %v, want ErrUnknownVerb", c.name, err)
		case c.want != 0 && (!ok || nr.Reason != c.want || !strings.HasPrefix(nr.Found, base) || nr.Fix() == ""):
			t.Errorf("%s: %v, want a *NotReady, InitGitDir, naming a folder under %s, with a fix", c.name, err, base)
		}
	}
	startedNothing(t, "an init whose git dir is already there", log, r)
}

// initHook runs init under Writes where a home's include, or a folder's own config, names a hook,
// with the config of templateHook's rows: through a home's includeIf gitdir: of the new folder,
// under a Git with that home, the program never runs, and on 2.54 and later the run is a
// *NotReady, HookConfig, with no folder made, since the hook read takes each include's condition as
// holding (before 2.54 init runs); through a .git/config with no
// HEAD in the folder, from its parent or run in it, the run is a *NotReady, InitGitDir. A home's
// init.defaultBranch is the new repository's branch, and one that is no Rev is ErrBadRev and makes
// no folder.
func initHook(t *testing.T, g *Git, git string) {
	t.Helper()
	// hooked is the config of a hook whose program leaves a mark of its own.
	hooked := func() (hook, mark string) {
		_, prog, mark := planted(t)
		return "[hook \"reference-transaction\"]\n\tparallel = true\n[hook \"probe\"]\n\tcommand = " + slash(prog) + "\n\tevent = reference-transaction\n", mark
	}
	hooks := func() Input { return Input{Hooks: value(t, Path(), t.TempDir())} }
	initVerb := func(args ...Arg) Verb {
		return Verb{Name: "init", Args: append([]Arg{Word("init"), Word("-q")}, args...), Max: maxStdout, Writes: true}
	}
	homed := func(gitconfig string) *Git {
		home := t.TempDir()
		writeFile(t, filepath.Join(home, ".gitconfig"), gitconfig, 0o600)
		return newGit(t, git, &runs{}, WithHome(home))
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "x")
	inc := filepath.Join(t.TempDir(), "hook.inc")
	hook, mark := hooked()
	writeFile(t, inc, hook, 0o600)
	_, err := homed("[includeIf \"gitdir:"+slash(target)+"/\"]\n\tpath = "+slash(inc)+"\n").Run(t.Context(), dir, initVerb(Slot(Path())), hooks(), value(t, Path(), target))
	noMark(t, "init with a home's includeIf gitdir: of the new folder", mark, err)
	found, verr := g.version(t.Context(), git, dir)
	if verr != nil {
		t.Fatal(verr)
	}
	if found.atLeast(2, 54) {
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != HookConfig {
			t.Errorf("init with a home's includeIf gitdir: of the new folder on git %s: %v, want a *NotReady, HookConfig", found.text, err)
		}
		if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("init with a home's includeIf gitdir: of the new folder on git %s: the verb made %s (%v)", found.text, target, err)
		}
	} else if err != nil {
		t.Errorf("init with a home's includeIf gitdir: of the new folder on git %s: %v, want the run", found.text, err)
	}

	for _, c := range []struct {
		name string
		in   string
		args []Arg
	}{
		{"init of a folder holding .git/config, from its parent", "", []Arg{Word("x")}},
		{"init in a folder holding .git/config", "x", nil},
	} {
		dir := t.TempDir()
		hook, mark := hooked()
		writeFile(t, filepath.Join(dir, "x", ".git", "config"), hook, 0o600)
		_, err := g.Run(t.Context(), filepath.Join(dir, c.in), initVerb(c.args...), hooks())
		noMark(t, c.name, mark, err)
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != InitGitDir {
			t.Errorf("%s: %v, want a *NotReady, InitGitDir", c.name, err)
		}
	}

	// A .git holding only commondir: git reads the common dir's config, so its hook runs.
	for _, c := range []struct {
		name string
		in   string
		args []Arg
	}{
		{"init of a folder whose .git holds only commondir, from its parent", "", []Arg{Word("x")}},
		{"init in a folder whose .git holds only commondir", "x", nil},
	} {
		dir := t.TempDir()
		common := filepath.Join(t.TempDir(), "common")
		hook, mark := hooked()
		writeFile(t, filepath.Join(common, "config"), hook, 0o600)
		for _, d := range []string{"refs/heads", "objects"} {
			if err := os.MkdirAll(filepath.Join(common, filepath.FromSlash(d)), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		writeFile(t, filepath.Join(dir, "x", ".git", "commondir"), slash(common)+"\n", 0o600)
		_, err := g.Run(t.Context(), filepath.Join(dir, c.in), initVerb(c.args...), hooks())
		noMark(t, c.name, mark, err)
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != InitGitDir {
			t.Errorf("%s: %v, want a *NotReady, InitGitDir", c.name, err)
		}
	}

	dir = t.TempDir()
	if _, err := homed("[init]\n\tdefaultBranch = trunk\n").Run(t.Context(), dir, initVerb(Word("x")), hooks()); err != nil {
		t.Fatalf("init with a home's init.defaultBranch: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "x", ".git", "HEAD")); err != nil || string(b) != "ref: refs/heads/trunk\n" {
		t.Errorf("init with a home's init.defaultBranch trunk: HEAD %q, %v, want refs/heads/trunk", b, err)
	}
	// "trunk\nx" is refused whole, not taken as trunk, its first line
	for _, branch := range []string{"-x", `"trunk\nx"`} {
		dir = t.TempDir()
		_, err = homed("[init]\n\tdefaultBranch = "+branch+"\n").Run(t.Context(), dir, initVerb(Word("x")), hooks())
		if _, serr := os.Lstat(filepath.Join(dir, "x")); !errors.Is(err, ErrBadRev) || !errors.Is(serr, os.ErrNotExist) {
			t.Errorf("init with a home's init.defaultBranch %s: %v, folder %v, want ErrBadRev and no folder", branch, err, serr)
		}
	}
}
