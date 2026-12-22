package gitrun

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestALoginFetchRunsTheAccountsHelpersAlone: a real git's Login fetch, under WithHome, from a
// server that answers 401, runs the credential helper the account's own configuration names, and
// none other:
//   - the account's credential.helper runs, and the fetch fails at the prompt;
//   - the repository's credential.helper and credential.<url>.helper do not, nor the account's
//     credential.<url>.helper for another address;
//   - the same fetch without Login runs no helper at all;
//   - the observer's Ran.Argv has the resets, then the account's pair as loginShown, then the
//     verb's own -c pairs, and no helper's path;
//   - a Login verb with no WithHome, with NoHome or with Input.Home is ErrSlots, one with no
//     Transports ErrUnknownVerb, and the account's helper with no value, or under a key holding an
//     =, a *Failed: each started no fetch, and ran no helper.
//
// What it costs when this fails: a fetch logs in with a program the repository names, or with the
// account's helper for another address, on the caller's account; or Ran.Argv carries a helper line
// that holds a password to the caller's log.
func TestALoginFetchRunsTheAccountsHelpersAlone(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="probe"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	git := gittest.GitPath(t)
	text := NewKind("text", func(string) error { return nil }, nil)
	hooks := func() Input { return Input{Hooks: value(t, Path(), t.TempDir())} }
	fetch := func(login bool) Verb {
		return Verb{
			Name: "fetch", Max: maxStdout, Writes: true, Transports: []string{"https"}, Login: login,
			Args: []Arg{Word("-c"), Word("http.sslVerify=false"), Word("fetch"), Slot(text), Word("HEAD")},
		}
	}
	url := value(t, text, srv.URL+"/r.git")
	// setup is a repository naming helpers B and C, and a home naming A and, for another address,
	// D, with home's text after; marks is A's, B's, C's and D's, in order.
	setup := func(t *testing.T, home string) (repo, homeDir string, marks [4]string) {
		t.Helper()
		var progs [4]string
		repo, progs[0], marks[0] = planted(t)
		for i := 1; i < 4; i++ {
			_, progs[i], marks[i] = planted(t)
		}
		appendConfig(t, repo, fmt.Sprintf("[credential]\n\thelper = %s\n[credential %q]\n\thelper = %s\n", slash(progs[1]), srv.URL, slash(progs[2])))
		homeDir = t.TempDir()
		writeFile(t, filepath.Join(homeDir, ".gitconfig"), fmt.Sprintf("[credential]\n\thelper = %s\n[credential \"https://other.example\"]\n\thelper = %s\n%s", slash(progs[0]), slash(progs[3]), home), 0o600)
		return repo, homeDir, marks
	}
	others := func(t *testing.T, what string, marks [4]string, err error) {
		t.Helper()
		for i, who := range []string{"the repository's credential.helper", "the repository's credential.<url>.helper", "the account's credential.<url>.helper for another address"} {
			if b, rerr := os.ReadFile(marks[i+1]); rerr == nil {
				t.Errorf("%s: %s ran (%q); the run gave %v", what, who, b, err)
			}
		}
	}

	t.Run("the account's helper", func(t *testing.T) {
		t.Parallel()
		repo, home, marks := setup(t, "")
		r := &runs{}
		g := newGit(t, git, r, WithHome(home))
		_, err := g.Run(t.Context(), repo, fetch(true), hooks(), url)
		others(t, "a Login fetch", marks, err)
		if b, rerr := os.ReadFile(marks[0]); rerr != nil || !strings.Contains(string(b), " get") {
			t.Errorf("a Login fetch: the account's credential.helper did not run (%q, %v); the run gave %v", b, rerr, err)
		}
		if err == nil {
			t.Error("a Login fetch from a server that answers 401: <nil>, want it to fail at the prompt")
		}
		var ran []string
		for _, x := range r.list() {
			if x.Verb == "fetch" {
				ran = x.Argv
			}
		}
		want := slices.Concat(transportResets(), []string{
			"-c", "credential.helper=" + loginShown, "-c", "credential.https://other.example.helper=" + loginShown, "-c", "http.sslVerify=false",
		})
		if len(ran) < len(want)+1 || !slices.Equal(ran[1:len(want)+1], want) {
			t.Errorf("a Login fetch: Ran.Argv %q, want %q after git's path", ran, want)
		}
		hidesHelper(t, "a Login fetch", r, marks[0], marks[3])
	})

	t.Run("no Login", func(t *testing.T) {
		t.Parallel()
		repo, home, marks := setup(t, "")
		g := newGit(t, git, &runs{}, WithHome(home))
		_, err := g.Run(t.Context(), repo, fetch(false), hooks(), url)
		others(t, "a fetch without Login", marks, err)
		noMark(t, "a fetch without Login", marks[0], err)
	})

	t.Run("refused", func(t *testing.T) {
		t.Parallel()
		noTransports := Verb{Name: "fetch", Args: []Arg{Word("fetch"), Slot(text), Word("HEAD")}, Max: maxStdout, Writes: true, Login: true}
		noHome := fetch(true)
		noHome.NoHome = true
		// homed is a Writes verb's Input with a home of the run's own.
		homed := func(t *testing.T) Input {
			t.Helper()
			in := hooks()
			in.Home = value(t, Path(), t.TempDir())
			return in
		}
		for _, c := range []struct {
			name    string
			home    bool
			homeCfg string
			v       Verb
			in      func(t *testing.T) Input
			want    error
		}{
			{"no WithHome", false, "", fetch(true), nil, ErrSlots},
			{"NoHome", true, "", noHome, homed, ErrSlots},
			{"Input.Home", true, "", fetch(true), homed, ErrSlots},
			{"no Transports", true, "", noTransports, nil, ErrUnknownVerb},
			{"a helper with no value", true, "[credential \"https://third.example\"]\n\thelper\n", fetch(true), nil, nil},
			{"a key holding an =", true, "[credential \"https://third.example/?a=b\"]\n\thelper = x\n", fetch(true), nil, nil},
		} {
			repo, home, marks := setup(t, c.homeCfg)
			var opts []Option
			if c.home {
				opts = append(opts, WithHome(home))
			}
			r := &runs{}
			g := newGit(t, git, r, opts...)
			in := hooks()
			if c.in != nil {
				in = c.in(t)
			}
			_, err := g.Run(t.Context(), repo, c.v, in, url)
			others(t, c.name, marks, err)
			noMark(t, c.name, marks[0], err)
			if _, failed := errors.AsType[*Failed](err); c.want == nil && !failed {
				t.Errorf("%s: %v, want a *Failed", c.name, err)
			} else if c.want != nil && !errors.Is(err, c.want) {
				t.Errorf("%s: %v, want %v", c.name, err, c.want)
			}
			if slices.Contains(r.verbs(), "fetch") {
				t.Errorf("%s: the fetch started: %q", c.name, r.verbs())
			}
		}
	})
}

