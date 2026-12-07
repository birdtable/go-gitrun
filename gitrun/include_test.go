package gitrun

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestAWritesVerbSeesAHookBehindAnInclude: a real git's clone and worktree add, under WithHome,
// where the account's configuration names a hook only behind an include whose condition holds for
// the new repository or work tree and not in the folder the hook read runs in (includeIf "gitdir:"
// of the clone's folder; includeIf "onbranch:" of the branch worktree add checks out), leave no
// mark, and on 2.54 and later are a *NotReady, HookConfig, with no folder made. So is each of
// these behind such an include: a relative path, read from the including file's folder; a relative
// path whose `..` follows a link, read from where the link leads; an include inside the included
// file; a target that is no file git reads (a folder); and each of includeRows, for a system: a
// path that starts :(optional), which git includes as it stands, and a stow-style `../` include
// read from where its linked folder leads, outside Windows; a Windows path from a drive's current
// folder. An include whose file names no hook runs the verb, the stow-style one too, and so does
// one whose file is not there, which git skips. A git before 2.54 runs every one, as it runs no hook a configuration
// names. A row whose link cannot be made is not run.
//
// What it costs when this fails: the read before the verb runs where the condition does not hold,
// so it sees no hook key, and the verb's git, whose condition does hold, runs the account's hook
// on the caller's behalf.
func TestAWritesVerbSeesAHookBehindAnInclude(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)
	text := NewKind("text", func(string) error { return nil }, nil)
	file := func(p string) string { return "file:///" + strings.TrimPrefix(slash(p), "/") }
	rows := append([]includeRow{
		{"clone, includeIf gitdir: of the new folder", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			inc := filepath.Join(t.TempDir(), "hook.cfg")
			writeFile(t, inc, hookedConfig(f.prog), 0o600)
			return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = %s\n", slash(f.at), slash(inc))
		}, true},
		{"worktree add, includeIf onbranch: of its branch", true, func(t *testing.T, f includeFixture) string {
			t.Helper()
			inc := filepath.Join(t.TempDir(), "hook.cfg")
			writeFile(t, inc, hookedConfig(f.prog), 0o600)
			return fmt.Sprintf("[includeIf \"onbranch:feat\"]\n\tpath = %s\n", slash(inc))
		}, true},
		{"clone, a relative path", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			writeFile(t, filepath.Join(f.home, "inc", "hook.cfg"), hookedConfig(f.prog), 0o600)
			return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = inc/hook.cfg\n", slash(f.at))
		}, true},
		{"clone, a relative path out of a linked folder", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			out := t.TempDir()
			writeFile(t, filepath.Join(out, "hook.cfg"), hookedConfig(f.prog), 0o600)
			if err := os.Mkdir(filepath.Join(out, "in"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(out, "in"), filepath.Join(f.home, "link")); err != nil {
				t.Logf("no link made, so the row is not run: %v", err)
				return ""
			}
			return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = link/../hook.cfg\n", slash(f.at))
		}, true},
		{"clone, an include inside the included file", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "inner.cfg"), hookedConfig(f.prog), 0o600)
			writeFile(t, filepath.Join(dir, "outer.cfg"), fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = inner.cfg\n", slash(f.at)), 0o600)
			return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = %s\n", slash(f.at), slash(filepath.Join(dir, "outer.cfg")))
		}, true},
		{"clone, a target that is a folder", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = %s\n", slash(f.at), slash(t.TempDir()))
		}, true},
		{"clone, a target that names no hook", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			inc := filepath.Join(t.TempDir(), "plain.cfg")
			writeFile(t, inc, "[hook \"reference-transaction\"]\n\tparallel = true\n[x]\n\ty = 1\n", 0o600)
			return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = %s\n", slash(f.at), slash(inc))
		}, false},
		{"clone, a target that is not there", false, func(t *testing.T, f includeFixture) string {
			t.Helper()
			return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = %s\n", slash(f.at), slash(filepath.Join(t.TempDir(), "none.cfg")))
		}, false},
	}, includeRows()...)
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo, prog, mark := planted(t)
			home := t.TempDir()
			at := filepath.Join(t.TempDir(), "new")
			run := t.TempDir()
			config := c.config(t, includeFixture{home, prog, at, run})
			if config == "" {
				return
			}
			writeFile(t, filepath.Join(home, ".gitconfig"), config, 0o600)
			g := newGit(t, git, &runs{}, WithHome(home))
			in := Input{Hooks: value(t, Path(), t.TempDir())}
			var err error
			if c.worktree {
				hostGit(t, repo, "branch", "feat")
				v := Verb{Name: "worktree", Args: append(words("worktree", "add", "-q", "--"), Slot(Path()), Word("feat")), Max: maxStdout, Writes: true}
				_, err = g.Run(t.Context(), repo, v, in, value(t, Path(), at))
			} else {
				v := Verb{Name: "clone", Args: []Arg{Word("clone"), Word("-q"), Word("--"), Slot(text), Slot(Path())}, Max: maxStdout, Writes: true, Transports: []string{"file"}}
				_, err = g.Run(t.Context(), run, v, in, value(t, text, file(repo)), value(t, Path(), at))
			}
			noMark(t, c.name, mark, err)
			found, verr := g.version(t.Context(), git, repo)
			if verr != nil {
				t.Fatal(verr)
			}
			nr, ok := errors.AsType[*NotReady](err)
			switch refuse := c.hookish && found.atLeast(2, 54); {
			case refuse && (!ok || nr.Reason != HookConfig):
				t.Errorf("%s on git %s: %v, want a *NotReady, HookConfig", c.name, found.text, err)
			case refuse:
				if _, err := os.Lstat(at); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("%s on git %s: the verb made %s (%v)", c.name, found.text, at, err)
				}
			case c.hookish && strings.HasSuffix(c.name, "a folder"):
				// before 2.54, git itself may refuse a folder it includes; only the mark counts
			case err != nil:
				t.Errorf("%s on git %s: %v, want the run", c.name, found.text, err)
			}
		})
	}
}

