package gitrun

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
)

// TestTheEnvironmentIsBare: git is handed gitenv.Env of the system's part (proc.SystemEnv) with
// GIT_GRAFT_FILE the null device, LC_ALL=C, GIT_ALLOW_PROTOCOL naming no transport,
// GIT_NO_LAZY_FETCH=1, and GIT_EDITOR and GIT_SEQUENCE_EDITOR gitenv.NoProgram, and what the
// system's start adds to every child,
// whatever this process holds: a GIT_DIR in any letter case, an index, a work tree, a configuration
// override, a home or a variable of the process's own never reach it.
//
// What it costs when this fails: run from a hook, gitrun's git acts on the hook's GIT_DIR and
// GIT_INDEX_FILE; a GIT_CONFIG_PARAMETERS sets core.hooksPath back; the caller's tokens reach git.
func TestTheEnvironmentIsBare(t *testing.T) {
	// serial: t.Setenv, which the variables of the process under test are
	// The stand-in is built first: go finds its module cache by the home planted below.
	path := standIn(t, fake.PrintEnv())
	for _, name := range []string{"GIT_DIR", "Git_Dir", "GIT_INDEX_FILE", "git_work_tree", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT", "HOME", "LC_ALL", "GITRUN_TEST_LEAK"} {
		t.Setenv(name, "/elsewhere/.git")
	}
	g := newGit(t, path, &runs{})
	out, err := g.Run(t.Context(), t.TempDir(), revParse(), Input{}, value(t, Rev(), "main"))
	if err != nil {
		t.Fatal(err)
	}
	got := lines(out)
	system := proc.SystemEnv()
	want := slices.DeleteFunc(addedByTheStart(t, path), func(kv string) bool {
		return slices.ContainsFunc(system, func(s string) bool { return strings.EqualFold(envKey(s), envKey(kv)) })
	})
	want = append(want, gitenv.Env(system, "GIT_GRAFT_FILE="+os.DevNull, "LC_ALL=C", "GIT_ALLOW_PROTOCOL=-",
		"GIT_NO_LAZY_FETCH=1", "GIT_EDITOR="+gitenv.NoProgram(), "GIT_SEQUENCE_EDITOR="+gitenv.NoProgram())...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("git's environment differs from the bare one: %s", envDiff(got, want))
	}
	for _, kv := range got {
		if n := strings.ToUpper(envKey(kv)); n == "GITRUN_TEST_LEAK" || n == "GIT_DIR" || n == "HOME" {
			t.Errorf("git was handed %s", n)
		}
	}
}

// addedByTheStart is what the system's start adds to a child handed no environment: the stand-in at
// path, which prints its environment, run by proc with none.
func addedByTheStart(t *testing.T, path string) []string {
	t.Helper()
	res, err := proc.Run(t.Context(), proc.Cmd{Path: path, Env: []string{}, Timeout: time.Minute, MaxOutput: 1 << 20, Drain: drain})
	if err != nil || res.Code != 0 {
		t.Fatalf("the stand-in with no environment: code %d, %v", res.Code, err)
	}
	return lines(res.Stdout)
}

// lines is out split at its line ends; none when it is empty.
func lines(out []byte) []string {
	if len(out) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n"), "\n")
}

// envKey is the variable an environment entry sets: what comes before its first =, past a leading =
// that Windows keeps on its drive entries.
func envKey(kv string) string {
	start := 0
	if strings.HasPrefix(kv, "=") {
		start = 1
	}
	if i := strings.IndexByte(kv[start:], '='); i >= 0 {
		return kv[:start+i]
	}
	return kv
}

// envDiff says how got differs from want by name alone, so no failure prints a value the
// environment holds.
func envDiff(got, want []string) string {
	values := func(env []string) map[string][]string {
		m := map[string][]string{}
		for _, kv := range env {
			m[envKey(kv)] = append(m[envKey(kv)], kv)
		}
		return m
	}
	g, w := values(got), values(want)
	var missing, extra, changed []string
	for name, kvs := range w {
		switch v, ok := g[name]; {
		case !ok:
			missing = append(missing, name)
		case !slices.Equal(v, kvs):
			changed = append(changed, name)
		}
	}
	for name := range g {
		if _, ok := w[name]; !ok {
			extra = append(extra, name)
		}
	}
	slices.Sort(missing)
	slices.Sort(extra)
	slices.Sort(changed)
	return fmt.Sprintf("missing %q, extra %q, changed %q (%d entries, want %d)", missing, extra, changed, len(got), len(want))
}

