package gitrun

import (
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// tipOID is the object the one branch of a signing server is at.
const tipOID = "1111111111111111111111111111111111111111"

// logins is the login each request to a server came with, in order: a user's name, "" for none, and
// "header" for a request that carried a header the helper's home plants.
type logins struct {
	mu  sync.Mutex
	all []string
}

func (l *logins) list() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.all)
}

// signing is an https server that answers a request 401 until it logs in as acme, and then with
// then, or, for a nil then, as a repository whose one branch is main; and the logins it saw.
func signing(t *testing.T, then http.HandlerFunc) (*httptest.Server, *logins) {
	t.Helper()
	l := &logins{}
	pkt := func(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }
	if then == nil {
		then = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
			fmt.Fprint(w, pkt("# service=git-upload-pack\n")+"0000"+pkt(tipOID+" refs/heads/main\x00agent=probe\n")+"0000")
		}
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok && r.Header.Get("Authorization") != "" {
			user = "another scheme"
		}
		if r.Header.Get("X-Planted") != "" {
			user = "header"
		}
		l.mu.Lock()
		l.all = append(l.all, user)
		l.mu.Unlock()
		if user != "acme" || password != "example" {
			w.Header().Set("WWW-Authenticate", `Basic realm="acme"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		then(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, l
}

// asker is a Helper of a test's own, a script in a folder whose name holds what sh reads, and the
// log it adds each of its runs to. It answers the login of acme for host alone. more is lines of sh
// it runs before it answers.
func asker(t *testing.T, host, more string) (h *Helper, log string) {
	t.Helper()
	log = filepath.Join(t.TempDir(), "log")
	prog := filepath.Join(t.TempDir(), "it's $HOME; a & b", "helper")
	writeFile(t, prog, `#!/bin/sh
log='`+slash(log)+`'
[ -z "$PROBE_NESTED" ] || { echo nested >> "$log"; exit 0; }
in=$(cat)
{
	echo run
	for a in "$@"; do printf 'arg %s\n' "$a"; done
	env | sed 's/^/env /'
	printf 'mark %s\n' "$(git config --get probe.mark)"
	printf 'planted %s\n' "$(git config --get probe.planted)"
	printf 'at %s\n' "$(cat here 2>/dev/null)"
	printf '%s\n' "$in" | sed 's/^/in /'
} >> "$log"
for last in "$@"; do :; done
[ "$last" = get ] || exit 0
`+more+`
case "$in" in *'host=`+host+`'*) printf 'username=acme\npassword=example\n' ;; esac
exit 0
`, 0o700)
	return &Helper{Program: prog, Home: t.TempDir()}, log
}

// call is one run of an asker, as it logged it: mark and planted are what a git it starts reads of
// probe.mark and probe.planted, and at is what the file here of the folder it is in holds.
type call struct {
	args, in          []string
	env               map[string]string
	mark, planted, at string
}

// calls is every run an asker logged in log, and whether it was called by a git it had started.
func calls(t *testing.T, log string) (all []call, nested bool) {
	t.Helper()
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the helper did not run: %v", err)
	}
	for line := range strings.Lines(string(b)) {
		kind, text, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		if kind == "run" {
			all = append(all, call{env: map[string]string{}})
		}
		if kind == "nested" {
			nested = true
		}
		if len(all) == 0 {
			continue
		}
		c := &all[len(all)-1]
		switch kind {
		case "arg":
			c.args = append(c.args, text)
		case "in":
			c.in = append(c.in, text)
		case "planted":
			c.planted = text
		case "at":
			c.at = text
		case "mark":
			c.mark = text
		case "env":
			name, v, _ := strings.Cut(text, "=")
			c.env[strings.ToUpper(name)] = v
		}
	}
	return all, nested
}

// certificate is a file that holds srv's certificate, for http.sslCAInfo.
func certificate(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ca.pem")
	writeFile(t, path, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})), 0o600)
	return slash(path)
}

// TestAHelperIsTheOnlyOneOfItsRunAndGetsItsPartsWhole: a real git's RemoteRefsOf, and a caller's
// ls-remote in a repository whose configuration names a helper for all urls and one for the
// server's, from an https server that asks for a login, with a Helper whose Program, Args and, on
// Windows, Env hold spaces, quotes, $, ; and a backslash:
//   - the run logs in and answers the server's branch, and the helper is asked to get the login and
//     then to store it; neither of the repository's helpers is ever started;
//   - each part reaches the helper as it was given, Home as HOME, and on Windows as USERPROFILE;
//   - no variable of kept reaches it, and none that holds the path of git's empty home;
//   - git reads neither the .netrc nor the .gitconfig planted in Home, and the git the helper starts
//     reads that .gitconfig;
//   - the helper starts in Home, and a git it starts there reads no key of the repository's;
//   - no run before the one that talks to the server has the helper's line, whose place is right
//     after the resets.
//
// What it costs when this fails: a login goes to a program the repository names; a path with a quote
// in it runs as sh's own words; or git sends a login its caller never named.
func TestAHelperIsTheOnlyOneOfItsRunAndGetsItsPartsWhole(t *testing.T) {
	t.Parallel()
	path := gittest.GitPath(t)
	for _, by := range []string{"RemoteRefsOf", "ls-remote"} {
		t.Run(by, func(t *testing.T) {
			t.Parallel()
			srv, seen := signing(t, nil)
			h, log := asker(t, strings.TrimPrefix(srv.URL, "https://"), "")
			h.Args = []string{"a b", "it's", "$HOME", "; exit 3", `"q"`, `back\slash`, "`x`", "", "*"}
			h.Env = map[string]string{}
			for _, name := range helperNames() {
				h.Env[name] = `C:\it's $HOME; a`
			}
			for _, name := range []string{".netrc", "_netrc"} {
				writeFile(t, filepath.Join(h.Home, name), "machine 127.0.0.1 login planted password planted\n", 0o600)
			}
			writeFile(t, filepath.Join(h.Home, ".gitconfig"), "[http]\n\textraHeader = X-Planted: yes\n[probe]\n\tmark = home\n", 0o600)
			writeFile(t, filepath.Join(h.Home, "here"), "home\n", 0o600)
			repo, all, allMark := planted(t)
			_, one, oneMark := planted(t)
			appendConfig(t, repo, fmt.Sprintf("[probe]\n\tplanted = repository\n[credential]\n\thelper = %s\n[credential %q]\n\thelper = %s\n", slash(all), srv.URL, slash(one)))
			ca := "http.sslCAInfo=" + certificate(t, srv)
			r := &runs{}
			g := newGit(t, path, r)
			var err error
			var got string
			if by == "RemoteRefsOf" {
				var refs []RemoteRef
				refs, err = g.RemoteRefsOf(t.Context(), srv.URL+"/r.git", Transport{Transports: []string{"https"}, Config: []string{ca}, Access: Access{Helper: h}}, AllRefs())
				got = fmt.Sprint(refs)
			} else {
				v := Verb{Name: "ls-remote", Args: words("-c", ca, "ls-remote", srv.URL+"/r.git"), Max: maxStdout, Writes: true, Transports: []string{"https"}}
				var out []byte
				out, err = g.Run(t.Context(), repo, v, emptyHome(t, Access{Helper: h}))
				got = string(out)
			}
			if err != nil || !strings.Contains(got, tipOID) {
				t.Errorf("a run that logs in by a Helper: %q, %v, want the server's branch at %s", got, err, tipOID)
			}
			for _, mark := range []string{allMark, oneMark} {
				if b, rerr := os.ReadFile(mark); rerr == nil {
					t.Errorf("a helper the repository names ran: %q", b)
				}
			}
			if users := seen.list(); slices.ContainsFunc(users, func(u string) bool { return u != "" && u != "acme" }) {
				t.Errorf("the server saw the logins %q, want none but the helper's, acme", users)
			}
			list := r.list()
			if len(list) == 0 {
				t.Fatal("the observer saw no run")
			}
			ran := list[len(list)-1]
			for _, x := range list[:len(list)-1] {
				if strings.Contains(strings.Join(x.Argv, "\n"), h.line()) {
					t.Errorf("%s, before the run, has the helper's line: %q", x.Verb, x.Argv)
				}
			}
			want := slices.Concat(transportResets(), []string{"-c", "credential.helper=" + h.line(), "-c", ca})
			if len(ran.Argv) <= len(want) || !slices.Equal(ran.Argv[1:len(want)+1], want) {
				t.Errorf("Ran.Argv %q, want %q after git's path", ran.Argv, want)
			}
			var gitHome string
			for _, kv := range ran.Env {
				if envKey(kv) == "HOME" {
					gitHome = strings.TrimPrefix(kv, "HOME=")
				}
			}
			if gitHome == "" {
				t.Errorf("Ran.Env %q has no HOME", ran.Env)
			}
			askedWhole(t, h, log, gitHome)
		})
	}
}

