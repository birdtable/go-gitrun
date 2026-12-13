package gitrun

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-testkit/fake"
)

// probe is a TLS server that asks every request for a login (401, Basic), so git runs a credential
// helper, and the count of requests it took.
func probe(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	hits := &atomic.Int64{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("WWW-Authenticate", `Basic realm="probe"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	return srv, hits
}

// helperAndRedirect is configuration that names prog as the credential helper, and has the url of
// from read as to's (url.<base>.insteadOf).
func helperAndRedirect(prog, from, to string) string {
	return fmt.Sprintf("[credential]\n\thelper = %s\n[url %q]\n\tinsteadOf = %s/\n", slash(prog), to+"/", from)
}

// asked fails the test unless the caller's helper, which left mark, ran for a login, the server
// the URL names took the run's requests, and the one a configuration's insteadOf names took none.
func asked(t *testing.T, mark string, hits, other *atomic.Int64, err error) {
	t.Helper()
	if b, rerr := os.ReadFile(mark); rerr != nil || !strings.Contains(string(b), " get") {
		t.Errorf("the caller's credential.helper did not run (%q, %v); the run gave %v", b, rerr, err)
	}
	if err == nil {
		t.Error("RemoteRefsOf of a server that answers 401: <nil>, want it to fail at the prompt")
	}
	if hits.Load() == 0 || other.Load() != 0 {
		t.Errorf("the URL's server took %d requests and the insteadOf's %d, want some and none", hits.Load(), other.Load())
	}
}

// TestRemoteRefsOfRunsTheCallersHelperAlone: a real git's RemoteRefsOf of an https URL, on a Git
// whose WithHome folder names a credential helper and a url.<base>.insteadOf that sends the URL to
// another server, over a Transport whose Config names the caller's own helper:
//   - the caller's helper runs, for a login (get), and the run fails at the prompt;
//   - the account's helper does not run, its mark untouched, and the other server takes no request;
//   - the observer's Ran.Argv has gitrun's resets, then the Transport's pairs, and --upload-pack's
//     pin; Ran.Env has GIT_CONFIG_NOSYSTEM, a home that is not the account's, and
//     GIT_CEILING_DIRECTORIES at the run folder's parent; the account's helpers are never read
//     (no Login), and the run's folder is gone afterwards.
//
// What it costs when this fails: gragas's probe of a URL logs in with the account's credentials, or
// a redirect of the account's sends it, with the caller's login, to another host.
func TestRemoteRefsOfRunsTheCallersHelperAlone(t *testing.T) {
	t.Parallel()
	srv, hits := probe(t)
	other, otherHits := probe(t)
	_, account, accountMark := planted(t)
	_, caller, callerMark := planted(t)
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), helperAndRedirect(account, srv.URL, other.URL), 0o600)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r, WithHome(home))
	cfg := []string{"http.sslVerify=false", "credential.helper=" + slash(caller)}

	_, err := g.RemoteRefsOf(t.Context(), srv.URL+"/r.git", Transport{Transports: []string{"https"}, Config: cfg}, AllRefs())
	asked(t, callerMark, hits, otherHits, err)
	if b, rerr := os.ReadFile(accountMark); rerr == nil {
		t.Errorf("the account's credential.helper ran (%q); the run gave %v", b, err)
	}
	var ran *Ran
	for _, x := range r.list() {
		if x.Verb == "config-helpers" {
			t.Errorf("the account's helpers were read, as for a Login verb: %q", x.Argv)
		}
		if x.Verb == "url-ls-remote-all" {
			ran = &x
		}
	}
	if ran == nil {
		t.Fatalf("no ls-remote ran: %q", r.verbs())
	}
	want := slices.Concat(transportResets(), []string{"-c", cfg[0], "-c", cfg[1]})
	if len(ran.Argv) < len(want)+1 || !slices.Equal(ran.Argv[1:len(want)+1], want) || !slices.Contains(ran.Argv, "--upload-pack=git-upload-pack") {
		t.Errorf("Ran.Argv %q, want %q after git's path, and the upload-pack pin", ran.Argv, want)
	}
	for _, e := range []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CEILING_DIRECTORIES=" + filepath.Dir(ran.Dir)} {
		if !slices.Contains(ran.Env, e) {
			t.Errorf("Ran.Env %q lacks %q", ran.Env, e)
		}
	}
	if slices.Contains(ran.Env, "HOME="+home) {
		t.Errorf("Ran.Env %q has the account's home", ran.Env)
	}
	if _, serr := os.Stat(filepath.Dir(ran.Dir)); !errors.Is(serr, fs.ErrNotExist) {
		t.Errorf("the run's folder %q is left: %v", ran.Dir, serr)
	}
}

// TestRemoteRefsOfReadsNoConfigurationButTheCallers: a real git's RemoteRefsOf, with HOME,
// USERPROFILE, XDG_CONFIG_HOME, GIT_CONFIG_GLOBAL and GIT_CONFIG_SYSTEM each naming a configuration
// with a credential helper and a url.<base>.insteadOf that sends the URL to another server, and the
// system's temporary folder inside a repository whose own configuration names the same, on a Git
// made without WithHome: the caller's helper runs, and no other; the other server takes no request.
// It sets the process's environment, so it runs alone.
//
// What it costs when this fails: a probe started in a checkout, or under an account whose
// configuration redirects or logs in, reaches another host or logs in as that account.
func TestRemoteRefsOfReadsNoConfigurationButTheCallers(t *testing.T) {
	srv, hits := probe(t)
	other, otherHits := probe(t)
	git := gittest.GitPath(t)
	repo, caller, callerMark := planted(t)
	var marks []string
	config := func(path string) {
		_, prog, mark := planted(t)
		marks = append(marks, mark)
		writeFile(t, path, helperAndRedirect(prog, srv.URL, other.URL), 0o600)
	}
	home, xdg, files := t.TempDir(), t.TempDir(), t.TempDir()
	config(filepath.Join(home, ".gitconfig"))
	config(filepath.Join(xdg, "git", "config"))
	config(filepath.Join(files, "global"))
	config(filepath.Join(files, "system"))
	_, prog, mark := planted(t)
	marks = append(marks, mark)
	appendConfig(t, repo, helperAndRedirect(prog, srv.URL, other.URL))
	tmp := filepath.Join(repo, "tmp")
	if err := os.Mkdir(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"HOME": home, "USERPROFILE": home, "XDG_CONFIG_HOME": xdg, "GIT_CONFIG_GLOBAL": filepath.Join(files, "global"),
		"GIT_CONFIG_SYSTEM": filepath.Join(files, "system"), "TMPDIR": tmp, "TMP": tmp, "TEMP": tmp,
	} {
		t.Setenv(k, v)
	}
	r := &runs{}
	g := newGit(t, git, r)

	cfg := []string{"http.sslVerify=false", "credential.helper=" + slash(caller)}
	_, err := g.RemoteRefsOf(t.Context(), srv.URL+"/r.git", Transport{Transports: []string{"https"}, Config: cfg}, AllRefs())
	asked(t, callerMark, hits, otherHits, err)
	for i, who := range []string{"HOME's", "XDG_CONFIG_HOME's", "GIT_CONFIG_GLOBAL's", "GIT_CONFIG_SYSTEM's", "the repository's at the run folder"} {
		if b, rerr := os.ReadFile(marks[i]); rerr == nil {
			t.Errorf("%s credential.helper ran (%q); the run gave %v", who, b, err)
		}
	}
	for _, x := range r.list() {
		if x.Verb == "url-ls-remote-all" && !strings.HasPrefix(x.Dir, tmp) {
			t.Errorf("the run's folder %q is not in the temporary folder %q this test set", x.Dir, tmp)
		}
	}
}

// TestRemoteRefsOfAnswersAsRemoteRefs: a real git's RemoteRefsOf of a file:// URL answers what
// RemoteRefs answers of a remote named by that URL: for AllRefs every ref in the remote's order;
// for AllTags each ref under refs/tags/, peeled lines among them; for HeadSymref, HEAD and its
// branch; for TagRef and Ref the ref named alone; for one the remote lacks, an empty list.
//
// What it costs when this fails: gragas reads a remote's refs by URL as it would not by name, and
// takes a tag whose name only ends in the one it asked for, or misses one it has.
func TestRemoteRefsOfAnswersAsRemoteRefs(t *testing.T) {
	t.Parallel()
	url, head, tag, branch := refsURL(t)
	g := newGit(t, gittest.GitPath(t), &runs{})
	file := Transport{Transports: []string{"file"}}
	tags := []RemoteRef{
		{Name: "refs/tags/v1", OID: tag}, {Name: "refs/tags/v1^{}", OID: head}, {Name: "refs/tags/v10", OID: head},
		{Name: "refs/tags/x/refs/tags/v1", OID: head},
	}
	for _, c := range []struct {
		name string
		q    RefQuery
		want []RemoteRef
	}{
		{"AllRefs", AllRefs(), slices.Concat([]RemoteRef{{Name: "HEAD", OID: head}, {Name: branch, OID: head}, {Name: "refs/heads/x/" + branch, OID: head}}, tags)},
		{"AllTags", AllTags(), tags},
		{"HeadSymref", HeadSymref(), []RemoteRef{{Name: "HEAD", OID: head, Symref: branch}}},
		{"TagRef v1", TagRef("v1"), []RemoteRef{{Name: "refs/tags/v1", OID: tag}}},
		{"TagRef v9, which the remote does not have", TagRef("v9"), nil},
		{"Ref of the branch", Ref(branch), []RemoteRef{{Name: branch, OID: head}}},
		{"Ref of a branch the remote does not have", Ref(branch + "-none"), nil},
	} {
		got, err := g.RemoteRefsOf(t.Context(), url, file, c.q)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("RemoteRefsOf of %s: %+v, %v, want %+v", c.name, got, err, c.want)
		}
	}
}

// TestRemoteRefsOfRefusesAURLOrTransportBeforeAnyRun: RemoteRefsOf of each URL a caller must not
// hand git (empty, too long, not UTF-8, a NUL or other control character, a leading -, a remote
// helper's <transport>::<address>, ext:: among them, a password, a host or user starting with -,
// a one-letter host:path, a path with no scheme, a scheme not lower case, or a scheme the
// Transport does not take), of a Transport with no transport, ext, or a Config pair that is no
// transport key's key=value, and of a bad RefQuery, is an ErrValue (ErrBadRev for a TagRef that is
// no TagName), and starts no git at all.
//
// What it costs when this fails: a URL from a manifest runs a program (ext::, a helper, an ssh
// option), sends a password to the observer's log, or reaches a remote by a transport the caller
// did not allow.
func TestRemoteRefsOfRefusesAURLOrTransportBeforeAnyRun(t *testing.T) {
	t.Parallel()
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	https := Transport{Transports: []string{"https"}}
	every := Transport{Transports: []string{"https", "ssh", "file", "ftp"}}
	for _, c := range []struct {
		name, url string
		t         Transport
		q         RefQuery
		want      error
	}{
		{"an empty URL", "", every, AllRefs(), ErrValue},
		{"a URL past 4096 bytes", "https://h.example/" + strings.Repeat("a", maxURL), every, AllRefs(), ErrValue},
		{"a URL that is not UTF-8", "https://h.example/\xff", every, AllRefs(), ErrValue},
		{"a URL with a NUL", "https://h.example/r\x00.git", every, AllRefs(), ErrValue},
		{"a URL with a newline", "https://h.example/r\n.git", every, AllRefs(), ErrValue},
		{"a URL starting with -", "-uhttps://h.example/r.git", every, AllRefs(), ErrValue},
		{"ext::", "ext::sh -c touch% /tmp/pwned", every, AllRefs(), ErrValue},
		{"a remote helper's fd::", "fd::17", every, AllRefs(), ErrValue},
		{"a remote helper's https::", "https::h.example/r.git", every, AllRefs(), ErrValue},
		{"a password in a URL", "https://u:p@h.example/r.git", every, AllRefs(), ErrValue},
		{"an empty password in a URL", "https://u:@h.example/r.git", every, AllRefs(), ErrValue},
		{"an ssh host starting with -", "ssh://-oProxyCommand=x/r.git", every, AllRefs(), ErrValue},
		{"an ssh user starting with -", "ssh://-oProxyCommand=x@h.example/r.git", every, AllRefs(), ErrValue},
		{"a password in an scp-like URL", "u:p@h.example:r.git", every, AllRefs(), ErrValue},
		{"an scp-like host starting with -", "git@-oProxyCommand=x:r.git", every, AllRefs(), ErrValue},
		{"a bracketed scp-like host starting with -", "[-oProxyCommand=x]:r.git", every, AllRefs(), ErrValue},
		{"a one-letter host, a Windows drive", "C:/r.git", every, AllRefs(), ErrValue},
		{"a Windows path", `C:\r.git`, every, AllRefs(), ErrValue},
		{"an absolute path", "/srv/r.git", every, AllRefs(), ErrValue},
		{"a relative path", "./r.git", every, AllRefs(), ErrValue},
		{"a bare name", "r.git", every, AllRefs(), ErrValue},
		{"an upper-case scheme", "HTTPS://h.example/r.git", every, AllRefs(), ErrValue},
		{"an ssh URL over https alone", "ssh://h.example/r.git", https, AllRefs(), ErrValue},
		{"an scp-like URL over https alone", "git@h.example:r.git", https, AllRefs(), ErrValue},
		{"a file URL over https alone", "file:///srv/r.git", https, AllRefs(), ErrValue},
		{"a Transport with no transport", "https://h.example/r.git", Transport{}, AllRefs(), ErrValue},
		{"a Transport of ext", "ext::x", Transport{Transports: []string{"ext"}}, AllRefs(), ErrValue},
		{"a Transport of an upper-case name", "https://h.example/r.git", Transport{Transports: []string{"HTTPS"}}, AllRefs(), ErrValue},
		{"a Config key no transport's", "https://h.example/r.git", Transport{Transports: []string{"https"}, Config: []string{"core.hooksPath=/x"}}, AllRefs(), ErrValue},
		{"a Config upload-pack", "https://h.example/r.git", Transport{Transports: []string{"https"}, Config: []string{"remote.origin.uploadpack=x"}}, AllRefs(), ErrValue},
		{"a Config pair with no =", "https://h.example/r.git", Transport{Transports: []string{"https"}, Config: []string{"credential.helper"}}, AllRefs(), ErrValue},
		{"a Config pair with a NUL", "https://h.example/r.git", Transport{Transports: []string{"https"}, Config: []string{"credential.helper=a\x00b"}}, AllRefs(), ErrValue},
		{"a TagRef that is no TagName", "https://h.example/r.git", https, TagRef("-v1"), ErrBadRev},
		{"a Ref not under refs/", "https://h.example/r.git", https, Ref("heads/main"), ErrValue},
		{"the zero RefQuery", "https://h.example/r.git", https, RefQuery{}, ErrValue},
	} {
		if got, err := g.RemoteRefsOf(t.Context(), c.url, c.t, c.q); !errors.Is(err, c.want) {
			t.Errorf("RemoteRefsOf of %s: %+v, %v, want %v", c.name, got, err, c.want)
		}
	}
	if got := r.verbs(); len(got) != 0 {
		t.Errorf("a git was started: %q", got)
	}
}

// TestRemoteRefsOfReadsTheTransportOfAURL: urlScheme reads each URL form RemoteRefsOf takes as
// the transport git reaches it by: scheme:// as its scheme, with a user and a port or without, and
// an scp-like [user@]host:path, bracketed or not, as ssh.
//
// What it costs when this fails: a URL git reaches by ssh is checked as https, and runs over a
// transport the caller did not allow.
func TestRemoteRefsOfReadsTheTransportOfAURL(t *testing.T) {
	t.Parallel()
	for url, want := range map[string]string{
		"https://h.example/r.git":          "https",
		"https://u@h.example:8443/r.git":   "https",
		"ssh://git@h.example/r.git":        "ssh",
		"ssh://git@[::1]:22/r.git":         "ssh",
		"file:///srv/r.git":                "file",
		"git@h.example:r.git":              "ssh",
		"h.example:owner/r.git":            "ssh",
		"[git@h.example:22]:owner/r.git":   "ssh",
		"git@h.example:/srv/r:with:colons": "ssh",
		"https://h.example/r.git?x=a::b#c": "https",
	} {
		if got, err := urlScheme(url); got != want || err != nil {
			t.Errorf("urlScheme(%q): %q, %v, want %q", url, got, err, want)
		}
	}
}

// bareClone is a repository with an annotated tag v1, a tag v2, and a tag v1-of-v1 of v1's tag
// object, a bare clone of it, and a clone of that bare one, each a folder of its own.
func bareClone(t *testing.T) (bare, clone string) {
	t.Helper()
	src := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	hostGit(t, src, "tag", "-a", "-m", "t", "v1")
	hostGit(t, src, "tag", "v2")
	hostGit(t, src, "tag", "-a", "-m", "t", "v1-of-v1", "v1")
	bare, clone = filepath.Join(t.TempDir(), "b.git"), filepath.Join(t.TempDir(), "c")
	hostGit(t, src, "clone", "-q", "--bare", "--", src, bare)
	hostGit(t, src, "clone", "-q", "--", bare, clone)
	return bare, clone
}

// TestTagsOfAnswersWhatTagsAnswersOnAClone: a real git's TagsOf of a bare repository answers the
// rows, in the order, Tags gives on a clone of it (a tag of a tag peeled to its commit), with every
// run of the call holding GIT_DIR at the bare repository; Tags of the bare repository is still
// refused, as safe.bareRepository=explicit holds every read but TagsOf's.
//
// What it costs when this fails: hatch reads a bare mirror's tags as other than its clone's, and
// calls a release made, or not, that is not.
func TestTagsOfAnswersWhatTagsAnswersOnAClone(t *testing.T) {
	t.Parallel()
	bare, clone := bareClone(t)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	want, err := g.Tags(t.Context(), clone)
	if err != nil || len(want) != 3 {
		t.Fatalf("Tags of the clone: %+v, %v, want three tags", want, err)
	}
	before := len(r.list())
	got, err := g.TagsOf(t.Context(), bare)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("TagsOf of the bare repository: %+v, %v, want %+v", got, err, want)
	}
	for _, x := range r.list()[before:] {
		if x.Verb != "version" && !slices.Contains(x.Env, "GIT_DIR="+bare) {
			t.Errorf("TagsOf's %s ran with no GIT_DIR at the bare repository: %q", x.Verb, x.Env)
		}
	}
	if got, err := g.Tags(t.Context(), bare); err == nil {
		t.Errorf("Tags of a bare repository: %+v, <nil>, want it refused", got)
	}
}

// TestTagsOfRefusesAnythingButABareRepository: TagsOf of a clone's work tree, of its .git, of an
// empty folder and of a file is a *NotReady, NoRepository; of a missing folder an error matching
// fs.ErrNotExist; and of a relative path ErrBadPath. None reads a tag.
//
// What it costs when this fails: a caller's checkout, or its .git, is read as a bare repository,
// with GIT_DIR, and its configuration and work tree taken for a mirror's.
func TestTagsOfRefusesAnythingButABareRepository(t *testing.T) {
	t.Parallel()
	_, clone := bareClone(t)
	file := filepath.Join(t.TempDir(), "f")
	writeFile(t, file, "f\n", 0o600)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	for _, c := range []struct{ name, dir string }{
		{"a work tree", clone}, {"a work tree's .git", filepath.Join(clone, ".git")}, {"an empty folder", t.TempDir()}, {"a file", file},
	} {
		if got, err := g.TagsOf(t.Context(), c.dir); !isNotReady(err, NoRepository) {
			t.Errorf("TagsOf of %s: %+v, %v, want NotReady NoRepository", c.name, got, err)
		}
	}
	if got, err := g.TagsOf(t.Context(), filepath.Join(t.TempDir(), "none.git")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("TagsOf of a missing folder: %+v, %v, want fs.ErrNotExist", got, err)
	}
	if got, err := g.TagsOf(t.Context(), "b.git"); !errors.Is(err, ErrBadPath) {
		t.Errorf("TagsOf of a relative path: %+v, %v, want ErrBadPath", got, err)
	}
	for _, x := range r.list() {
		if slices.Contains(x.Argv, "for-each-ref") {
			t.Errorf("a tag was read: %q", x.Argv)
		}
	}
}

// TestTagsOfReadsAPromisorInTheBareRepository: on a git from 2.38 to 2.43, TagsOf reads the bare
// repository's configuration for a promisor remote with GIT_DIR at it, and one it finds is a
// *NotReady, PartialClone, before any tag is read.
//
// What it costs when this fails: TagsOf reads a partial bare clone's tags on a git that fetches a
// missing object from its promisor, over the network.
func TestTagsOfReadsAPromisorInTheBareRepository(t *testing.T) {
	t.Parallel()
	r := &runs{}
	path := standIn(t,
		fake.When("* version", fake.Out("git version 2.43.0\n")),
		fake.When("* rev-parse --is-bare-repository", fake.Out("true\n")),
		fake.When("* config -z --get-regexp *", fake.OutBytes([]byte("remote.origin.promisor\ntrue\x00"))),
		fake.PrintArgs())
	g := bandGit(t, path, r)
	dir := t.TempDir()
	if got, err := g.TagsOf(t.Context(), dir); !isNotReady(err, PartialClone) {
		t.Errorf("TagsOf of a partial bare clone: %+v, %v, want NotReady PartialClone", got, err)
	}
	for _, x := range r.list() {
		if x.Verb == "config-promisor" && !slices.Contains(x.Env, "GIT_DIR="+dir) {
			t.Errorf("the promisor read ran with no GIT_DIR at the bare repository: %q", x.Env)
		}
	}
	if got := r.verbs(); !slices.Equal(got, []string{"is-bare", "version", "config-promisor"}) {
		t.Errorf("the runs were %q", got)
	}
}