// TestSnapshotsIdentityIsNoneTheProcessSets: with GIT_AUTHOR_* and GIT_COMMITTER_* set in the
// process, and author.*, committer.* and user.* in the repository's own configuration, Snapshot's
// commit and its index commit are gitrun <gitrun@invalid>'s.
//
// What it costs when this fails: a commit gitrun makes carries the name and email of whoever runs
// the caller, or one the repository chose.
func TestSnapshotsIdentityIsNoneTheProcessSets(t *testing.T) {
	// serial: t.Setenv, which the identity variables of the process under test are
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(name, "process")
	}
	for _, name := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(name, "process@example.invalid")
	}
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	appendConfig(t, repo, identityConfig)
	writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
	id, err := newGit(t, gittest.GitPath(t), &runs{}).Snapshot(t.Context(), repo)
	if err != nil || id == "" {
		t.Fatalf("Snapshot: %q, %v, want a commit", id, err)
	}
	gitrunsOwn(t, repo, id, id+"^2")
}

// TestCommitTreesIdentityIsNoneTheProcessSets: with GIT_AUTHOR_* and GIT_COMMITTER_* set in the
// process, and author.*, committer.* and user.* in the repository's own configuration,
// CommitTree's commit is gitrun <gitrun@invalid>'s.
//
// What it costs when this fails: a commit a hatch check makes carries the name and email of
// whoever runs the caller, or one the repository chose.
func TestCommitTreesIdentityIsNoneTheProcessSets(t *testing.T) {
	// serial: t.Setenv, which the identity variables of the process under test are
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(name, "process")
	}
	for _, name := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(name, "process@example.invalid")
	}
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	appendConfig(t, repo, identityConfig)
	id, err := newGit(t, gittest.GitPath(t), &runs{}).CommitTree(t.Context(), repo, "HEAD", "HEAD", "m\n")
	if err != nil || id == "" {
		t.Fatalf("CommitTree: %q, %v, want a commit", id, err)
	}
	gitrunsOwn(t, repo, id)
}

// TestArchiveReadsNoConfigurationTheProcessNames: with GIT_CONFIG_GLOBAL and GIT_CONFIG_SYSTEM set
// in the process to a file whose smudge filter the commit's .gitattributes names, and
// GIT_CONFIG_NOSYSTEM empty, Archive answers the tar and the filter never runs: git is handed none
// of the three (gitenv.Env), so it reads neither file.
//
// What it costs when this fails: a hatch check's tar of a commit runs a filter program the
// caller's environment names, which no read of Archive's own sees.
func TestArchiveReadsNoConfigurationTheProcessNames(t *testing.T) {
	// serial: t.Setenv, which the configuration variables of the process under test are
	repo, prog, mark := attributed(t, "* filter=x\n")
	global := filepath.Join(t.TempDir(), "global")
	writeFile(t, global, "[filter \"x\"]\n\tsmudge = "+slash(prog)+"\n\tprocess = "+slash(prog)+"\n", 0o600)
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_SYSTEM", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "")
	var buf strings.Builder
	err := newGit(t, gittest.GitPath(t), &runs{}).Archive(t.Context(), repo, "HEAD", &buf, maxStream)
	noMark(t, "Archive, with GIT_CONFIG_GLOBAL naming a smudge filter", mark, err)
	if err != nil || buf.Len() == 0 {
		t.Errorf("Archive with GIT_CONFIG_GLOBAL naming a smudge filter: %v, %d bytes, want the tar", err, buf.Len())
	}
}

// TestCommitTreeAsIsWho: CommitTreeAs with who writes a commit whose author and committer are who;
// with no who it is user.name and user.email from config, and not the GIT_AUTHOR_* or
// GIT_COMMITTER_* the process holds; with neither half in config it is a *NotReady naming
// user.name; a half that is empty or holds '<', '>', a newline or a NUL is ErrValue. Not parallel:
// it sets the process's environment.
//
// What it costs when this fails: a release commit is by gitrun, or by whoever's environment ran
// the release, not the person it names.
func TestCommitTreeAsIsWho(t *testing.T) {
	// serial: t.Setenv, which the identity variables of the process under test are
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "env")
	}
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	ctx := t.Context()
	head := r.head()
	tree := strings.TrimSpace(hostGit(t, r.dir, "rev-parse", head+"^{tree}"))
	if _, err := r.g.CommitTreeAs(ctx, r.dir, tree, head, "m\n", Identity{}); !isNotReady(err, NoIdentity) {
		t.Errorf("CommitTreeAs with no identity: %v, want a *NotReady, NoIdentity", err)
	}
	authored := func(id, want string) {
		t.Helper()
		body := hostGit(t, r.dir, "cat-file", "commit", id)
		for _, role := range []string{"author", "committer"} {
			if !strings.Contains(body, "\n"+role+" "+want+" ") {
				t.Errorf("%s's %s is not %s:\n%s", id, role, want, body)
			}
		}
	}
	id, err := r.g.CommitTreeAs(ctx, r.dir, tree, head, "m\n", Identity{"Rel Ease", "rel@example.com"})
	if err != nil {
		t.Fatalf("CommitTreeAs: %v", err)
	}
	authored(id, "Rel Ease <rel@example.com>")
	appendConfig(t, r.dir, "[user]\n\tname = Con Fig\n\temail = config@example.com\n")
	if id, err = r.g.CommitTreeAs(ctx, r.dir, tree, "", "root\n", Identity{}); err != nil {
		t.Fatalf("CommitTreeAs from config: %v", err)
	}
	authored(id, "Con Fig <config@example.com>")
	for _, who := range []Identity{
		{"", "a@b"}, {"a", ""}, {"a<", "a@b"}, {"a", "a>b"}, {"a\nb", "a@b"}, {"a", "a\x00b"},
	} {
		if _, err := r.g.CommitTreeAs(ctx, r.dir, tree, head, "m\n", who); !errors.Is(err, ErrValue) {
			t.Errorf("CommitTreeAs as %q: %v, want ErrValue", who, err)
		}
	}
	if id, err = r.g.CommitTree(ctx, r.dir, tree, head, "m\n"); err != nil {
		t.Fatalf("CommitTree: %v", err)
	}
	gitrunsOwn(t, r.dir, id)
}