// kept is the variables of the run's own that no helper is handed, written out here so that a name
// lost from helperUnsets fails a test.
func kept() []string {
	return []string{
		"GIT_CONFIG_GLOBAL", "XDG_CONFIG_HOME", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
		"GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
		"GIT_PREFIX", "GIT_SHALLOW_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
	}
}

// askedWhole fails unless h was run twice, to get a login and to store it, each time with its Args,
// its Home and its Env as they were given, with no variable of kept and none that holds
// gitHome, the home of the git that asked, and with its own Home's configuration for a git it starts.
func askedWhole(t *testing.T, h *Helper, log, gitHome string) {
	t.Helper()
	asked, _ := calls(t, log)
	var ops []string
	for _, c := range asked {
		n := len(c.args) - 1
		if n < 0 {
			t.Error("the helper was run with no word of git's")
			continue
		}
		if !slices.Equal(c.args[:n], h.Args) {
			t.Errorf("the helper was run with %q, want %q and git's word", c.args, h.Args)
		}
		ops = append(ops, c.args[n])
		want := maps.Clone(h.Env)
		for _, name := range helperHomes() {
			want[name] = slash(h.Home)
		}
		for name, v := range want {
			if c.env[name] != v {
				t.Errorf("the helper's %s is %q, want %q", name, c.env[name], v)
			}
		}
		for name, v := range c.env {
			if slices.Contains(kept(), name) {
				t.Errorf("the helper was handed %s=%q", name, v)
			}
			if name != "PWD" && name != "OLDPWD" && gitHome != "" && strings.Contains(slash(v), slash(gitHome)) {
				t.Errorf("the helper's %s=%q names git's own home", name, v)
			}
		}
		if c.at != "home" || c.planted != "" {
			t.Errorf("the helper started in a folder whose file here holds %q, and a git it starts reads probe.planted as %q, want its Home and no key of the repository's", c.at, c.planted)
		}
		if c.mark != "home" {
			t.Errorf("a git the helper starts reads probe.mark as %q, want its home's", c.mark)
		}
	}
	if !slices.Equal(ops, []string{"get", "store"}) {
		t.Errorf("the helper was asked to %q, want to get the login and to store it", ops)
	}
}