// TestALoginNoAccountRunTakesTheAccountsHelpersAlone: a real git's Login fetch with NoAccount, under
// WithHome, whose home's configuration names a hook (hook.x.command and hook.x.event, on
// reference-transaction, an event a fetch fires), a
// credential.helper, and a url.<base>.insteadOf that sends every file:// and https:// address to a
// folder that is not there:
//   - from a file:// remote, the fetch runs and succeeds: the hook read did not read the account's
//     hook keys, and the fetch did not read its insteadOf; Ran.Argv has the resets, then the
//     account's credential.helper pair as loginShown, and nothing the observer is given names the
//     helper;
//   - from a server that answers 401, the account's credential.helper runs, as the -c pair names
//     it, and the fetch fails at the prompt, not at the insteadOf;
//   - the same file:// fetch with Login and no NoAccount is a *NotReady, HookConfig, on git 2.54
//     and later, with no fetch started; before 2.54 it fails, the insteadOf read;
//   - with no hook keys in the home, that fetch fails on every git, so the insteadOf is where git
//     looks;
//   - the hook's program never runs.
//
// What it costs when this fails: a caller whose account keeps hooks in its global configuration
// cannot log in without copying the account's home; or a NoAccount Login run reads the account's
// configuration, its hooks and its address rewrites, on the caller's account.
func TestALoginNoAccountRunTakesTheAccountsHelpersAlone(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="probe"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	git := gittest.GitPath(t)
	text := NewKind("text", func(string) error { return nil }, nil)
	hooks := func() Input { return Input{Hooks: value(t, Path(), t.TempDir())} }
	fetch := func(transport string, noAccount bool, args ...Arg) Verb {
		return Verb{
			Name: "fetch", Max: maxStdout, Writes: true, Transports: []string{transport}, Login: true, NoAccount: noAccount,
			Args: append(args, Word("fetch"), Slot(text), Word("HEAD")),
		}
	}
	fileURL := value(t, text, "file:///"+strings.TrimPrefix(slash(remote(t)), "/"))
	// setup is a repository to fetch into, and a home naming the account's helper, the insteadOf
	// and, when hooked, the hook; marks is the helper's and the hook's.
	setup := func(t *testing.T, hooked bool) (repo, home string, marks [2]string) {
		t.Helper()
		var progs [2]string
		repo, progs[0], marks[0] = planted(t)
		_, progs[1], marks[1] = planted(t)
		cfg := fmt.Sprintf("[credential]\n\thelper = %s\n[url \"file:///gone/\"]\n\tinsteadOf = file:///\n\tinsteadOf = https://\n", slash(progs[0]))
		if hooked {
			cfg += fmt.Sprintf("[hook \"x\"]\n\tcommand = %s\n\tevent = reference-transaction\n", slash(progs[1]))
		}
		home = t.TempDir()
		writeFile(t, filepath.Join(home, ".gitconfig"), cfg, 0o600)
		return repo, home, marks
	}

	t.Run("file, NoAccount", func(t *testing.T) {
		t.Parallel()
		repo, home, marks := setup(t, true)
		r := &runs{}
		_, err := newGit(t, git, r, WithHome(home)).Run(t.Context(), repo, fetch("file", true), hooks(), fileURL)
		noMark(t, "a NoAccount Login fetch, the hook", marks[1], err)
		if err != nil {
			t.Errorf("a NoAccount Login fetch from a file:// remote: %v, want it to run, reading no hook and no insteadOf of the account's", err)
		}
		var ran []string
		for _, x := range r.list() {
			if x.Verb == "fetch" {
				ran = x.Argv
			}
		}
		want := slices.Concat(transportResets(), []string{"-c", "credential.helper=" + loginShown})
		if len(ran) < len(want)+1 || !slices.Equal(ran[1:len(want)+1], want) {
			t.Errorf("a NoAccount Login fetch: Ran.Argv %q, want %q after git's path", ran, want)
		}
		hidesHelper(t, "a NoAccount Login fetch", r, marks[0])
	})

	t.Run("https, NoAccount", func(t *testing.T) {
		t.Parallel()
		repo, home, marks := setup(t, true)
		g := newGit(t, git, &runs{}, WithHome(home))
		_, err := g.Run(t.Context(), repo, fetch("https", true, Word("-c"), Word("http.sslVerify=false")), hooks(), value(t, text, srv.URL+"/r.git"))
		noMark(t, "a NoAccount Login fetch from https, the hook", marks[1], err)
		if b, rerr := os.ReadFile(marks[0]); rerr != nil || !strings.Contains(string(b), " get") {
			t.Errorf("a NoAccount Login fetch from https: the account's credential.helper did not run (%q, %v); the run gave %v", b, rerr, err)
		}
		if _, ok := errors.AsType[*NotReady](err); ok || err == nil {
			t.Errorf("a NoAccount Login fetch from a server that answers 401: %v, want it to fail at the prompt", err)
		}
	})

	t.Run("Login without NoAccount", func(t *testing.T) {
		t.Parallel()
		repo, home, marks := setup(t, true)
		r := &runs{}
		g := newGit(t, git, r, WithHome(home))
		_, err := g.Run(t.Context(), repo, fetch("file", false), hooks(), fileURL)
		noMark(t, "a Login fetch, the hook", marks[1], err)
		found, verr := g.version(t.Context(), git, repo)
		if verr != nil {
			t.Fatal(verr)
		}
		nr, ok := errors.AsType[*NotReady](err)
		switch {
		case found.atLeast(2, 54) && (!ok || nr.Reason != HookConfig):
			t.Errorf("a Login fetch whose account names a hook, on git %s: %v, want a *NotReady, HookConfig", found.text, err)
		case found.atLeast(2, 54) && slices.Contains(r.verbs(), "fetch"):
			t.Errorf("a Login fetch whose account names a hook, on git %s: the fetch started: %q", found.text, r.verbs())
		case err == nil:
			t.Errorf("a Login fetch whose account sends file:// elsewhere, on git %s: <nil>, want it to fail", found.text)
		}
	})

	t.Run("the insteadOf, read", func(t *testing.T) {
		t.Parallel()
		repo, home, _ := setup(t, false)
		_, err := newGit(t, git, &runs{}, WithHome(home)).Run(t.Context(), repo, fetch("file", false), hooks(), fileURL)
		if err == nil {
			t.Error("a Login fetch whose account sends file:// elsewhere: <nil>, want it to fail, so the plant is where git looks")
		}
	})
}

