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
	"github.com/birdtable/go-proc/proc"
)

// diverged is a repository whose HEAD and branch ahead each add a commit over the one they share,
// a.txt "a\n" and b.txt "b\n": HEAD writes main's text into a.txt, ahead writes files' into each
// path it names. ahead is made in a throwaway worktree, which is removed.
func diverged(t *testing.T, main string, files map[string]string) string {
	t.Helper()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"}, nil)
	hostGit(t, repo, "branch", "ahead")
	ahead := filepath.Join(t.TempDir(), "ahead")
	hostGit(t, repo, "worktree", "add", "-q", "--detach", ahead, "ahead")
	for name, body := range files {
		writeFile(t, filepath.Join(ahead, name), body, 0o600)
	}
	hostGit(t, ahead, "commit", "-q", "-am", "ahead")
	hostGit(t, repo, "update-ref", "refs/heads/ahead", strings.TrimSpace(hostGit(t, ahead, "rev-parse", "HEAD")))
	hostGit(t, repo, "worktree", "remove", "--force", ahead)
	hostGit(t, repo, "worktree", "prune")
	writeFile(t, filepath.Join(repo, "a.txt"), main, 0o600)
	hostGit(t, repo, "commit", "-q", "-am", "main")
	return repo
}

// TestMergeTreeAnswersCleanOrItsConflicts: a merge of two commits that change different files is
// Clean, with no conflict, and its Tree is the one git merge-tree --write-tree prints; one of two
// commits that change a.txt each their own way is not Clean, names a.txt alone, and its Tree is
// git's too. The refs, the index file's bytes and the work tree are as they were.
//
// What it costs when this fails: a check reads a conflicting change as one that merges, or the
// reverse; or its read of a merge moves a branch, rewrites the index or the person's files.
func TestMergeTreeAnswersCleanOrItsConflicts(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name      string
		ahead     map[string]string
		clean     bool
		conflicts []string
	}{
		{"different files", map[string]string{"b.txt": "ahead\n"}, true, []string{}},
		{"one file each its own way", map[string]string{"a.txt": "ahead\n"}, false, []string{"a.txt"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo := diverged(t, "main\n", c.ahead)
			refs := hostGit(t, repo, "show-ref", "--head")
			index, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
			if err != nil {
				t.Fatal(err)
			}
			want, _, _ := strings.Cut(hostMergeTree(t, repo), "\n")
			m, err := newGit(t, gittest.GitPath(t), &runs{}).MergeTree(t.Context(), repo, "HEAD", "ahead")
			if err != nil {
				t.Fatalf("MergeTree: %v", err)
			}
			if m.Tree != want || m.Clean != c.clean || !slices.Equal(m.Conflicts, c.conflicts) || m.Conflicts == nil {
				t.Errorf("MergeTree: %+v, want tree %s, Clean %v, Conflicts %q (never nil)", m, want, c.clean, c.conflicts)
			}
			if got := hostGit(t, repo, "show-ref", "--head"); got != refs {
				t.Errorf("the refs moved:\n%s\nwant\n%s", got, refs)
			}
			if got, err := os.ReadFile(filepath.Join(repo, ".git", "index")); err != nil || !bytes.Equal(got, index) {
				t.Errorf("the index file changed (%v)", err)
			}
			if got, err := os.ReadFile(filepath.Join(repo, "a.txt")); err != nil || string(got) != "main\n" {
				t.Errorf("a.txt is %q (%v), want main's text", got, err)
			}
		})
	}
}

