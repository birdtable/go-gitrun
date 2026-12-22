package gittest

import (
	"bytes"
	"io"
	"os"
	"os/exec" //nolint:depguard // gittest is a leaf and cannot import the proc runner; a test's git runs under t's context
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
)

// The setup helpers below build a repository step by step, as a person does at a terminal: Init,
// Write, Commit, Branch, Merge, Push and the rest. Each runs the host's git (GitPath) under Git of a
// home of t's own, with pins before its subcommand, so no setting of the repository's runs a
// program: no hook, no file system monitor, no editor, no signing program and no transport but a
// local one. A value goes to git after -- or on stdin, or as the argument of the option before it;
// a name, key, rev, path or url that starts with - or holds a NUL or a line break fails t before git
// starts, and git's failure fails t with its stderr. Filters, merge drivers and the attributes that
// name them are the test's own and are not held.

// hookEvents is each event git runs a hook for, as githooks(5) of git 2.56 lists them.
func hookEvents() []string {
	return []string{"applypatch-msg", "pre-applypatch", "post-applypatch", "pre-commit", "pre-merge-commit",
		"prepare-commit-msg", "commit-msg", "post-commit", "pre-rebase", "post-checkout", "post-merge", "pre-push",
		"pre-receive", "update", "proc-receive", "post-receive", "post-update", "reference-transaction",
		"push-to-checkout", "pre-auto-gc", "post-rewrite", "sendemail-validate", "fsmonitor-watchman",
		"p4-changelist", "p4-prepare-changelist", "p4-post-changelist", "p4-pre-submit", "post-index-change"}
}

// setting is one configuration key and its value.
type setting struct{ key, value string }

// hooksOff is the configuration that runs no hook: core.hooksPath at hooks, an empty folder, which
// stops a hook of the repository's hooks folder, and hook.<event>.enabled false for each event, which
// stops one a hook.<name>.command names, from git 2.55 on. git 2.54 runs a hook.<name>.command and
// has no switch for its event, so there one runs that its repository's configuration names.
func hooksOff(hooks string) []setting {
	s := []setting{{"core.hooksPath", hooks}}
	for _, e := range hookEvents() {
		s = append(s, setting{"hook." + e + ".enabled", "false"})
	}
	return s
}

// pins is what each helper's git runs under, as -c before its subcommand, which outranks every file
// of git's configuration: hooksOff, no file system monitor, no automatic gc or maintenance, no
// signing or check of a signature, gitenv.NoProgram as either editor, and no transport but the local
// one (file).
func pins(hooks string) []setting {
	return append(hooksOff(hooks),
		setting{"core.fsmonitor", "false"}, setting{"gc.auto", "0"}, setting{"maintenance.auto", "false"},
		setting{"commit.gpgSign", "false"}, setting{"tag.gpgSign", "false"}, setting{"tag.forceSignAnnotated", "false"},
		setting{"merge.verifySignatures", "false"},
		setting{"core.editor", gitenv.NoProgram()}, setting{"sequence.editor", gitenv.NoProgram()},
		setting{"protocol.allow", "never"}, setting{"protocol.file.allow", "always"})
}

// Init makes a repository at dir, an absolute path, on the branch main, with no template, so no
// sample hook, and writes into its own configuration hooksOff, at an empty folder of t's, gc.auto 0
// and maintenance.auto false. -c reaches no git that a push starts on the other side: git clears
// GIT_CONFIG_PARAMETERS and GIT_CONFIG_COUNT for a local transport's child. So a push to the
// repository, as a remote, runs no hook of its folder, nor, from git 2.55 on, one its configuration
// names, while the configuration holds what Init wrote. A test that wants a hook to run sets
// core.hooksPath, or hook.<event>.enabled to true, with SetConfig.
func Init(t testing.TB, dir string) { t.Helper(); initRepo(t, dir, false) }

// InitBare is Init of a bare repository, the remote a test pushes to.
func InitBare(t testing.TB, dir string) { t.Helper(); initRepo(t, dir, true) }

func initRepo(t testing.TB, dir string, bare bool) {
	t.Helper()
	abs(t, "folder", dir)
	args := []string{"init", "-q", "-b", "main", "--template="}
	if bare {
		args = append(args, "--bare")
	}
	setupGit(t, t.TempDir(), "", append(args, "--", dir)...)
	gitDir := dir
	if !bare {
		gitDir = filepath.Join(dir, ".git")
	}
	quiet(t, gitDir)
}