// hidesHelper fails when a run r recorded names, anywhere in what the observer is given, the folder
// of a helper of the account's, each planted beside its mark in marks.
func hidesHelper(t *testing.T, what string, r *runs, marks ...string) {
	t.Helper()
	for _, x := range r.list() {
		told := fmt.Sprintf("%+v", x)
		for _, mark := range marks {
			if dir := filepath.Dir(mark); strings.Contains(told, dir) || strings.Contains(told, slash(dir)) {
				t.Errorf("%s: %s's Ran names the account's helper in %s: %s", what, x.Verb, dir, told)
			}
		}
	}
}

// TestShownArgsHidesEachHelperPairWhereverItStands: with a pair before a login's helper pairs, which
// no run of today puts there, shownArgs gives that pair and the verb's own arguments as they are and
// each helper pair as loginShown, under its key with no user name, one that stands twice both times.
// The arguments git is given are not changed. It starts no git.
//
// What it costs when this fails: a pair added before the helpers one day shows the caller's log a
// helper line, which can hold a password, or the user name in a helper's address.
func TestShownArgsHidesEachHelperPairWhereverItStands(t *testing.T) {
	t.Parallel()
	in := Input{login: [][2]string{
		{"credential.helper", "first --of the account"},
		{"credential.https://someone@localhost:8443.helper", "second"},
		{"credential.helper", "first --of the account"},
	}}
	front, rest := []string{"-c", "a.pair=in front"}, []string{"-c", "http.sslVerify=false", "fetch", "HEAD"}
	args := slices.Concat(transportResets(), front, loginPairs(in), rest)
	given := slices.Clone(args)
	want := slices.Concat(transportResets(), front, []string{
		"-c", "credential.helper=" + loginShown,
		"-c", "credential.https://localhost:8443.helper=" + loginShown,
		"-c", "credential.helper=" + loginShown,
	}, rest)
	if got := shownArgs(in, args); !slices.Equal(got, want) {
		t.Errorf("shownArgs with a pair before the helpers: %q, want %q", got, want)
	}
	if !slices.Equal(args, given) {
		t.Errorf("shownArgs changed the arguments git is given: %q, want %q", args, given)
	}
}
