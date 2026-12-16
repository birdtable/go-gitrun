package gitrun

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/fileprint"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// settle waits until every file the test made is older than fileprint's window, so a print taken
// from then on can settle.
func settle(t *testing.T) {
	t.Helper()
	// A file's change time cannot be set back, so the clock passing is the only signal there is:
	// the wait is for the clock, not for another goroutine.
	time.Sleep(fileprint.Settle + 100*time.Millisecond) //nolint:forbidigo // tests.isolation.6: no signal but the clock makes a new file settle (a change time cannot be set back)
}

// keptRepo is a repository and a home of its own, and a Git under that home whose runs r records.
func keptRepo(t *testing.T, homeText string) (repo, home string, g *Git, r *runs) {
	t.Helper()
	repo = gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	home = t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), homeText, 0o600)
	r = &runs{}
	g = newGit(t, gittest.GitPath(t), r, WithHome(home))
	return repo, home, g, r
}

// since is the verbs r saw after its first n.
func since(r *runs, n int) []string { return r.verbs()[n:] }

// status runs Status at root and answers the verbs it started.
func status(t *testing.T, g *Git, r *runs, root string) ([]string, error) {
	t.Helper()
	n := len(r.list())
	_, err := g.Status(t.Context(), root)
	return since(r, n), err
}

// TestNothingIsKeptOnWindows: keepsConfigs is false on Windows, whose stat gives no change time, and
// true elsewhere. keptHere, the tests' own answer, is set by each system's test file
// (configs_windows_test.go, configs_other_test.go), so the tests below take their want from the
// system, not from the constant they test.
//
// What it costs when this fails: on Windows, a configuration rewritten at its size with its
// modification time set back leaves a kept hook or filter read standing over it.
func TestNothingIsKeptOnWindows(t *testing.T) {
	t.Parallel()
	if keepsConfigs != keptHere {
		t.Errorf("keepsConfigs is %v, want %v: reads are kept only where a stat gives a change time", keepsConfigs, keptHere)
	}
}

// TestASecondStatusStartsOnlyStatus: a second Status of a work tree whose configuration files
// have not changed starts git status and nothing else; the first starts the reads. On Windows,
// which keeps nothing, the second starts what the first did but the version read.
//
// What it costs when this fails: every Status starts six processes, as skein measured.
func TestASecondStatusStartsOnlyStatus(t *testing.T) {
	t.Parallel()
	repo, _, g, r := keptRepo(t, "[user]\n\tname = a\n")
	settle(t)
	first, err := status(t, g, r, repo)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	second, err := status(t, g, r, repo)
	if err != nil {
		t.Fatalf("the second Status: %v", err)
	}
	want := []string{"status"}
	if !keptHere {
		want = slices.DeleteFunc(slices.Clone(first), func(v string) bool { return v == "version" })
	}
	if !slices.Equal(second, want) {
		t.Errorf("the second Status started %q, want %q (the first started %q)", second, want, first)
	}
	if !slices.Contains(first, "config-programs") || !slices.Contains(first, "config-hooks") {
		t.Errorf("the first Status started %q, want its configuration reads", first)
	}
}

// TestASecondLoginFetchStartsOnlyTheFetch: a second Login fetch from a repository whose
// configuration files have not changed starts the fetch and nothing else: the home helper read and
// the hook read are kept. On Windows it starts what the first did.
//
// What it costs when this fails: every fetch starts a pre-read of three to five processes.
func TestASecondLoginFetchStartsOnlyTheFetch(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	repo, _, g, r := keptRepo(t, "[credential]\n\thelper = \n")
	text := NewKind("text", func(string) error { return nil }, nil)
	fetch := Verb{
		Name: "fetch", Max: maxStdout, Writes: true, Transports: []string{"https"}, Login: true,
		Args: []Arg{Word("-c"), Word("http.sslVerify=false"), Word("fetch"), Slot(text), Word("HEAD")},
	}
	in := Input{Hooks: value(t, Path(), t.TempDir())}
	url := value(t, text, srv.URL+"/r.git")
	settle(t)
	var got [2][]string
	for i := range got {
		n := len(r.list())
		if _, err := g.Run(t.Context(), repo, fetch, in, url); err == nil {
			t.Fatalf("fetch %d from a server that answers 401: <nil>", i+1)
		}
		got[i] = since(r, n)
	}
	want := []string{"fetch"}
	if !keptHere {
		want = slices.DeleteFunc(slices.Clone(got[0]), func(v string) bool { return v == "version" })
	}
	if !slices.Equal(got[1], want) {
		t.Errorf("the second fetch started %q, want %q (the first started %q)", got[1], want, got[0])
	}
	if !slices.Contains(got[0], "config-helpers") || !slices.Contains(got[0], "config-hooks") {
		t.Errorf("the first fetch started %q, want the helper and hook reads", got[0])
	}
}

