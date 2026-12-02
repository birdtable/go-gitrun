package gitrun

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestStatusRefusesAFilterTheRepositoryDefines: a clean or process filter that the repository's own
// configuration defines, in its local file, behind a local include.path, or in a linked worktree's
// config.worktree, makes Status a *NotReady, FilterConfig, whose Found names the key. Its Fix is
// the one fixed line, with no text of the repository's: a driver named with $( and a backtick
// gives a Fix that holds neither. The planted program never runs, and git status never starts.
//
// What it costs when this fails: an agent writes filter.x.clean into its clone's config and names
// x in an attribute, and the caller's status runs that program on the caller's account; or it
// names the driver $(...), and the Fix the operator types runs what the name holds.
func TestStatusRefusesAFilterTheRepositoryDefines(t *testing.T) {
	t.Parallel()
	fix := (&NotReady{Reason: FilterConfig}).Fix()
	for _, c := range []struct{ name, driver, variable string }{
		{"local, clean", "x", "clean"},
		{"local, process", "x", "process"},
		{"include.path", "x", "clean"},
		{"a linked worktree's config.worktree", "x", "clean"},
		{"a driver named with $( and a backtick", "$(id)`id`", "clean"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo, prog, mark := planted(t)
			key := "filter." + c.driver + "." + c.variable
			writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter="+c.driver+"\n", 0o600)
			set := fmt.Sprintf("[filter %q]\n\t%s = %s\n", c.driver, c.variable, slash(prog))
			root := repo
			switch c.name {
			case "include.path":
				writeFile(t, filepath.Join(repo, ".git", "inc"), set, 0o600)
				appendConfig(t, repo, "[include]\n\tpath = inc\n")
			case "a linked worktree's config.worktree":
				root = linkedWorktree(t, repo, set)
			default:
				appendConfig(t, repo, set)
			}
			writeFile(t, filepath.Join(root, "a.txt"), "b\n", 0o600)
			r := &runs{}
			st, err := newGit(t, gittest.GitPath(t), r).Status(t.Context(), root)
			noMark(t, c.name, mark, err)
			nr, ok := errors.AsType[*NotReady](err)
			if !ok || nr.Reason != FilterConfig || nr.Found != key {
				t.Fatalf("Status: %+v, %v, want a *NotReady, FilterConfig, whose Found is %s", st, err, key)
			}
			if got := nr.Fix(); got != fix || strings.Contains(got, "$(") || strings.Contains(got, "`") {
				t.Errorf("Fix %q: want the fixed line %q, with no $( and no backtick", got, fix)
			}
			if slices.Contains(r.verbs(), "status") {
				t.Errorf("git status ran after the filter was found: %q", r.verbs())
			}
		})
	}
}