// hostMergeTree is what the host's git merge-tree --write-tree prints for HEAD and ahead, the tree
// on its first line: exit 0 for a clean merge and 1 for one with conflicts. It is handed the two
// commits' full names, as MergeTree hands them, since a conflicted file's markers name the commits
// as merge-tree was given them, and so its tree does. It runs as hostGit does, past gitrun, since
// a caller's Verb of merge-tree is refused.
func hostMergeTree(t *testing.T, repo string) string {
	t.Helper()
	ends := strings.Fields(hostGit(t, repo, "rev-parse", "HEAD^{commit}", "ahead^{commit}"))
	if len(ends) != 2 {
		t.Fatalf("rev-parse of HEAD and ahead: %q", ends)
	}
	args := append([]string{"merge-tree", "--write-tree", "--name-only", "--end-of-options"}, ends...)
	c := proc.Cmd{Path: gittest.GitPath(t), Args: args, Dir: repo, Env: gittest.Git(t.TempDir()), Timeout: time.Minute, MaxOutput: maxListing, Drain: drain}
	res, err := proc.Run(t.Context(), c)
	if err != nil || res.Code != 0 && res.Code != 1 {
		t.Fatalf("the host's merge-tree: %v, exit %d: %s", err, res.Code, res.Stderr)
	}
	return string(res.Stdout)
}

// TestMergeTreeRefusesADriverOrFilterTheRepositoryDefines: a merge driver, or a clean, smudge or
// process filter, that the repository's own configuration defines, in its local file, behind a
// local include.path, or in a linked worktree's config.worktree, makes MergeTree a *NotReady,
// MergeDriverConfig for the driver and FilterConfig for a filter, whose Found names the key and
// whose Fix is the fixed line. Both commits change a.txt, which an attribute hands to the driver and
// the filter, under merge.renormalize, so a merge-tree that started would run it. The planted
// program never runs, and merge-tree never starts.
//
// What it costs when this fails: an agent writes merge.x.driver into its clone's config and names x
// in an attribute, and the caller's read of a merge runs that program on the caller's account.
func TestMergeTreeRefusesADriverOrFilterTheRepositoryDefines(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, section, variable, where string
		reason                         Reason
	}{
		{"a local merge driver", "merge", "driver", "local", MergeDriverConfig},
		{"a merge driver behind an [include]", "merge", "driver", "include", MergeDriverConfig},
		{"a merge driver in a linked worktree's config.worktree", "merge", "driver", "worktree", MergeDriverConfig},
		{"a clean filter", "filter", "clean", "local", FilterConfig},
		{"a smudge filter", "filter", "smudge", "local", FilterConfig},
		{"a process filter", "filter", "process", "local", FilterConfig},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo := diverged(t, "main\n", map[string]string{"a.txt": "ahead\n"})
			_, prog, mark := planted(t)
			key := c.section + ".x." + c.variable
			writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* merge=x filter=x\n", 0o600)
			appendConfig(t, repo, "[merge]\n\trenormalize = true\n")
			set := fmt.Sprintf("[%s \"x\"]\n\t%s = %s\n", c.section, c.variable, slash(prog))
			root := repo
			switch c.where {
			case "include":
				writeFile(t, filepath.Join(repo, ".git", "inc"), set, 0o600)
				appendConfig(t, repo, "[include]\n\tpath = inc\n")
			case "worktree":
				root = linkedWorktree(t, repo, set)
			default:
				appendConfig(t, repo, set)
			}
			r := &runs{}
			m, err := newGit(t, gittest.GitPath(t), r).MergeTree(t.Context(), root, "HEAD", "ahead")
			noMark(t, c.name, mark, err)
			nr, ok := errors.AsType[*NotReady](err)
			if !ok || nr.Reason != c.reason || nr.Found != key {
				t.Fatalf("MergeTree: %+v, %v, want a *NotReady, %v, whose Found is %s", m, err, c.reason, key)
			}
			if got, fix := nr.Fix(), (&NotReady{Reason: c.reason}).Fix(); got != fix {
				t.Errorf("Fix %q, want the fixed line %q", got, fix)
			}
			if slices.Contains(r.verbs(), "merge-tree") {
				t.Errorf("git merge-tree ran after the program was found: %q", r.verbs())
			}
		})
	}
}