// TestAnEditToAFileOfTheReadSetIsReadAgain: once Status's reads are kept, an edit to each file of
// the read set has the next Status read the configuration again, and answer what the file now
// says: the repository's config, its config.worktree, the home's .gitconfig, a file an include
// names, one an includeIf whose condition does not hold names, and one an include names that was
// not there and is made. Where the edit adds a clean filter to the repository's own configuration,
// the next Status is a *NotReady, FilterConfig.
//
// What it costs when this fails: a kept read stands over a configuration that now names a filter
// or a hook, and git runs it.
func TestAnEditToAFileOfTheReadSetIsReadAgain(t *testing.T) {
	t.Parallel()
	filter := "[filter \"x\"]\n\tclean = false\n"
	cases := []struct {
		name string
		// setup prepares repo and home before the first Status, and answers the file the edit
		// appends to.
		setup func(t *testing.T, repo, home string) string
		// refused is whether the edit's filter is the repository's own, which Status refuses.
		refused bool
		// included is whether the configuration names an include, so hooksOff reads the git's
		// version on every call and keeps nothing of it (a launcher's file stays as the git it
		// starts changes).
		included bool
	}{
		{"the repository's config", func(t *testing.T, repo, _ string) string {
			t.Helper()
			return filepath.Join(repo, ".git", "config")
		}, true, false},
		{"config.worktree", func(t *testing.T, repo, _ string) string {
			t.Helper()
			appendConfig(t, repo, "[extensions]\n\tworktreeConfig = true\n[core]\n\trepositoryformatversion = 1\n")
			return filepath.Join(repo, ".git", "config.worktree")
		}, true, false},
		{"the home's .gitconfig", func(t *testing.T, _, home string) string {
			t.Helper()
			return filepath.Join(home, ".gitconfig")
		}, false, false},
		{"an include's file", func(t *testing.T, repo, _ string) string {
			t.Helper()
			p := filepath.Join(t.TempDir(), "inc")
			writeFile(t, p, "[user]\n\temail = a@example.com\n", 0o600)
			appendConfig(t, repo, "[include]\n\tpath = "+slash(p)+"\n")
			return p
		}, true, true},
		{"an include's file made after", func(t *testing.T, repo, _ string) string {
			t.Helper()
			p := filepath.Join(t.TempDir(), "made")
			appendConfig(t, repo, "[include]\n\tpath = "+slash(p)+"\n")
			return p
		}, true, true},
		{"an include's file from the home, by ~/", func(t *testing.T, _, home string) string {
			t.Helper()
			p := filepath.Join(home, "inc")
			writeFile(t, p, "", 0o600)
			writeFile(t, filepath.Join(home, ".gitconfig"), "[include]\n\tpath = ~/inc\n", 0o600)
			return p
		}, false, true},
		{"an includeIf's file whose condition does not hold", func(t *testing.T, repo, _ string) string {
			t.Helper()
			p := filepath.Join(t.TempDir(), "other")
			writeFile(t, p, "", 0o600)
			appendConfig(t, repo, "[includeIf \"gitdir:/no/such/folder/\"]\n\tpath = "+slash(p)+"\n")
			return p
		}, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo, home, g, r := keptRepo(t, "[user]\n\tname = a\n")
			file := c.setup(t, repo, home)
			settle(t)
			for i := range 2 {
				if _, err := status(t, g, r, repo); err != nil {
					t.Fatalf("Status %d: %v", i+1, err)
				}
			}
			if keptHere {
				want := []string{"status"}
				if c.included {
					want = []string{"version", "status"}
				}
				if got, _ := status(t, g, r, repo); !slices.Equal(got, want) {
					t.Fatalf("Status before the edit started %q, want it kept: %q", got, want)
				}
			}
			f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteString(filter); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			got, err := status(t, g, r, repo)
			if !slices.Contains(got, "config-programs") {
				t.Errorf("Status after the edit started %q, want the configuration read again", got)
			}
			nr, isNR := errors.AsType[*NotReady](err)
			switch {
			case c.refused && (!isNR || nr.Reason != FilterConfig):
				t.Errorf("Status after the edit added a filter to the repository's configuration: %v, want a *NotReady, FilterConfig", err)
			case !c.refused && err != nil:
				t.Errorf("Status after the edit: %v, want <nil>", err)
			}
		})
	}
}

// TestAReadInsideTheSettleWindowIsNotKept: Status in a repository whose files were written just
// now, inside fileprint's window, keeps nothing, so the next Status reads them again: a file
// written again in the same tick of its clock, with its size kept, would read as before. Nor does
// it start the include read, which would cost a start on each read and keep nothing.
//
// What it costs when this fails: a configuration written twice in one second is answered as its
// first write.
func TestAReadInsideTheSettleWindowIsNotKept(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r, WithHome(t.TempDir()))
	for i := range 2 {
		got, err := status(t, g, r, repo)
		if err != nil {
			t.Fatalf("Status %d: %v", i+1, err)
		}
		if !slices.Contains(got, "config-programs") {
			t.Errorf("Status %d inside the window started %q, want the configuration read", i+1, got)
		}
		if slices.Contains(got, verbIncludeSet().Name) {
			t.Errorf("Status %d inside the window started %q, want no include read: it keeps nothing", i+1, got)
		}
	}
}