// includeRow is a row of TestAWritesVerbSeesAHookBehindAnInclude: a clone, or a worktree add, under
// a home whose .gitconfig is config's, written after any file it names, or not run where config is
// empty; hookish where a git of 2.54 or later would run the hook it names.
type includeRow struct {
	name     string
	worktree bool
	config   func(t *testing.T, f includeFixture) string
	hookish  bool
}

// includeFixture is a row's home, the planted program its hook names, the folder the verb makes,
// and the folder a clone runs in.
type includeFixture struct{ home, prog, at, run string }

// hookedConfig names prog's hook for reference-transaction, which clone and worktree add fire,
// with parallel under the event's own name, as templateHook's config does, so the
// hook.<event>.enabled pin that 2.55 and later read does not stop it on its own.
func hookedConfig(prog string) string {
	return fmt.Sprintf("[hook \"reference-transaction\"]\n\tparallel = true\n[hook \"probe\"]\n\tcommand = %s\n\tevent = reference-transaction\n", slash(prog))
}

// TestParseIncludesReadsEachPathFromItsOrigin: an include's path is answered from the folder of the
// file git read it from, an origin relative to the run's folder as git prints the repository's
// own; an absolute path as it is; an include from no file is errNoFile, and output git does not
// print is an error.
//
// What it costs when this fails: a relative include is read from the wrong folder, found not there
// and skipped, and the hook its file names runs.
func TestParseIncludesReadsEachPathFromItsOrigin(t *testing.T) {
	t.Parallel()
	dir, home := t.TempDir(), t.TempDir()
	out := "file:" + slash(filepath.Join(home, ".gitconfig")) + "\x00includeif.gitdir:/x/.path\ninc/a.cfg\x00" +
		"file:.git/config\x00include.path\nb.cfg\x00" +
		"file:.git/config\x00include.path\n" + slash(filepath.Join(home, "c.cfg")) + "\x00"
	got, err := parseIncludes([]byte(out), dir)
	want := []string{filepath.Join(home, "inc", "a.cfg"), filepath.Join(dir, ".git", "b.cfg"), filepath.Join(home, "c.cfg")}
	if err != nil || len(got) != len(want) {
		t.Fatalf("parseIncludes = %q, %v, want %q", got, err, want)
	}
	for i := range want {
		if filepath.Clean(got[i]) != want[i] {
			t.Errorf("include %d: %q, want %q", i, got[i], want[i])
		}
	}
	if _, err := parseIncludes([]byte("command line:\x00include.path\na\x00"), dir); !errors.Is(err, errNoFile) {
		t.Errorf("an include from the command line: %v, want errNoFile", err)
	}
	for _, bad := range []string{"file:a\x00include.path\nb", "file:a\x00", "file:a\x00hook.x.command\nb\x00"} {
		if got, err := parseIncludes([]byte(bad), dir); err == nil || errors.Is(err, errNoFile) {
			t.Errorf("parseIncludes(%q) = %q, %v, want an error", bad, got, err)
		}
	}
}
