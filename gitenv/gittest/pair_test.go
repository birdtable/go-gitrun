package gittest

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-testkit"
)

// standInRan is the file a stand-in git writes beside itself when it runs.
const standInRan = "ran"

// standIn is whether this process is a copy of the test binary run as git, and then its exit code:
// it writes standInRan beside itself and fails, so a test sees that a git ran and none of its work
// is done.
func standIn() (code int, ok bool) {
	if strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") != "git" {
		return 0, false
	}
	self, err := os.Executable()
	if err == nil {
		err = os.WriteFile(filepath.Join(filepath.Dir(self), standInRan), nil, 0o600)
	}
	if err != nil {
		return 2, true
	}
	return 1, true
}

// out runs git with args in dir under env and is its stdout, trimmed, and its error with git's
// stderr.
func out(t *testing.T, env []string, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), GitPath(t), args...) //nolint:gosec // the host's git with the test's literal arguments
	cmd.Dir, cmd.Env = dir, env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %s", err, stderr.String())
	}
	return strings.TrimSpace(stdout.String()), nil
}

// must is out, failing t when git fails.
func must(t *testing.T, env []string, dir string, args ...string) string {
	t.Helper()
	s, err := out(t, env, dir, args...)
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return s
}

// isAPair fails t unless clone is a clone of remote whose upstream resolves, whose tree is clean,
// and which fetches from remote.
func isAPair(t *testing.T, remote, clone string) {
	t.Helper()
	env := Git(t.TempDir())
	if got := must(t, env, clone, "config", "--get", "remote.origin.url"); got != remote {
		t.Errorf("the clone's remote.origin.url is %q, and want its remote %q", got, remote)
	}
	if up, head := must(t, env, clone, "rev-parse", "@{u}"), must(t, env, clone, "rev-parse", "HEAD"); up != head {
		t.Errorf("@{u} is %s and HEAD %s, and want the pushed commit for both", up, head)
	}
	if st := must(t, env, clone, "status", "--porcelain"); st != "" {
		t.Errorf("status --porcelain printed %q, and want nothing", st)
	}
	must(t, env, clone, "fetch", "-q")
}

// What it costs when this fails: a test that pushes from its clone changes another test's remote, so
// tests that pass alone fail together, by turns.
func TestPairsAreIndependent(t *testing.T) {
	t.Parallel()
	env := Git(t.TempDir())
	r1, c1 := Pair(t)
	r2, c2 := Pair(t)
	isAPair(t, r1, c1)
	isAPair(t, r2, c2)
	branch := must(t, env, c1, "symbolic-ref", "--short", "HEAD")
	must(t, env, c1, "commit", "-q", "--allow-empty", "-m", "one more")
	must(t, env, c1, "push", "-q")
	if a, b := must(t, env, r1, "rev-parse", branch), must(t, env, r2, "rev-parse", branch); a == b {
		t.Errorf("both remotes have %s at %s after a push to one alone", branch, a)
	}
}

// What it costs when this fails: the source pair is made in the first asking test's TempDir, which is
// removed when that test ends, and every later Pair of the process fails.
func TestAPairOutlivesTheTestThatAskedFirst(t *testing.T) { //nolint:tparallel // the second subtest runs after the first has ended, which a parallel one would not
	t.Parallel()
	for _, name := range []string{"first", "after the first ended"} { //nolint:paralleltest // serial subtests: the second runs after the first has ended
		t.Run(name, func(t *testing.T) {
			remote, clone := Pair(t)
			isAPair(t, remote, clone)
		})
	}
}

// What it costs when this fails: a test in a temp folder whose path holds a space, or on Windows a
// backslash, gets a clone whose remote git cannot read, or whose config git refuses. Serial: it moves
// the temp folder with t.Setenv, as go test puts no space in a TempDir of its own.
func TestAPairInATempFolderWithASpace(t *testing.T) { //nolint:paralleltest // serial: t.Setenv moves the temp folder
	Pair(t) // the source is made, by this call or an earlier one, in the temp folder before it moves
	spaced := filepath.Join(t.TempDir(), "a space")
	if err := os.Mkdir(spaced, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} { // Unix's, and the two Windows reads
		t.Setenv(name, spaced)
	}
	t.Run("in it", func(t *testing.T) { // a subtest, whose first TempDir is made under the moved folder
		remote, clone := Pair(t)
		if !strings.HasPrefix(remote, spaced) || !strings.HasPrefix(clone, spaced) {
			t.Fatalf("the pair %q, %q is not under %q, so this proves nothing", remote, clone, spaced)
		}
		isAPair(t, remote, clone)
	})
}

// What it costs when this fails: each Pair runs git again, four processes a case, the cost Pair is
// there to save on a loaded machine. Serial: it puts a stand-in git first on PATH with t.Setenv.
func TestASecondPairRunsNoGit(t *testing.T) {
	Pair(t) // the source is made, by this call or an earlier one
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"git", "git.exe"} { // the name Unix looks up, and the one Windows does
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")) // the PATH the test kept, with the stand-in first
	if p := GitPath(t); filepath.Dir(p) != dir {
		t.Fatalf("GitPath is %s, and want the stand-in first on PATH", p)
	}
	remote, clone := Pair(t)
	if _, err := os.Stat(filepath.Join(dir, standInRan)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the stand-in git ran for a second Pair: %v", err)
	}
	t.Setenv("PATH", strings.TrimPrefix(os.Getenv("PATH"), dir+string(os.PathListSeparator))) // the PATH the test kept, the stand-in taken off
	isAPair(t, remote, clone)
	if _, err := os.Stat(filepath.Join(dir, standInRan)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the stand-in git ran after it was taken off PATH: %v", err)
	}
}

