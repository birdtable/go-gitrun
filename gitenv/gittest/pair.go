package gittest

import (
	"bytes"
	"os"
	"os/exec" //nolint:depguard // gittest is a leaf and cannot import the proc runner; a test's git runs under t's context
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
// test that moves the temp folder into a TempDir of its own asks for a Pair before. Each Pair copies
// it with go-files' filestest.CopyTree and sets the copy's remote.origin.url to remote by rewriting
// the one line of the clone's .git/config that holds it, failing t when that line is not there
// exactly once. So a Pair after the first runs no git, and two Pairs share nothing: a push from one
// clone reaches its own remote alone. A caller that needs the clone at a folder of its own choosing
// moves it there with os.Rename, as both are temp folders of the test's, on one file system; a
// remote moved so is named to the clone again with git remote set-url.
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
	git, env := GitPath(t), Git(home)
	gitIn(t, git, env, dir, "init", "-q", "--bare", "--template=", remote)
	gitIn(t, git, env, dir, "clone", "-q", "--template=", remote, clone)
	gitIn(t, git, env, clone, "commit", "-q", "--allow-empty", "-m", "an empty commit")
	gitIn(t, git, env, clone, "push", "-q", "-u", "origin", "HEAD")
	gitIn(t, git, env, clone, "config", "remote.origin.url", placeholder)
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
	gitIn(t, GitPath(t), Git(home), home, "config", "--file", filepath.Join(home, ".gitconfig"), "--add", "url."+base+".insteadOf", insteadOf)
}

// gitIn runs git with args in dir under env, failing t, with git's stderr, when it fails.
func gitIn(t testing.TB, git string, env []string, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), git, args...) //nolint:gosec // the host's git, with gittest's literal subcommands and the test's own paths
	cmd.Dir, cmd.Env = dir, env
	var errs bytes.Buffer
	cmd.Stderr = &errs
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, errs.String())
	}
}