// TestNoReadIsKeptBelowTheTopOfAWorkTree: a Status of a folder with no .git of its own, below the
// top of its work tree, keeps nothing: git looks for the repository in the folders above, which
// the read set does not hold.
//
// What it costs when this fails: a .git made between the folder and the top changes which
// repository git reads, and a kept read answers the old one.
func TestNoReadIsKeptBelowTheTopOfAWorkTree(t *testing.T) {
	t.Parallel()
	repo, _, g, r := keptRepo(t, "[user]\n\tname = a\n")
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	settle(t)
	for i := range 2 {
		got, err := status(t, g, r, sub)
		if err != nil {
			t.Fatalf("Status %d: %v", i+1, err)
		}
		if !slices.Contains(got, "config-programs") {
			t.Errorf("Status %d of a folder below the top started %q, want the configuration read", i+1, got)
		}
	}
}

// TestParseIncludeSetReadsEachPathAsGitDoes: each include value is a path as git reads it: a
// relative one after the folder of the file that names it, the repository's own origin after the
// folder; `~/` from the home; `:(optional)` taken off; and `~user/`, `%(prefix)/`, an empty value,
// an include from no file, or a `~/` with no home, refused. Its absolute paths start at volume,
// which each system's test file sets: on Windows a path from the current drive's root is refused
// (TestParseIncludeSetRefusesAPathFromTheDriveRoot).
func TestParseIncludeSetReadsEachPathAsGitDoes(t *testing.T) {
	t.Parallel()
	root := volume + filepath.Join(string(filepath.Separator), "r")
	home := volume + filepath.Join(string(filepath.Separator), "h")
	entry := func(origin, key, val string) string { return origin + "\x00" + key + "\n" + val + "\x00" }
	got, err := parseIncludeSet([]byte(
		entry("file:.git/config", "include.path", "rel")+
			entry("file:"+volume+"/etc/a", "includeif.onbranch:x.path", volume+"/abs")+
			entry("file:"+volume+"/etc/a", "include.path", "~/h1")+
			entry("file:"+volume+"/etc/a", "include.path", ":(optional)opt")), root, home)
	want := []string{volume + "/abs", volume + "/etc/opt", home + "/h1", root + string(filepath.Separator) + ".git/rel"}
	slices.Sort(want)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("parseIncludeSet: %q, %v; want %q", got, err, want)
	}
	for _, bad := range []string{
		entry("file:/etc/a", "include.path", "~other/x"),
		entry("file:/etc/a", "include.path", "%(prefix)/x"),
		entry("file:/etc/a", "include.path", ""),
		entry("command line:", "include.path", "/x"),
	} {
		if got, err := parseIncludeSet([]byte(bad), root, home); err == nil {
			t.Errorf("parseIncludeSet(%q): %q, <nil>; want it refused", strings.ReplaceAll(bad, "\x00", "|"), got)
		}
	}
	if got, err := parseIncludeSet([]byte(entry("file:/etc/a", "include.path", "~/x")), root, ""); err == nil {
		t.Errorf("parseIncludeSet of ~/ with no home: %q, <nil>; want it refused", got)
	}
}

// TestBaseSetKeepsNothingForAnEnvironmentItDoesNotFollow: an environment that names a git dir, a
// work tree, a common dir, a system file, an XDG folder, a GIT_CONFIG_* pair, or a variable twice,
// or that lacks GIT_CONFIG_NOSYSTEM=1, has no read set, so nothing under it is kept.
func TestBaseSetKeepsNothingForAnEnvironmentItDoesNotFollow(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	git := gittest.GitPath(t)
	home := t.TempDir()
	base := []string{"GIT_CONFIG_NOSYSTEM=1", "HOME=" + home}
	if _, ok := baseSet(git, repo, base); !ok {
		t.Fatalf("baseSet of a plain environment: not known")
	}
	for _, add := range []string{
		"GIT_DIR=" + repo, "GIT_WORK_TREE=" + repo, "GIT_COMMON_DIR=" + repo, "GIT_CONFIG=/x",
		"GIT_CONFIG_SYSTEM=/x", "XDG_CONFIG_HOME=/x", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_PARAMETERS='a.b=c'",
		"GIT_CEILING_DIRECTORIES=/", "HOME=/other",
	} {
		if set, ok := baseSet(git, repo, append(slices.Clone(base), add)); ok {
			t.Errorf("baseSet with %s: %q, known; want not known", add, set)
		}
	}
	if set, ok := baseSet(git, repo, []string{"HOME=" + home}); ok {
		t.Errorf("baseSet with no GIT_CONFIG_NOSYSTEM=1: %q, known; want not known", set)
	}
}
