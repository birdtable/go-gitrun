package gitrun

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// counts is what the test's http server saw of the requests made to it: how many, how many
// carried each key the account's configuration plants, and how many the helper's login.
type counts struct {
	asked, signed                       int
	header, urlHeader, included, cookie int
	rewritten                           int
}

// seen is counts under the lock the server's handler and the test share.
type seen struct {
	mu sync.Mutex
	c  counts
}

// take is the counts so far.
func (s *seen) take() counts {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.c
}

// plant is an account whose global configuration names a credential helper and, beside it, every
// credential-bearing key a helper-only run must not take: http.extraHeader, http.<url>.extraHeader,
// a url.<base>.insteadOf whose base holds a user and password, http.cookieFile, core.askPass, and an
// http.extraHeader in a file it includes. url is a remote on an http server that asks for a login;
// s counts what reached it.
type plant struct {
	url, home, helperLog, askMark string
	s                             *seen
}

func plantAccount(t *testing.T) *plant {
	t.Helper()
	p := &plant{home: t.TempDir(), s: &seen{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.s.mu.Lock()
		defer p.s.mu.Unlock()
		c := &p.s.c
		c.asked++
		for _, h := range []struct {
			n    *int
			name string
		}{{&c.header, "X-Account"}, {&c.urlHeader, "X-Url"}, {&c.included, "X-Included"}, {&c.cookie, "Cookie"}} {
			if r.Header.Get(h.name) != "" {
				*h.n++
			}
		}
		u, _, ok := r.BasicAuth()
		if ok && u == "planted" {
			c.rewritten++
		}
		if !ok || u != "acme" {
			w.Header().Set("WWW-Authenticate", `Basic realm="acme"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		c.signed++
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	p.url = base + "acme.git"
	dir := t.TempDir()
	helper, ask, cookies, inc := filepath.Join(dir, "helper"), filepath.Join(dir, "ask"), filepath.Join(dir, "cookies"), filepath.Join(dir, "included")
	p.helperLog, p.askMark = filepath.Join(dir, "helper.log"), filepath.Join(dir, "ask.mark")
	writeFile(t, helper, fmt.Sprintf("#!/bin/sh\ncat >/dev/null\necho \"$1\" >> '%s'\n[ \"$1\" = get ] && printf 'username=acme\\npassword=example\\n'\nexit 0\n", slash(p.helperLog)), 0o700)
	writeFile(t, ask, fmt.Sprintf("#!/bin/sh\necho \"$*\" >> '%s'\necho planted\n", slash(p.askMark)), 0o700)
	host := strings.TrimPrefix(srv.URL, "http://")
	host, _, _ = strings.Cut(host, ":")
	writeFile(t, cookies, host+"\tFALSE\t/\tFALSE\t0\tplanted\tyes\n", 0o600)
	writeFile(t, inc, "[http]\n\textraHeader = X-Included: planted\n", 0o600)
	// The include comes before [http "<url>"]: git drops an http.extraHeader for every URL that it
	// reads after one for the URL itself, so an include placed after it would plant nothing.
	cfg := fmt.Sprintf("[credential]\n\thelper = %s\n[include]\n\tpath = %s\n[http]\n\textraHeader = X-Account: planted\n\tcookieFile = %s\n"+
		"[http %q]\n\textraHeader = X-Url: planted\n[url %q]\n\tinsteadOf = %s\n[core]\n\taskPass = %s\n",
		slash(helper), slash(inc), slash(cookies), base, strings.Replace(base, "://", "://planted:planted@", 1), base, slash(ask))
	writeFile(t, filepath.Join(p.home, ".gitconfig"), cfg, 0o600)
	return p
}

// lsRemote is a Login ls-remote of p's remote over http, with or without NoAccount, on g. It
// answers the run's error, which is git's own: the remote holds no repository.
func (p *plant) lsRemote(t *testing.T, g *Git, noAccount bool) error {
	t.Helper()
	text := NewKind("text", func(string) error { return nil }, nil)
	v := Verb{
		Name: "ls-remote", Max: maxStdout, Writes: true, Transports: []string{"http"}, Login: true, NoAccount: noAccount,
		Args: []Arg{Word("ls-remote"), Slot(text)},
	}
	p.s.mu.Lock()
	p.s.c = counts{}
	p.s.mu.Unlock()
	if err := os.Remove(p.helperLog); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	_, err := g.Run(t.Context(), t.TempDir(), v, Input{Hooks: value(t, Path(), t.TempDir())}, value(t, text, p.url))
	return err
}

// helperOnly fails t for each key of p's account beyond its helper that reached the server in the
// last run, and where the helper was not asked, or its login did not reach the server.
func (p *plant) helperOnly(t *testing.T, what string, err error) {
	t.Helper()
	s := p.s.take()
	if s.asked == 0 {
		t.Fatalf("%s: git never asked the server: %v", what, err)
	}
	for _, c := range []struct {
		n   int
		key string
	}{
		{s.header, "http.extraHeader"}, {s.urlHeader, "http.<url>.extraHeader"},
		{s.included, "included http.extraHeader"}, {s.cookie, "http.cookieFile's cookie"},
		{s.rewritten, "url.<base>.insteadOf's user"},
	} {
		if c.n > 0 {
			t.Errorf("%s: %d of %d requests carried the account's %s, beyond its helper (%v)", what, c.n, s.asked, c.key, err)
		}
	}
	if s.signed == 0 {
		t.Errorf("%s: no request carried the helper's login (%v)", what, err)
	}
	if b, rerr := os.ReadFile(p.helperLog); rerr != nil || !strings.Contains(string(b), "get") {
		t.Errorf("%s: the account's helper was not asked: %q %v", what, b, rerr)
	}
	if b, rerr := os.ReadFile(p.askMark); rerr == nil {
		t.Errorf("%s: the account's core.askPass ran: %q", what, b)
	}
}

// TestAHelperOnlyLsRemoteSendsNothingElseOfTheAccount: a real git's Login ls-remote with NoAccount,
// over http to a server that asks for a login, under an account whose global configuration names a
// credential helper beside http.extraHeader, http.<url>.extraHeader, a url.<base>.insteadOf whose
// base holds a user, http.cookieFile, core.askPass and an include of a file naming another
// http.extraHeader:
//   - the run asks the account's helper, and its login reaches the server;
//   - no request carries either header, the included header, the cookie or the rewritten user, and
//     the askPass program never runs;
//   - this holds on a Git that has kept no configuration read, and on one that has just run the
//     same ls-remote without NoAccount and kept its reads, and that run (the whole configuration,
//     read on purpose) carries every planted key, so the plants are where git looks.
//
// On Windows no read is kept (keepsConfigs), so both helper-only runs are cold there.
//
// What it costs when this fails: a caller that logs in as an account with its helpers alone sends
// that account's headers, cookies or embedded login to the remote, which the caller never meant to
// hand them.
func TestAHelperOnlyLsRemoteSendsNothingElseOfTheAccount(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)

	t.Run("cold", func(t *testing.T) {
		t.Parallel()
		p := plantAccount(t)
		err := p.lsRemote(t, newGit(t, git, &runs{}, WithHome(p.home)), true)
		p.helperOnly(t, "a helper-only ls-remote on a Git that has kept nothing", err)
	})

	t.Run("after a whole-configuration run", func(t *testing.T) {
		t.Parallel()
		p := plantAccount(t)
		g := newGit(t, git, &runs{}, WithHome(p.home))
		err := p.lsRemote(t, g, false)
		whole := p.s.take()
		if whole.header == 0 || whole.urlHeader == 0 || whole.included == 0 || whole.cookie == 0 || whole.rewritten == 0 {
			t.Errorf("a Login ls-remote without NoAccount: header %d, url header %d, included %d, cookie %d, rewritten %d of %d requests (%v), want each above 0, so the plants are where git looks",
				whole.header, whole.urlHeader, whole.included, whole.cookie, whole.rewritten, whole.asked, err)
		}
		for i := range 2 {
			err := p.lsRemote(t, g, true)
			p.helperOnly(t, fmt.Sprintf("helper-only ls-remote %d after a whole-configuration run on the same Git", i+1), err)
		}
	})
}