// TestWorkInUsesNoTemporaryFolder: with a temporary folder that is not there, where nothing can be
// made and a Git without WorkIn makes no folder, each call that makes folders of its own answers on
// a Git of WorkIn, each makes them in the folder given, as its runs see, and each leaves that folder
// empty, after an answer and after an error.
//
// What it costs when this fails: a killed run leaves a copy of a person's work tree in the system's
// temporary folder, where the caller's sweep never looks; or each call leaves one more folder in the
// caller's.
func TestWorkInUsesNoTemporaryFolder(t *testing.T) {
	// serial: t.Setenv, which the temporary folder of the process under test is
	c := newWorkCalls(t)
	work, dir := t.TempDir(), t.TempDir()
	untaken := newRepo(t, map[string]string{"README": "r\n"})
	setIndex(t, untaken.dir, untaken.blob("x\n"), "git~1")
	gittest.AddRemote(t, untaken.dir, "origin", c.url+"-none")
	malformed := filepath.Join(dir, "malformed")
	writeFile(t, malformed, "[broken\n", 0o600)
	var made []string
	seen := WithOnRun(func(Ran) { made = append(made, names(t, work)...) })
	g, err := New(gittest.GitPath(t), WithHome(t.TempDir()), seen)
	if err != nil {
		t.Fatal(err)
	}
	w := workIn(t, g, work)
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, filepath.Join(dir, "missing"))
	}
	if _, err := g.HookKeys(t.Context(), c.config); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("HookKeys without WorkIn and with no temporary folder: %v, want fs.ErrNotExist", err)
	}

	ctx, file := t.Context(), Transport{Transports: []string{"file"}}
	texts := [][]byte{[]byte("*.txt\n")}
	for _, call := range []struct {
		name, folder string
		good, bad    func() error
	}{
		{"TreeOf", "gitrun-tree-", func() error { _, err := w.TreeOf(ctx, c.repo, c.folder); return err }, func() error { _, err := w.TreeOf(ctx, dir, c.folder); return err }},
		{"Excluded", "gitrun-match-", func() error { _, err := w.Excluded(ctx, c.repo, "", texts, true); return err }, func() error { _, err := w.Excluded(ctx, untaken.dir, "", texts, true); return err }},
		{"HookKeys", "gitrun-config-", func() error { _, err := w.HookKeys(ctx, c.config); return err }, func() error { _, err := w.HookKeys(ctx, malformed); return err }},
		{"RemoteRefsOf", "gitrun-url-", func() error { _, err := w.RemoteRefsOf(ctx, c.url, file, AllRefs()); return err }, func() error { _, err := w.RemoteRefsOf(ctx, c.url+"-none", file, AllRefs()); return err }},
		{"RemoteRefs", "gitrun-hooks-", func() error { _, err := w.RemoteRefs(ctx, c.repo, "origin", AllRefs()); return err }, func() error { _, err := w.RemoteRefs(ctx, untaken.dir, "origin", AllRefs()); return err }},
		{"Archive", "gitrun-hooks-", func() error { return w.Archive(ctx, c.repo, "HEAD", io.Discard, maxStream) }, func() error { return w.Archive(ctx, c.repo, "HEAD", io.Discard, 10) }},
	} {
		for _, end := range []struct {
			name  string
			run   func() error
			fails bool
		}{{"an answer", call.good, false}, {"an error", call.bad, true}} {
			made = nil
			if err := end.run(); (err != nil) != end.fails {
				t.Errorf("%s that ends in %s: %v", call.name, end.name, err)
			}
			if !slices.ContainsFunc(made, func(n string) bool { return strings.HasPrefix(n, call.folder) }) {
				t.Errorf("%s that ends in %s: its runs saw %q in the work folder, want a %s folder", call.name, end.name, made, call.folder)
			}
			if left := names(t, work); len(left) != 0 {
				t.Errorf("%s that ends in %s left %q in the work folder", call.name, end.name, left)
			}
		}
	}
}
