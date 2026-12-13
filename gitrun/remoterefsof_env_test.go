package gitrun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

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