// TestAGitAHelperStartsDoesNotCallItAgain: a Helper that starts a git of its own, which asks another
// https server that wants a login, is not run by that git; the run it was asked by logs in.
//
// What it costs when this fails: a helper that reads by git starts itself again and again, or gives a
// login for an address its caller's run never named.
func TestAGitAHelperStartsDoesNotCallItAgain(t *testing.T) {
	t.Parallel()
	srv, _ := signing(t, nil)
	other, inner := signing(t, nil)
	h, log := asker(t, strings.TrimPrefix(srv.URL, "https://"),
		"PROBE_NESTED=1 git -c http.sslVerify=false ls-remote '"+other.URL+"/r.git' </dev/null >/dev/null 2>&1")
	g := newGit(t, gittest.GitPath(t), &runs{})
	tr := Transport{Transports: []string{"https"}, Config: []string{"http.sslCAInfo=" + certificate(t, srv)}, Access: Access{Helper: h}}
	if _, err := g.RemoteRefsOf(t.Context(), srv.URL+"/r.git", tr, AllRefs()); err != nil {
		t.Errorf("a run whose helper starts a git: %v", err)
	}
	if _, nested := calls(t, log); nested {
		t.Error("the git the helper started ran the helper")
	}
	if got := inner.list(); len(got) == 0 || slices.ContainsFunc(got, func(u string) bool { return u != "" }) {
		t.Errorf("the server the helper's git asked saw the logins %q, want requests, and no login", got)
	}
}

