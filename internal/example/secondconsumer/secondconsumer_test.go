package secondconsumer_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/go-testkit"
)

// The second consumer's own values, each unlike what go-gitrun's own tests and Taskfile use.
const (
	region      = "SC_REGION" // a variable of the consumer's, which its allow-list keeps
	regionValue = "eu-north-7"
	dropped     = "GOTRACEBACK" // a variable testkit's fixed list keeps, which the consumer drops
	runTimeout  = 7 * time.Second
	runCap      = 1500 // bytes of each stream a run keeps
	runGrace    = 150 * time.Millisecond
	runDrain    = 900 * time.Millisecond
	authorName  = "Second Consumer Builds"
	authorEmail = "builds@second-consumer.invalid"
)

// workspace is the go.work the consumer's builds would read, a path of its own beside its tests,
// which nothing here opens: GOWORK is the caller's, and go-gitrun's own is off.
func workspace() string {
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return filepath.Join(wd, "testdata", "second-consumer.work")
}

// system is the system the example runs on, which decides what the consumer asks each package for.
func system() string {
	return runtime.GOOS //nolint:forbidigo // arch.ports.1: the consumer asks each package for what its system has, as a host layer does
}

// environ is the environment this process has: in a test, what testkit.Main made of the
// consumer's allow-list.
func environ() []string {
	return os.Environ()
}

// TestMain starts the tests under the consumer's own allow-list: its workspace and region kept,
// GOTRACEBACK dropped.
func TestMain(m *testing.M) {
	if _, child := testkit.Helper(); !child {
		for k, v := range map[string]string{"GOWORK": workspace(), region: regionValue, dropped: "system"} {
			if err := os.Setenv(k, v); err != nil {
				panic(err)
			}
		}
	}
	code, err := testkit.Main(m, testkit.Keep("GOWORK", region), testkit.Drop(dropped))
	if err != nil {
		panic(err)
	}
	os.Exit(code)
}

// grace is the consumer's Grace on the system it runs on: Windows sends no TERM, so the consumer
// asks for none there, where proc refuses one.
func grace() time.Duration {
	if system() == "windows" {
		return 0
	}
	return runGrace
}

// A repository gittest makes is on git's own default branch, the one a plain git init gives under
// the same environment, so the consumer asks git for its name and never assumes one.
//
// What it costs when this fails: gittest picks a branch name, main, that a consumer's code then
// assumes and a consumer's own git would not have given.
func TestARepoIsOnGitsOwnDefaultBranch(t *testing.T) {
	t.Parallel()
	git := func(args ...string) string {
		t.Helper()
		res, err := proc.Run(t.Context(), proc.Cmd{Path: gittest.GitPath(t), Args: args, Env: gittest.Git(t.TempDir()), Timeout: runTimeout, MaxOutput: runCap, Grace: grace(), Drain: runDrain})
		if err != nil || res.Code != 0 {
			t.Fatalf("git %q: %v, Code %d, %s", args, err, res.Code, res.Stderr)
		}
		return strings.TrimSpace(string(res.Stdout))
	}
	plain := t.TempDir()
	git("init", "-q", plain)
	want := git("-C", plain, "symbolic-ref", "--short", "HEAD")
	repo := gittest.Repo(t, map[string]string{"sweep.toml": "region = \"" + regionValue + "\"\n"}, nil)
	if got := git("-C", repo, "symbolic-ref", "--short", "HEAD"); got != want {
		t.Errorf("Repo's branch is %q, want git's own default, %q, as a plain git init gives it", got, want)
	}
}

// A commit a git child makes is under the consumer's identity, appended after gittest's, and a git
// that only reads, by gitenv, runs in the consumer's repository with the consumer's home.
//
// What it costs when this fails: a consumer's commits carry gittest's name, or a read takes a
// configuration of ours.
func TestAGitChildCommitsUnderTheConsumersIdentity(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"sweep.toml": "region = \"" + regionValue + "\"\n"}, nil)
	git := gittest.GitPath(t)
	id := []string{"GIT_AUTHOR_NAME=" + authorName, "GIT_AUTHOR_EMAIL=" + authorEmail, "GIT_COMMITTER_NAME=" + authorName, "GIT_COMMITTER_EMAIL=" + authorEmail}
	commit := proc.Cmd{
		Path: git, Args: []string{"-C", repo, "commit", "--allow-empty", "--no-verify", "-m", "sweep"}, Env: append(gittest.Git(t.TempDir()), id...),
		Timeout: runTimeout, MaxOutput: runCap, Grace: grace(), Drain: runDrain,
	}
	if res, err := proc.Run(t.Context(), commit); err != nil || res.Code != 0 {
		t.Fatalf("the commit: %v, Code %d, %s", err, res.Code, res.Stderr)
	}
	read := commit
	read.Args = gitenv.ReadArgs(repo, "log", "-1", "--format=%an <%ae>, %cn <%ce>")
	read.Env = gitenv.Env(testkit.Clean(environ()), "HOME="+t.TempDir())
	res, err := proc.Run(t.Context(), read)
	if err != nil || res.Code != 0 {
		t.Fatalf("the read: %v, Code %d, %s", err, res.Code, res.Stderr)
	}
	who := authorName + " <" + authorEmail + ">"
	if got, want := strings.TrimSpace(string(res.Stdout)), who+", "+who; got != want {
		t.Errorf("the commit is by %q, want the consumer's %q", got, want)
	}
}
