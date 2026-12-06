package gittest

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv"
)

// placeholder is the source clone's remote.origin.url, which each copy's config line replaces with
// the path of the copy's own remote. git never reads it: the source clone is only copied.
const placeholder = "gittest-pair-remote"

// urlLine is the line of the source clone's config that holds placeholder, as git config writes it.
const urlLine = "\turl = " + placeholder + "\n"

// source is the process's one pair, made by the first Pair and copied by each.
var source struct { //nolint:gochecknoglobals // the process's one source pair, made once, which is what Pair saves
	sync.Mutex
	remote, clone string // "" until a Pair made them
}

// Pair is a bare repository, remote, and its clone, clone, each in a temp folder of t's own, with one
// empty commit on git's default branch pushed to remote and set as the branch's upstream in clone.
// The first Pair of a process makes a source pair with the host's git (GitPath) under Git's
// environment, with no template, so no sample hook, in a folder of the process's own from
// os.MkdirTemp, in the temp folder os.TempDir names at that first call, and no test's TempDir; so a
// test that moves the temp folder into a TempDir of its own asks for a Pair before. The source
// remote and clone hold gc.auto 0 and maintenance.auto false in their own configuration from their
// first git, and each of those gits runs with both as -c pairs, so no git maintenance runs in them
// while a Pair copies them, and each copy holds both keys. Each Pair copies the source with
// go-files' filestest.CopyTree and sets the copy's remote.origin.url to remote by rewriting the one
// line of the clone's .git/config that holds it, failing t when that line is not there exactly
// once. So a Pair after the first runs no git, and two Pairs share nothing: a push from one clone
// reaches its own remote alone. A caller that needs the clone at a folder of its own choosing moves
// it there with os.Rename, as both are temp folders of the test's, on one file system; a remote
// moved so is named to the clone again with git remote set-url.
func Pair(t testing.TB) (remote, clone string) {
	t.Helper()
	srcRemote, srcClone := made(t)
	remote, clone = t.TempDir(), t.TempDir()
	filestest.CopyTree(t, remote, srcRemote)
	filestest.CopyTree(t, clone, srcClone)
	config := filepath.Join(clone, ".git", "config")
	data, err := os.ReadFile(config) //nolint:gosec // the config of the test's own copy
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), urlLine); n != 1 {
		t.Fatalf("gittest.Pair: %s holds the line %q %d times, and want once", config, urlLine, n)
	}
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(remote) + `"`
	data = []byte(strings.Replace(string(data), urlLine, "\turl = "+quoted+"\n", 1))
	if err := os.WriteFile(config, data, 0o600); err != nil { //nolint:gosec // the config of the test's own copy, in a TempDir of t's
		t.Fatal(err)
	}
	return remote, clone
}

// made is the source pair, made on the first call of the process; a call that fails to make it fails
// t and leaves the next call to try again.
func made(t testing.TB) (remote, clone string) {
	t.Helper()
	source.Lock()
	defer source.Unlock()
	if source.remote != "" {
		return source.remote, source.clone
	}
	dir, err := os.MkdirTemp("", "gittest pair ")
	if err != nil {
		t.Fatal(err)
	}
	remote, clone = filepath.Join(dir, "remote.git"), filepath.Join(dir, "clone")
	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	// Each git runs with both keys as -c pairs. remote.git's own config holds them before the push,
	// whose receive-pack reads no -c, and the clone's holds them from its creation.
	env, pre := Git(home), []string{"-c", "gc.auto=0", "-c", "maintenance.auto=false"}
	runGit(t, env, dir, nil, pre, "init", "-q", "--bare", "--template=", remote)
	runGit(t, env, dir, nil, pre, "config", "--file", filepath.Join(remote, "config"), "gc.auto", "0")
	runGit(t, env, dir, nil, pre, "config", "--file", filepath.Join(remote, "config"), "maintenance.auto", "false")
	runGit(t, env, dir, nil, pre, "clone", "-q", "--template=", "--config", "gc.auto=0", "--config", "maintenance.auto=false", remote, clone)
	runGit(t, env, clone, nil, pre, "commit", "-q", "--allow-empty", "-m", "an empty commit")
	runGit(t, env, clone, nil, pre, "push", "-q", "-u", "origin", "HEAD")
	runGit(t, env, clone, nil, pre, "config", "remote.origin.url", placeholder)
	source.remote, source.clone = remote, clone
	return remote, clone
}

// Rewrite adds url.<base>.insteadOf = insteadOf to the global configuration of the home folder home,
// the file .gitconfig in it, which a git reads whose environment is gitenv.Env's with gitenv.Home(home)'s
// add, as gitrun.WithHome(home) gives it. So a test's git, run as the product runs it, reads a URL
// that starts with insteadOf from base instead: a path of the test's own, say. It runs the host's git
// (GitPath) under Git(home) with config --file, so git does the quoting on every system, base's spaces,
// quotes and backslashes among them. Each call adds one rewrite, and a base may take several. A home
// gitenv.Home refuses, one that is empty, relative or not clean, fails t.
func Rewrite(t testing.TB, home, base, insteadOf string) {
	t.Helper()
	if _, err := gitenv.Home(home); err != nil {
		t.Fatalf("gittest.Rewrite: %v", err)
	}
	runGit(t, Git(home), home, nil, nil, "config", "--file", filepath.Join(home, ".gitconfig"), "--add", "url."+base+".insteadOf", insteadOf)
}