// TestAHelperWhoseHomeIsNotThereIsNotStarted: a Helper whose Home is no folder is not started, in the
// folder git runs in or any other, and the run ends as one with no login.
//
// What it costs when this fails: a helper starts in the caller's repository, and a git it starts reads
// what the repository's configuration says of logins.
func TestAHelperWhoseHomeIsNotThereIsNotStarted(t *testing.T) {
	t.Parallel()
	srv, seen := signing(t, nil)
	h, log := asker(t, strings.TrimPrefix(srv.URL, "https://"), "")
	h.Home = filepath.Join(h.Home, "gone")
	g := newGit(t, gittest.GitPath(t), &runs{})
	tr := Transport{Transports: []string{"https"}, Config: []string{"http.sslVerify=false"}, Access: Access{Helper: h}}
	_, err := g.RemoteRefsOf(t.Context(), srv.URL+"/r.git", tr, AllRefs())
	if _, ok := errors.AsType[*Exited](err); !ok {
		t.Errorf("a run whose Helper has no Home there: %v, want git's exit", err)
	}
	if b, rerr := os.ReadFile(log); !errors.Is(rerr, os.ErrNotExist) {
		t.Errorf("a Helper whose Home is not there was started: %q, %v", b, rerr)
	}
	if got := seen.list(); len(got) == 0 || slices.Contains(got, "acme") {
		t.Errorf("the server saw the logins %q, want requests, and no login", got)
	}
}

// TestARedirectToAnotherHostGetsNoLogin: a server sends git to another host, once it has taken the
// Helper's login, or before it asks for one, where git asks the helper for the other host by its
// name: that host is asked, no request to it carries a login, and the run fails. After the login git
// asks the helper for no other, and runs it with erase for the first host's.
//
// The erase is git's behaviour and not gitrun's: where that line alone is red, a git has stopped erasing
// a login its server took, no caller is worse off, and it is the row in docs/gitrun.md that changes.
//
// What it costs when this fails: a server a caller logs in to hands the login on to any host it names.
func TestARedirectToAnotherHostGetsNoLogin(t *testing.T) {
	t.Parallel()
	for _, after := range []bool{true, false} {
		t.Run(fmt.Sprintf("after the login %t", after), func(t *testing.T) {
			t.Parallel()
			other, second := signing(t, nil)
			if after { // RED: the other host answers 403, for which git keeps the first host's login.
				other = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					user, _, _ := r.BasicAuth()
					second.mu.Lock()
					second.all = append(second.all, user)
					second.mu.Unlock()
					w.WriteHeader(http.StatusForbidden)
				}))
				t.Cleanup(other.Close)
			}
			// Another host by name, and not by its port alone, which an older curl takes for the same one.
			elsewhere := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
			away := func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, elsewhere+"/r.git/info/refs?service=git-upload-pack", http.StatusFound)
			}
			srv, first := signing(t, away)
			if !after {
				srv = httptest.NewTLSServer(http.HandlerFunc(away))
				t.Cleanup(srv.Close)
			}
			h, log := asker(t, strings.TrimPrefix(srv.URL, "https://"), "")
			g := newGit(t, gittest.GitPath(t), &runs{})
			tr := Transport{Transports: []string{"https"}, Config: []string{"http.sslVerify=false"}, Access: Access{Helper: h}}
			_, err := g.RemoteRefsOf(t.Context(), srv.URL+"/r.git", tr, AllRefs())
			if _, ok := errors.AsType[*Exited](err); !ok {
				t.Errorf("a run sent to a host the helper has no login for: %v, want git's exit", err)
			}
			if got := first.list(); after && !slices.Contains(got, "acme") {
				t.Errorf("the first host saw the logins %q, want the helper's, acme", got)
			}
			if got := second.list(); len(got) == 0 || slices.ContainsFunc(got, func(u string) bool { return u != "" }) {
				t.Errorf("the second host saw the logins %q, want requests, and no login", got)
			}
			all, _ := calls(t, log)
			ran := func(word, url string) bool {
				host := "host=" + strings.TrimPrefix(url, "https://")
				return slices.ContainsFunc(all, func(c call) bool {
					return len(c.args) > 0 && c.args[len(c.args)-1] == word && slices.Contains(c.in, host)
				})
			}
			if got := ran("get", elsewhere); got == after {
				t.Errorf("the helper was asked for the login of the second host, %s: %t, want %t: %+v", elsewhere, got, !after, all)
			}
			if after && !ran("erase", srv.URL) {
				t.Errorf("the helper was not run with erase for the first host, %s: %+v", srv.URL, all)
			}
		})
	}
}