// quiet appends to the configuration file of the git folder gitDir hooksOff, at an empty folder of
// t's, gc.auto 0 and maintenance.auto false, as git config writes them, the path quoted.
func quiet(t testing.TB, gitDir string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("[gc]\n\tauto = 0\n[maintenance]\n\tauto = false\n")
	for _, s := range hooksOff(t.TempDir()) {
		section, rest, _ := strings.Cut(s.key, ".")
		sub, name := "", rest
		if before, after, ok := strings.CutLast(rest, "."); ok {
			sub, name = " "+quoted(before), after
		}
		b.WriteString("[" + section + sub + "]\n\t" + name + " = " + quoted(s.value) + "\n")
	}
	p := filepath.Join(gitDir, "config")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // the config of a repository Init made in a folder of the test's
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString(b.String())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatalf("gittest: writing %s: %v", p, err)
	}
}

// quoted is s in double quotes, its backslashes and double quotes escaped, as a value or subsection
// of git's configuration.
func quoted(s string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"` }

// Write writes each file of files, a slash-separated path under dir to its content, making its
// folders, and runs no git. A path that is not local to dir fails t.
func Write(t testing.TB, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.FromSlash(name)
		if !filepath.IsLocal(p) {
			t.Fatalf("gittest.Write: the path %q is not under the folder", name)
		}
		p = filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Commit stages every change of dir's work tree (add -A) and commits it, or nothing, with message,
// handed to git on stdin, and is the new commit's id.
func Commit(t testing.TB, dir, message string) string {
	t.Helper()
	setupGit(t, dir, "", "add", "-A")
	setupGit(t, dir, message, "commit", "-q", "--allow-empty", "-F", "-")
	return head(t, dir)
}

// Remove removes each of paths from dir's index and work tree (rm), to be committed by Commit.
func Remove(t testing.TB, dir string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		word(t, "path", p)
	}
	setupGit(t, dir, "", append([]string{"rm", "-q", "--"}, paths...)...)
}

// SetExec sets path's mode in dir's index to 100755 when on, and to 100644 when not, on every
// system, to be committed by Commit. It sets the file's own mode to match, 0700 or 0600, so Commit's
// add -A, where git trusts the file's executable bit, stages the same mode.
func SetExec(t testing.TB, dir, path string, on bool) {
	t.Helper()
	word(t, "path", path)
	if !filepath.IsLocal(filepath.FromSlash(path)) {
		t.Fatalf("gittest.SetExec: the path %q is not under the folder; no git was run", path)
	}
	mode, perm := "--chmod=-x", os.FileMode(0o600)
	if on {
		mode, perm = "--chmod=+x", 0o700
	}
	if err := os.Chmod(filepath.Join(dir, filepath.FromSlash(path)), perm); err != nil {
		t.Fatal(err)
	}
	setupGit(t, dir, "", "update-index", mode, "--", path)
}

// Branch makes the branch name at the rev at, or at HEAD when at is "".
func Branch(t testing.TB, dir, name, at string) {
	t.Helper()
	word(t, "branch", name)
	setupGit(t, dir, "", withAt(t, []string{"branch", "--", name}, at)...)
}

// Checkout checks out rev, a branch to be on it, in dir.
func Checkout(t testing.TB, dir, rev string) { t.Helper(); checkout(t, dir, rev, false) }

// Detach checks out rev in dir with HEAD detached at it.
func Detach(t testing.TB, dir, rev string) { t.Helper(); checkout(t, dir, rev, true) }

func checkout(t testing.TB, dir, rev string, detach bool) {
	t.Helper()
	word(t, "rev", rev)
	args := []string{"checkout", "-q"}
	if detach {
		args = append(args, "--detach")
	}
	setupGit(t, dir, "", append(args, rev, "--")...)
}

// Tag makes the tag name at the rev at, or at HEAD when at is "": a lightweight tag when message is
// "", and an annotated one, unsigned, with message on stdin, when it is not.
func Tag(t testing.TB, dir, name, message, at string) {
	t.Helper()
	word(t, "tag", name)
	args, stdin := []string{"tag"}, ""
	if message != "" {
		args, stdin = append(args, "-a", "-F", "-"), message
	}
	setupGit(t, dir, stdin, withAt(t, append(args, "--", name), at)...)
}

// Merge merges rev into dir's HEAD with a merge commit always (--no-ff) of message, and is its id. A
// conflict fails t.
func Merge(t testing.TB, dir, rev, message string) string {
	t.Helper()
	word(t, "rev", rev)
	text(t, "message", message)
	setupGit(t, dir, "", "merge", "-q", "--no-ff", "--no-edit", "-m", message, "--", rev)
	return head(t, dir)
}

// SetConfig sets key, section.name or section.subsection.name, to value in dir's own configuration
// (config --local); a value may start with -.
func SetConfig(t testing.TB, dir, key, value string) {
	t.Helper()
	word(t, "key", key)
	text(t, "value", value)
	setupGit(t, dir, "", "config", "--local", "--", key, value)
}

// AddRemote adds the remote name with url to dir's configuration.
func AddRemote(t testing.TB, dir, name, url string) {
	t.Helper()
	word(t, "remote", name)
	word(t, "url", url)
	setupGit(t, dir, "", "remote", "add", "--", name, url)
}

// Clone clones from into to, each an absolute path, with no template, and writes into the clone's
// own configuration what Init writes. With a depth above 0 it is a shallow clone of that many
// commits, from the file:// URL of from, as git makes no shallow clone of a plain path.
func Clone(t testing.TB, from, to string, depth int) {
	t.Helper()
	abs(t, "path", from)
	abs(t, "folder", to)
	args := []string{"clone", "-q", "--template="}
	if depth > 0 {
		args = append(args, "--depth="+strconv.Itoa(depth))
		from = fileURL(from)
	}
	setupGit(t, t.TempDir(), "", append(args, "--", from, to)...)
	quiet(t, filepath.Join(to, ".git"))
}

// fileURL is the file:// URL of p, an absolute path: on Windows, file:///C:/x.
func fileURL(p string) string {
	s := filepath.ToSlash(p)
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	return "file://" + s
}

// Push pushes refspec from dir to remote, a name or a path, with git's own receive-pack, never one
// the configuration names (remote.<name>.receivepack). The remote's side reads its own configuration
// and no -c, so a remote made by InitBare or Init runs no hook while what they wrote holds.
func Push(t testing.TB, dir, remote, refspec string) {
	t.Helper()
	word(t, "remote", remote)
	word(t, "refspec", refspec)
	setupGit(t, dir, "", "push", "-q", "--receive-pack=git-receive-pack", "--", remote, refspec)
}

// AddWorktree adds a work tree of dir's repository at path, an absolute path, with HEAD detached at
// rev.
func AddWorktree(t testing.TB, dir, path, rev string) {
	t.Helper()
	abs(t, "folder", path)
	word(t, "rev", rev)
	setupGit(t, dir, "", "worktree", "add", "-q", "--detach", "--", path, rev)
}

// head is the id of dir's HEAD commit.
func head(t testing.TB, dir string) string {
	t.Helper()
	return setupGit(t, dir, "", "rev-parse", "--verify", "HEAD^{commit}")
}

// withAt is args with at appended, a rev, unless at is "".
func withAt(t testing.TB, args []string, at string) []string {
	t.Helper()
	if at == "" {
		return args
	}
	word(t, "rev", at)
	return append(args, at)
}

// word fails t, before git starts, when s, a name, key, rev, path or url a helper hands git, starts
// with - or holds a NUL, a carriage return or a line break.
func word(t testing.TB, what, s string) {
	t.Helper()
	if strings.HasPrefix(s, "-") || strings.ContainsAny(s, "\x00\r\n") {
		t.Fatalf("gittest: the %s %q starts with - or holds a NUL or a line break; no git was run", what, s)
	}
}

// text fails t, before git starts, when s, a value a helper hands git as an argument, holds a NUL.
func text(t testing.TB, what, s string) {
	t.Helper()
	if strings.ContainsRune(s, 0) {
		t.Fatalf("gittest: the %s %q holds a NUL; no git was run", what, s)
	}
}

// abs fails t, before git starts, unless p is an absolute path that word takes.
func abs(t testing.TB, what, p string) {
	t.Helper()
	word(t, what, p)
	if !filepath.IsAbs(p) {
		t.Fatalf("gittest: the %s %q is not an absolute path; no git was run", what, p)
	}
}

// setupGit runs the host's git in dir with pins, at an empty folder of t's, before args, under Git of
// a home of t's own, with stdin, and is its stdout, trimmed. A git that fails fails t with its stderr.
func setupGit(t testing.TB, dir, stdin string, args ...string) string {
	t.Helper()
	ps := pins(t.TempDir())
	argv := make([]string, 0, 2*len(ps)+len(args))
	for _, p := range ps {
		argv = append(argv, "-c", p.key+"="+p.value)
	}
	return runGit(t, Git(t.TempDir()), dir, strings.NewReader(stdin), argv, args...)
}

// runGit runs the host's git, GitPath's, with pre, then args, in dir under env, with stdin, and is
// its stdout, trimmed. A git that fails fails t with args and its stderr. It is gittest's one start.
func runGit(t testing.TB, env []string, dir string, stdin io.Reader, pre []string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), GitPath(t), append(pre, args...)...) //nolint:gosec // the host's git, with gittest's literal subcommands and the test's own values
	cmd.Dir, cmd.Env, cmd.Stdin = dir, env, stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(stdout.String())
}