// TestStatusCountsWhatGitStatusCounts: in a repository whose attributes name a driver no
// configuration defines, Status answers the branch and the counts git status gives: one path
// staged, one changed in the work tree, one untracked file; no upstream gives nil Ahead and
// Behind. Under a planted core.fsmonitor and a post-index-change hook in .git/hooks, neither
// runs, and the index file's bytes are as they were, though a staged file's time moved, which a
// status that may write refreshes in the index.
//
// What it costs when this fails: a watch reads a clean tree as dirty or a dirty one as clean, takes
// "no upstream" for "even with it", or its read runs the repository's fsmonitor or hook, or
// rewrites an index another process is using.
func TestStatusCountsWhatGitStatusCounts(t *testing.T) {
	t.Parallel()
	dir, prog, mark := planted(t)
	writeFile(t, filepath.Join(dir, "b.txt"), "b\n", 0o600)
	writeFile(t, filepath.Join(dir, ".git", "info", "attributes"), "* filter=undefined\n", 0o600)
	appendConfig(t, dir, fmt.Sprintf("[core]\n\tfsmonitor = %s\n", slash(prog)))
	plantHooks(t, filepath.Join(dir, ".git", "hooks"), mark)
	r := &repo{t: t, g: newGit(t, gittest.GitPath(t), &runs{}), ran: &runs{}, dir: dir, hooks: value(t, Path(), t.TempDir())}
	r.git("", "", "update-index", "--add", "b.txt")
	writeFile(t, filepath.Join(dir, "a.txt"), "c\n", 0o600)
	later := time.Now().Add(time.Hour)
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.Chtimes(filepath.Join(dir, name), later, later); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(dir, "u.txt"), "u\n", 0o600)
	index, err := os.ReadFile(r.gitDir("index"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.g.Status(t.Context(), dir)
	noMark(t, "Status under a planted fsmonitor and post-index-change hook", mark, err)
	want := Status{Branch: r.git("", "", "rev-parse", "--abbrev-ref", "HEAD"), Staged: 1, Changed: 1, Untracked: 1}
	if err != nil || got.Branch != want.Branch || got.Ahead != nil || got.Behind != nil || got.Upstream != "" ||
		got.Detached || got.Staged != 1 || got.Changed != 1 || got.Untracked != 1 || got.Unmerged != 0 {
		t.Errorf("Status: %+v, %v, want %+v", got, err, want)
	}
	after, err := os.ReadFile(r.gitDir("index"))
	if err != nil || !bytes.Equal(index, after) {
		t.Errorf("the index file changed under Status (%v)", err)
	}
}

// TestStatusCountsAgainstTheUpstream: a branch whose upstream is two commits past it is Behind 2
// and Ahead 0, with the upstream's name.
//
// What it costs when this fails: a watch reads a branch as up to date that is behind, or
// as behind by a count git never gave.
func TestStatusCountsAgainstTheUpstream(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	tree := r.git("", "", "rev-parse", "HEAD^{tree}")
	r.ref("refs/heads/up", r.commit(tree, "two", r.commit(tree, "one", r.head())))
	branch := r.git("", "", "rev-parse", "--abbrev-ref", "HEAD")
	appendConfig(t, r.dir, fmt.Sprintf("[branch %q]\n\tremote = .\n\tmerge = refs/heads/up\n", branch))
	got, err := r.g.Status(t.Context(), r.dir)
	if err != nil || got.Upstream != "up" || got.Ahead == nil || *got.Ahead != 0 || got.Behind == nil || *got.Behind != 2 {
		t.Errorf("Status: upstream %q, Ahead %s, Behind %s, %v, want upstream up, Ahead 0 and Behind 2", got.Upstream, count(got.Ahead), count(got.Behind), err)
	}
}

// TestStatusCountsANewFolderAsUntracked: a clean work tree counts nothing; untracked files in a
// new folder count as that one folder, so the tree is not clean, and a folder that holds only an
// ignored file counts nothing more, as git status --untracked-files=normal and =all agree.
//
// What it costs when this fails: a check that the tree is clean before a tag passes a tree whose
// new folder holds files the tag leaves out, or fails on a folder of ignored files.
func TestStatusCountsANewFolderAsUntracked(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	check := func(what string, untracked int) {
		t.Helper()
		got, err := r.g.Status(t.Context(), r.dir)
		if err != nil || got.Staged != 0 || got.Changed != 0 || got.Unmerged != 0 || got.Untracked != untracked {
			t.Errorf("Status, %s: %+v, %v, want %d untracked and nothing else", what, got, err, untracked)
		}
	}
	check("a clean work tree", 0)
	writeFile(t, filepath.Join(r.dir, ".git", "info", "exclude"), "*.log\n", 0o600)
	writeFile(t, filepath.Join(r.dir, "i", "x.log"), "x\n", 0o600)
	check("a folder of an ignored file", 0)
	writeFile(t, filepath.Join(r.dir, "n", "a.txt"), "a\n", 0o600)
	writeFile(t, filepath.Join(r.dir, "n", "b.txt"), "b\n", 0o600)
	check("a new folder of two files", 1)
}

// TestStatusRunsTheAccountsFilterUnderWithHome: a filter of the account's, defined in WithHome's
// folder, runs under a Git made with WithHome, as git runs it, and not under one made without.
//
// What it costs when this fails: the account's own filter, LFS's among them, silently stops
// running, so every file it filters reads as changed; or a home the caller did not hand in is read.
func TestStatusRunsTheAccountsFilterUnderWithHome(t *testing.T) {
	t.Parallel()
	repo, prog, mark := planted(t)
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=x\n", 0o600)
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), fmt.Sprintf("[filter \"x\"]\n\tclean = %s\n", slash(prog)), 0o600)
	writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(repo, "a.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	if _, err := newGit(t, gittest.GitPath(t), &runs{}).Status(t.Context(), repo); err != nil {
		t.Fatal(err)
	}
	noMark(t, "Status without WithHome", mark, nil)
	if _, err := newGit(t, gittest.GitPath(t), &runs{}, WithHome(home)).Status(t.Context(), repo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Errorf("the account's filter did not run under WithHome: %v", err)
	}
}

