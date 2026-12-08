package gitrun

import (
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// readers is a repository of three commits, the first a.txt alone, the second a line more and
// b.txt, the third a line more and b.txt moved to d/b2.txt; a linked work tree on a branch side,
// one commit past the second; a remote origin at an https url; and the three commits' names.
func readers(t *testing.T) (repo, linked string, commits [3]string) {
	t.Helper()
	repo = gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	head := func(dir string) string { return strings.TrimSpace(hostGit(t, dir, "rev-parse", "HEAD")) }
	commits[0] = head(repo)
	writeFile(t, filepath.Join(repo, "a.txt"), "a\nb\n", 0o600)
	writeFile(t, filepath.Join(repo, "b.txt"), "b\n", 0o600)
	hostGit(t, repo, "add", "a.txt", "b.txt")
	hostGit(t, repo, "commit", "-q", "-m", "second")
	commits[1] = head(repo)
	linked = filepath.Join(t.TempDir(), "side")
	hostGit(t, repo, "worktree", "add", "-q", "-b", "side", linked)
	writeFile(t, filepath.Join(linked, "s.txt"), "s\n", 0o600)
	hostGit(t, linked, "add", "s.txt")
	hostGit(t, linked, "commit", "-q", "-m", "side")
	writeFile(t, filepath.Join(repo, "a.txt"), "a\nb\nc\n", 0o600)
	writeFile(t, filepath.Join(repo, "d", "b2.txt"), "b\n", 0o600)
	hostGit(t, repo, "rm", "-q", "b.txt")
	hostGit(t, repo, "add", "a.txt", "d/b2.txt")
	hostGit(t, repo, "commit", "-q", "-m", "third")
	commits[2] = head(repo)
	hostGit(t, repo, "remote", "add", "origin", "https://example.com/r.git")
	return repo, linked, commits
}

// TestTheReadersAnswerWhatGitPrints: on readers' repository, Changed answers what git diff
// --name-only --no-renames base...head prints, for the first commit to the third and the side
// branch to the third; Blame what git blame --line-porcelain prints of a.txt at the third and
// d/b2.txt, line by line; Worktrees what git worktree list --porcelain prints, in its order; and
// RemoteURL what git config remote.origin.url holds, which git remote get-url prints too until a
// url.<base>.insteadOf rewrites it, and then not: RemoteURL answers the url configured, with no
// user name or password.
//
// What it costs when this fails: a caller that scopes a review, a blame or a clean-up by these
// answers acts on paths, lines, work trees or a remote git would not name.
func TestTheReadersAnswerWhatGitPrints(t *testing.T) {
	t.Parallel()
	repo, linked, commits := readers(t)
	g := newGit(t, gittest.GitPath(t), &runs{})
	ctx := t.Context()

	for _, c := range [][2]string{{commits[0], commits[2]}, {"side", commits[2]}, {commits[2], commits[2]}} {
		got, err := g.Changed(ctx, repo, c[0], c[1])
		if err != nil {
			t.Fatalf("Changed %s %s: %v", c[0], c[1], err)
		}
		want := strings.Fields(hostGit(t, repo, "diff", "--name-only", "--no-renames", c[0]+"..."+c[1]))
		slices.Sort(want)
		if !slices.Equal(got, want) || got == nil {
			t.Errorf("Changed %s %s = %q, want %q", c[0], c[1], got, want)
		}
	}

	for _, path := range []string{"a.txt", "d/b2.txt"} {
		got, err := g.Blame(ctx, repo, commits[2], path)
		if err != nil {
			t.Fatalf("Blame %s: %v", path, err)
		}
		if want := blamed(t, hostGit(t, repo, "blame", "--line-porcelain", commits[2], "--", path)); !slices.Equal(got, want) {
			t.Errorf("Blame %s = %+v, want %+v", path, got, want)
		}
	}
	if got, err := g.Blame(ctx, repo, commits[2], "a.txt"); err == nil && (len(got) != 3 || got[0].Commit != commits[0] || got[1].Commit != commits[1] || got[2].Commit != commits[2]) {
		t.Errorf("Blame a.txt = %+v, want one line from each commit", got)
	}

	trees, err := g.Worktrees(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if want := worktreesOf(t, hostGit(t, repo, "worktree", "list", "--porcelain")); !slices.Equal(trees, want) || len(trees) != 2 {
		t.Errorf("Worktrees = %+v, want %+v", trees, want)
	}
	if len(trees) == 2 && (trees[1].Path != linked && !strings.HasSuffix(trees[1].Path, filepath.Base(linked)) || trees[1].Branch != "refs/heads/side") {
		t.Errorf("Worktrees' linked one = %+v, want %s on refs/heads/side", trees[1], linked)
	}

	url := func(name string) string {
		t.Helper()
		u, err := g.RemoteURL(ctx, repo, name)
		if err != nil {
			t.Fatalf("RemoteURL %s: %v", name, err)
		}
		return u
	}
	if got, want := url("origin"), strings.TrimSpace(hostGit(t, repo, "remote", "get-url", "origin")); got != want {
		t.Errorf("RemoteURL origin = %q, want get-url's %q", got, want)
	}
	hostGit(t, repo, "config", "url.https://mirror.example/.insteadOf", "https://example.com/")
	got, configured, rewritten := url("origin"), strings.TrimSpace(hostGit(t, repo, "config", "remote.origin.url")), strings.TrimSpace(hostGit(t, repo, "remote", "get-url", "origin"))
	if got != configured || got == rewritten {
		t.Errorf("RemoteURL origin under insteadOf = %q, want the configured %q, not get-url's %q", got, configured, rewritten)
	}
	hostGit(t, repo, "remote", "add", "account", "https://user:pw@example.com/a.git")
	if got := url("account"); got != "https://example.com/a.git" {
		t.Errorf("RemoteURL account = %q, want it with no user name or password", got)
	}
}

// blamed is the lines git blame --line-porcelain printed in out.
func blamed(t *testing.T, out string) []Line {
	t.Helper()
	var lines []Line
	var cur Line
	for l := range strings.Lines(out) {
		l = strings.TrimSuffix(l, "\n")
		f := strings.Fields(l)
		switch {
		case strings.HasPrefix(l, "\t"):
			cur.Text = l[1:]
			lines = append(lines, cur)
		case len(f) >= 3 && len(f[0]) == 40 && isHex(f[0]):
			orig, err1 := strconv.Atoi(f[1])
			final, err2 := strconv.Atoi(f[2])
			if err := errors.Join(err1, err2); err != nil {
				t.Fatal(err)
			}
			cur = Line{Commit: f[0], Orig: orig, Final: final}
		case strings.HasPrefix(l, "filename "):
			cur.Path = strings.TrimPrefix(l, "filename ")
		}
	}
	return lines
}

func isHex(s string) bool { _, err := hex.DecodeString(s); return err == nil }

// worktreesOf is the work trees git worktree list --porcelain printed in out.
func worktreesOf(t *testing.T, out string) []Worktree {
	t.Helper()
	var trees []Worktree
	for rec := range strings.SplitSeq(strings.TrimSpace(out), "\n\n") {
		var w Worktree
		for l := range strings.Lines(rec) {
			k, v, _ := strings.Cut(strings.TrimSuffix(l, "\n"), " ")
			switch k {
			case "worktree":
				w.Path = filepath.FromSlash(v)
			case "HEAD":
				w.Head = v
			case "branch":
				w.Branch = v
			case "detached":
				w.Detached = true
			case "bare":
				w.Bare = true
			case "locked":
				w.Locked = true
			case "prunable":
				w.Prunable = true
			default:
				t.Fatalf("worktree list printed %q", l)
			}
		}
		trees = append(trees, w)
	}
	return trees
}

// TestAReaderHandedADashStartsNothing: Changed, Patch, PatchPaths, CommitPatch, Blame and RemoteURL handed a revision, a path or
// a name that starts with -, or RemoteURL an empty name, are ErrValue, and gitrun starts no
// program, git's version read included.
//
// What it costs when this fails: git reads --output=<file> as diff-tree's option and writes the
// file, or a remote's name as an option of config.
func TestAReaderHandedADashStartsNothing(t *testing.T) {
	t.Parallel()
	logPath, log := logged(t)
	r := &runs{}
	g := newGit(t, logPath, r)
	ctx, root := t.Context(), t.TempDir()
	calls := map[string]func() error{
		"Changed -x HEAD":          func() error { _, err := g.Changed(ctx, root, "-x", "HEAD"); return err },
		"Changed HEAD --output=/x": func() error { _, err := g.Changed(ctx, root, "HEAD", "--output=/x"); return err },
		"Patch -R HEAD":            func() error { _, err := g.Patch(ctx, root, "-R", "HEAD"); return err },
		"Patch HEAD --ext-diff":    func() error { _, err := g.Patch(ctx, root, "HEAD", "--ext-diff"); return err },
		"CommitPatch --cc":         func() error { _, err := g.CommitPatch(ctx, root, "--cc"); return err },
		"PatchPaths -R HEAD": func() error {
			_, err := g.PatchPaths(ctx, root, "-R", "HEAD", Paths{Include: []string{"a.txt"}})
			return err
		},
		"PatchPaths HEAD --cc": func() error {
			_, err := g.PatchPaths(ctx, root, "HEAD", "--cc", Paths{Exclude: []string{"a.txt"}})
			return err
		},
		"Blame -L1 a.txt":         func() error { _, err := g.Blame(ctx, root, "-L1", "a.txt"); return err },
		"Blame HEAD --textconv":   func() error { _, err := g.Blame(ctx, root, "HEAD", "--textconv"); return err },
		"RemoteURL --show-origin": func() error { _, err := g.RemoteURL(ctx, root, "--show-origin"); return err },
		"RemoteURL -":             func() error { _, err := g.RemoteURL(ctx, root, "-"); return err },
		"RemoteURL of no name":    func() error { _, err := g.RemoteURL(ctx, root, ""); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrValue) {
			t.Errorf("%s: %v, want ErrValue", name, err)
		}
	}
	startedNothing(t, "a reader handed a dash", log, r)
}

// TestBlameAndChangedRunNoDiffProgram: in a repository whose attributes give every path the diff
// driver x, with diff.x.textconv, diff.x.command and diff.external naming a program, Blame and
// Changed answer and leave no mark.
//
// What it costs when this fails: blaming or listing a branch someone else pushed runs a program
// its repository's configuration names.
func TestBlameAndChangedRunNoDiffProgram(t *testing.T) {
	t.Parallel()
	repo, prog, mark := planted(t)
	first := strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD"))
	writeFile(t, filepath.Join(repo, ".gitattributes"), "* diff=x\n", 0o600)
	writeFile(t, filepath.Join(repo, "a.txt"), "a\nb\n", 0o600)
	hostGit(t, repo, "add", ".gitattributes", "a.txt")
	hostGit(t, repo, "commit", "-q", "-m", "attributes")
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* diff=x\n", 0o600)
	appendConfig(t, repo, fmt.Sprintf("[diff \"x\"]\n\ttextconv = %[1]s\n\tcommand = %[1]s\n[diff]\n\texternal = %[1]s\n", slash(prog)))
	g := newGit(t, gittest.GitPath(t), &runs{})
	lines, err := g.Blame(t.Context(), repo, "HEAD", "a.txt")
	noMark(t, "Blame with diff.x.textconv", mark, err)
	if err != nil || len(lines) != 2 || lines[1].Text != "b" {
		t.Errorf("Blame with diff.x.textconv = %+v, %v, want a and b", lines, err)
	}
	paths, err := g.Changed(t.Context(), repo, first, "HEAD")
	noMark(t, "Changed with diff.x.textconv", mark, err)
	if want := []string{".gitattributes", "a.txt"}; err != nil || !slices.Equal(paths, want) {
		t.Errorf("Changed with diff.x.textconv = %q, %v, want %q", paths, err, want)
	}
}