// TestAHelperARunDoesNotTakeStartsNothing: a Helper is refused, and no git started, with ErrSlots
// from Run and with ErrValue from RemoteRefsOf:
//   - by a run whose transports are http or ssh, alone or beside https, and beside an AgentSocket;
//   - beside a credential.helper of the caller's own, in any case, given whole or at a slot;
//   - when its Program or its Home is relative or not given;
//   - when a part holds a NUL or other control character;
//   - when its Env names a variable this system's list does not, another system's among them.
//
// What it costs when this fails: a login goes over http in the clear, a second helper is given or
// stores it, or a value its caller counts on does nothing.
func TestAHelperARunDoesNotTakeStartsNothing(t *testing.T) {
	t.Parallel()
	path, log := logged(t)
	r := &runs{}
	g := newGit(t, path, r)
	prog, home := filepath.Join(t.TempDir(), "helper"), t.TempDir()
	https := []string{"https"}
	text := NewKind("text", func(string) error { return nil }, nil)
	fetch := func(transports []string, pairs ...Arg) Verb {
		return Verb{Name: "fetch", Args: append(pairs, words("fetch", transports[0]+"://h.example/r.git", "HEAD")...), Max: maxStdout, Writes: true, Transports: transports}
	}
	refused := func(name string, transports []string, a Access, pairs ...string) {
		t.Helper()
		var args []Arg
		for _, p := range pairs {
			args = append(args, Word("-c"), Word(p))
		}
		if _, err := g.Run(t.Context(), t.TempDir(), fetch(transports, args...), emptyHome(t, a)); !errors.Is(err, ErrSlots) {
			t.Errorf("a fetch with %s: %v, want ErrSlots", name, err)
		}
		if _, err := g.RemoteRefsOf(t.Context(), transports[0]+"://h.example/r.git", Transport{Transports: transports, Config: pairs, Access: a}, AllRefs()); !errors.Is(err, ErrValue) {
			t.Errorf("RemoteRefsOf with %s: %v, want ErrValue", name, err)
		}
	}
	fine := Access{Helper: &Helper{Program: prog, Home: home}}
	for _, transports := range [][]string{{"http"}, {"ssh"}, {"https", "http"}, {"https", "ssh"}} {
		refused(fmt.Sprintf("a Helper over %q", transports), transports, fine)
	}
	for _, transports := range [][]string{https, {"ssh"}} {
		refused(fmt.Sprintf("a Helper and an AgentSocket over %q", transports), transports, Access{AgentSocket: "/a", Helper: fine.Helper})
	}
	for _, pair := range []string{"credential.helper=store", "Credential.Helper="} {
		refused("a Helper beside "+pair, https, fine, pair)
	}
	parts := map[string]Helper{
		"no Program":            {Home: home},
		"a relative Program":    {Program: "helper", Home: home},
		"no Home":               {Program: prog},
		"a relative Home":       {Program: prog, Home: "home"},
		"a NUL in its Program":  {Program: prog + "\x00", Home: home},
		"a newline in an Arg":   {Program: prog, Home: home, Args: []string{"a", "b\nc"}},
		"an escape in its Home": {Program: prog, Home: home + "\x1b"},
	}
	for _, name := range []string{"APPDATA", "LOCALAPPDATA", "XDG_RUNTIME_DIR", "PATH", "HOME", "appdata", ""} {
		if !slices.Contains(helperNames(), name) {
			parts[fmt.Sprintf("the name %q in its Env", name)] = Helper{Program: prog, Home: home, Env: map[string]string{name: "/a"}}
		}
	}
	for _, name := range helperNames() {
		parts["a newline in its "+name] = Helper{Program: prog, Home: home, Env: map[string]string{name: "a\nb"}}
	}
	for name, h := range parts {
		refused("a Helper with "+name, https, Access{Helper: &h})
	}
	slot := fetch(https, Word("-c"), Joined("credential.helper=", text))
	if _, err := g.Run(t.Context(), t.TempDir(), slot, emptyHome(t, fine), value(t, text, "store")); !errors.Is(err, ErrSlots) {
		t.Errorf("a fetch with a Helper beside a credential.helper at a slot: %v, want ErrSlots", err)
	}
	startedNothing(t, "a Helper a run does not take", log, r)

	if _, err := g.Run(t.Context(), t.TempDir(), slot, emptyHome(t, Access{}), value(t, text, "store")); err != nil {
		t.Errorf("a credential.helper at a slot with no Helper: %v, want it taken", err)
	}
	if _, err := g.Run(t.Context(), t.TempDir(), fetch(https), emptyHome(t, fine)); err != nil {
		t.Errorf("a fetch over https with a Helper: %v, want it taken", err)
	}
}