// TestStatusReadsWhatGitStatusPrints: parseStatus reads the branch headers, a detached HEAD, every
// entry's kind and a rename's second path, skips a header it does not know, and refuses output git
// does not print.
//
// What it costs when this fails: a rename's old path is counted as an entry, a stash header fails
// a read git answered, or a line of another format passes as a count.
func TestStatusReadsWhatGitStatusPrints(t *testing.T) {
	t.Parallel()
	z := func(lines ...string) []byte { return []byte(strings.Join(lines, "\x00") + "\x00") }
	got, err := parseStatus(z("# branch.oid abc", "# branch.head (detached)", "# stash 2",
		"1 M. N... 100644 100644 100644 a a p q", "2 R. N... 100644 100644 100644 a a R100 new", "old",
		"1 .M N... 100644 100644 100644 a a 1 x", "u UU N... 1 1 1 1 a a a u x", "? x", "? y"))
	if err != nil || !got.Detached || got.Branch != "" || got.Ahead != nil || got.Staged != 2 || got.Changed != 1 ||
		got.Unmerged != 1 || got.Untracked != 2 {
		t.Errorf("parseStatus: %+v, %v", got, err)
	}
	got, err = parseStatus(z("# branch.head main", "# branch.upstream origin/main", "# branch.ab +3 -0"))
	if err != nil || got.Branch != "main" || got.Upstream != "origin/main" || count(got.Ahead) != "3" || count(got.Behind) != "0" {
		t.Errorf("parseStatus of a branch: %+v, Ahead %s, Behind %s, %v", got, count(got.Ahead), count(got.Behind), err)
	}
	for _, out := range [][]byte{
		[]byte("? x"), z("! ignored"), z("x y"), z("1"), z("2 R. N... 100644 100644 100644 a a R100 new"),
		z("# branch.ab 3 -0"), z("# branch.ab +3"), z("# branch.ab +-1 -0"),
	} {
		if st, err := parseStatus(out); err == nil {
			t.Errorf("parseStatus(%q): %+v, want an error", out, st)
		}
	}
}

// count is a count of Status's as a test prints it: "nil", or the number.
func count(n *int) string {
	if n == nil {
		return "nil"
	}
	return fmt.Sprint(*n)
}

// linkedWorktree makes a linked worktree of repo by hand, as git worktree add lays one out, at
// HEAD's commit, detached, with repo's index and config in its own config.worktree, and is its
// folder.
func linkedWorktree(t *testing.T, repo, config string) string {
	t.Helper()
	g := newGit(t, gittest.GitPath(t), &runs{})
	head, err := g.Run(t.Context(), repo, Verb{Name: "rev-parse", Args: words("rev-parse", "HEAD"), Max: maxStdout}, Input{})
	if err != nil {
		t.Fatal(err)
	}
	wt, admin := t.TempDir(), filepath.Join(repo, ".git", "worktrees", "wt")
	appendConfig(t, repo, "[extensions]\n\tworktreeConfig = true\n")
	writeFile(t, filepath.Join(admin, "HEAD"), string(head), 0o600)
	writeFile(t, filepath.Join(admin, "commondir"), "../..\n", 0o600)
	writeFile(t, filepath.Join(admin, "gitdir"), slash(filepath.Join(wt, ".git"))+"\n", 0o600)
	writeFile(t, filepath.Join(admin, "config.worktree"), config, 0o600)
	index, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(admin, "index"), string(index), 0o600)
	writeFile(t, filepath.Join(wt, ".git"), "gitdir: "+slash(admin)+"\n", 0o600)
	return wt
}