// holdsNoMaintenance fails t unless the git configuration file file answers gc.auto 0 and
// maintenance.auto false, as the host's git reads them from that file alone, run from a folder of
// t's own so that no git runs in the folder that holds file.
func holdsNoMaintenance(t *testing.T, file string) {
	t.Helper()
	env, dir := Git(t.TempDir()), t.TempDir()
	for _, k := range []struct{ key, want, typ string }{{"gc.auto", "0", ""}, {"maintenance.auto", "false", "--type=bool"}} {
		args := []string{"config", "--file", file}
		if k.typ != "" {
			args = append(args, k.typ)
		}
		if got, err := out(t, env, dir, append(args, "--get", k.key)...); err != nil || got != k.want {
			t.Errorf("git config --file %s --get %s: %q, %v, and want %q", file, k.key, got, err, k.want)
		}
	}
}

// What it costs when this fails: git's background maintenance runs in the source pair, and takes and
// drops maintenance.lock in remote.git while a later Pair copies the folder, so that Pair fails on a
// file that went between its walk and its stat, by turns, on a loaded machine.
func TestTheSourcePairHoldsNoMaintenance(t *testing.T) {
	t.Parallel()
	remote, clone := made(t)
	holdsNoMaintenance(t, filepath.Join(remote, "config"))
	holdsNoMaintenance(t, filepath.Join(clone, ".git", "config"))
}

// What it costs when this fails: a test's own git in its Pair starts git's background maintenance,
// which outlives the test and writes in a TempDir its cleanup is removing.
func TestAPairHoldsNoMaintenance(t *testing.T) {
	t.Parallel()
	remote, clone := Pair(t)
	holdsNoMaintenance(t, filepath.Join(remote, "config"))
	holdsNoMaintenance(t, filepath.Join(clone, ".git", "config"))
}

// What it costs when this fails: a rewrite with a space, a quote or a backslash in its base is
// written so that git reads another base, or none, and the product's git goes to the network.
func TestRewriteRoundTripsItsBase(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	base := filepath.Join(t.TempDir(), "it's a dir") + "/"
	Rewrite(t, home, base, "https://example.invalid/")
	got := must(t, Git(t.TempDir()), home, "config", "--file", filepath.Join(home, ".gitconfig"), "--get-regexp", `^url\.`)
	if want := "url." + base + ".insteadof https://example.invalid/"; got != want {
		t.Errorf("the home's config holds %q, and want %q", got, want)
	}
}

// What it costs when this fails: Rewrite writes where the product's git does not read, under
// gitenv.Home, so the test's URL goes to a host on the network, or nowhere, instead of its folder.
func TestTheProductsGitReadsARewrite(t *testing.T) {
	t.Parallel()
	remote, clone := Pair(t)
	dir := filepath.Join(t.TempDir(), "it's a dir")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(remote, filepath.Join(dir, "r.git")); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	Rewrite(t, home, dir+"/", "https://example.invalid/")
	h, err := gitenv.Home(home)
	if err != nil {
		t.Fatal(err)
	}
	env := testkit.Clean(os.Environ()) // the environment the test kept, as the product's caller has it
	listed, err := out(t, gitenv.Env(env, h...), home, "ls-remote", "https://example.invalid/r.git")
	if head := must(t, Git(t.TempDir()), clone, "rev-parse", "HEAD"); err != nil || !strings.Contains(listed, head) {
		t.Errorf("ls-remote under the home printed %q, %v, and want the pushed commit %s", listed, err, head)
	}
	if _, err := out(t, gitenv.Env(env), home, "ls-remote", "https://example.invalid/r.git"); err == nil || !strings.Contains(err.Error(), "Could not resolve host: example.invalid") {
		t.Errorf("ls-remote with no home: %v, and want git's could not resolve example.invalid", err)
	}
}

// What it costs when this fails: a home that is relative or not clean is taken, and the rewrite lands
// in a folder of the working folder's, where no git of the test reads it.
func TestRewriteRefusesAHomeGitenvRefuses(t *testing.T) {
	t.Parallel()
	for _, home := range []string{"", "rel", filepath.Join(t.TempDir(), "a", "..", "b")} {
		ft := &fatalTB{TB: t}
		done := make(chan struct{})
		go func() {
			defer close(done)
			Rewrite(ft, home, "/b/", "https://example.invalid/")
		}()
		<-done
		if !ft.failed {
			t.Errorf("Rewrite took the home %q", home)
		}
	}
}

// fatalTB is a testing.TB whose Fatal and Fatalf record the failure and its message and end the
// goroutine, as t's do.
type fatalTB struct {
	testing.TB
	failed bool
	msg    string
}

func (f *fatalTB) Helper() {}

func (f *fatalTB) Fatal(args ...any) {
	f.failed, f.msg = true, fmt.Sprint(args...)
	runtime.Goexit()
}

func (f *fatalTB) Fatalf(format string, args ...any) {
	f.failed, f.msg = true, fmt.Sprintf(format, args...)
	runtime.Goexit()
}
