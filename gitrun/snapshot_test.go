package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestSnapshotRecordsTheWorkTreeAndMovesNoRef: Snapshot of a work tree whose tracked file changed
// and whose index holds a new file is a commit over HEAD whose tree has the work tree's content
// and whose second parent's tree has the index's; refs/stash, the stash list and HEAD are as they
// were. Its author and committer, and its index commit's, are gitrun <gitrun@invalid>, though the
// repository's own configuration names author.*, committer.* and user.*, and neither is signed
// (gitrunsOwn; TestSnapshotsIdentityIsNoneTheProcessSets adds GIT_AUTHOR_* and GIT_COMMITTER_*).
// A clean work tree is "". Below the top is a *NotReady, BelowTop; a clean filter of the
// repository's own configuration is a *NotReady, FilterConfig, and its program never runs.
//
// What it costs when this fails: the caller's snapshot moves refs/stash or a branch of a
// repository it only reads, or a commit it hands on carries a name and an email the repository
// chose.
func TestSnapshotRecordsTheWorkTreeAndMovesNoRef(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "d/e.txt": "e\n"}, nil)
	appendConfig(t, repo, identityConfig)
	head := strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD"))

	if id, err := g.Snapshot(t.Context(), repo); err != nil || id != "" {
		t.Fatalf("Snapshot of a clean work tree: %q, %v, want \"\"", id, err)
	}
	if _, err := g.Snapshot(t.Context(), filepath.Join(repo, "d")); !isNotReady(err, BelowTop) {
		t.Errorf("Snapshot below the top: %v, want a *NotReady, BelowTop", err)
	}

	writeFile(t, filepath.Join(repo, "c.txt"), "c\n", 0o600)
	hostGit(t, repo, "add", "c.txt")
	writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
	writeFile(t, filepath.Join(repo, "u.txt"), "u\n", 0o600)
	id, err := g.Snapshot(t.Context(), repo)
	if err != nil || len(id) != len(head) {
		t.Fatalf("Snapshot of a changed work tree: %q, %v, want a commit's full name", id, err)
	}
	if got := strings.TrimSpace(hostGit(t, repo, "rev-parse", id+"^1")); got != head {
		t.Errorf("the snapshot's first parent: %s, want HEAD, %s", got, head)
	}
	for _, c := range []struct{ rev, want string }{
		{id + ":a.txt", "b\n"},
		{id + ":c.txt", "c\n"},
		{id + "^2:a.txt", "a\n"},
		{id + "^2:c.txt", "c\n"},
	} {
		if got := hostGit(t, repo, "cat-file", "-p", c.rev); got != c.want {
			t.Errorf("%s: %q, want %q", c.rev, got, c.want)
		}
	}
	if out := hostGit(t, repo, "ls-tree", "--name-only", id, "u.txt"); out != "" {
		t.Errorf("the untracked u.txt is in the snapshot: %q", out)
	}
	gitrunsOwn(t, repo, id, id+"^2")
	if out := hostGit(t, repo, "for-each-ref", "refs/stash"); out != "" {
		t.Errorf("refs/stash after Snapshot: %q, want none", out)
	}
	if out := hostGit(t, repo, "stash", "list"); out != "" {
		t.Errorf("the stash list after Snapshot: %q, want none", out)
	}
	if got := strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD")); got != head {
		t.Errorf("HEAD after Snapshot: %s, want %s", got, head)
	}

	repo, prog, mark := planted(t)
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=x\n", 0o600)
	appendConfig(t, repo, "[filter \"x\"]\n\tclean = "+slash(prog)+"\n")
	writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
	_, err = g.Snapshot(t.Context(), repo)
	noMark(t, "Snapshot, a local clean filter", mark, err)
	if !isNotReady(err, FilterConfig) {
		t.Errorf("Snapshot, a local clean filter: %v, want a *NotReady, FilterConfig", err)
	}
}

// TestSnapshotRunsNoProgramASubmoduleOrTheRepositoryNames: a submodule checked out in the work
// tree, whose own configuration defines a clean filter its attributes name for its changed file
// and whose hooks folder holds post-index-change, makes Snapshot a *NotReady, Submodule, whose
// Found is its path, as does a submodule folder with a .git file; neither program runs. A
// submodule that is not checked out, an empty folder, is no reason: Snapshot answers a commit. A
// hook the repository's configuration names for post-index-change never runs, and on git 2.54
// and later is a *NotReady, HookConfig. A repository whose own core.hooksPath and .git/hooks hold
// post-index-change and reference-transaction has a snapshot, and runs neither.
//
// What it costs when this fails: git stash create runs git status in a submodule the caller does
// not own, under its configuration, and its clean filter runs on the caller's account; or the
// index write Snapshot makes fires the repository's hook.
func TestSnapshotRunsNoProgramASubmoduleOrTheRepositoryNames(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})
	gitlink := func(t *testing.T, repo, path, oid string) {
		t.Helper()
		hostGit(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+oid+","+path)
		hostGit(t, repo, "commit", "-q", "-m", "a submodule")
	}

	t.Run("a checked-out submodule", func(t *testing.T) {
		t.Parallel()
		repo, prog, mark := planted(t)
		inner := gittest.Repo(t, map[string]string{"s.txt": "s\n"}, nil)
		sub := filepath.Join(repo, "sub")
		gittest.Clone(t, inner, sub, 0)
		gitlink(t, repo, "sub", strings.TrimSpace(hostGit(t, sub, "rev-parse", "HEAD")))
		writeFile(t, filepath.Join(sub, ".git", "info", "attributes"), "* filter=x\n", 0o600)
		appendConfig(t, sub, "[filter \"x\"]\n\tclean = "+slash(prog)+"\n")
		plantHooks(t, filepath.Join(sub, ".git", "hooks"), mark)
		writeFile(t, filepath.Join(sub, "s.txt"), "changed\n", 0o600)
		writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
		_, err := g.Snapshot(t.Context(), repo)
		noMark(t, "Snapshot, a checked-out submodule", mark, err)
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != Submodule || nr.Found != "sub" {
			t.Errorf("Snapshot, a checked-out submodule: %v, want a *NotReady, Submodule, whose Found is sub", err)
		}
	})

	t.Run("a submodule folder with a .git file", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		gitlink(t, repo, "d/sub", strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD")))
		writeFile(t, filepath.Join(repo, "d", "sub", ".git"), "gitdir: "+slash(t.TempDir())+"\n", 0o600)
		_, err := g.Snapshot(t.Context(), repo)
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != Submodule || nr.Found != "d/sub" {
			t.Errorf("Snapshot, a .git file in a submodule's folder: %v, want a *NotReady, Submodule, whose Found is d/sub", err)
		}
	})

	t.Run("a submodule not checked out", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		gitlink(t, repo, "sub", strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD")))
		if err := os.Mkdir(filepath.Join(repo, "sub"), 0o750); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
		if id, err := g.Snapshot(t.Context(), repo); err != nil || id == "" {
			t.Errorf("Snapshot, a submodule not checked out: %q, %v, want a commit", id, err)
		}
	})

	t.Run("a hook the configuration names", func(t *testing.T) {
		t.Parallel()
		repo, prog, mark := planted(t)
		appendConfig(t, repo, "[hook \"probe\"]\n\tcommand = "+slash(prog)+"\n\tevent = post-index-change\n")
		writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
		found, err := g.version(t.Context(), gittest.GitPath(t), repo)
		if err != nil {
			t.Fatal(err)
		}
		id, err := g.Snapshot(t.Context(), repo)
		noMark(t, "Snapshot, a named hook", mark, err)
		if nr, ok := errors.AsType[*NotReady](err); found.atLeast(2, 54) && (!ok || nr.Reason != HookConfig) {
			t.Errorf("Snapshot, a named hook, on git %s: %q, %v, want a *NotReady, HookConfig", found.text, id, err)
		}
	})

	t.Run("the repository's hooks", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		mark := filepath.Join(t.TempDir(), "ran")
		dir := t.TempDir()
		plantConfig(t, repo, dir)
		plantHooks(t, dir, mark)
		plantHooks(t, filepath.Join(repo, ".git", "hooks"), mark)
		writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
		id, err := g.Snapshot(t.Context(), repo)
		noMark(t, "Snapshot, the repository's hooks", mark, err)
		if err != nil || id == "" {
			t.Errorf("Snapshot, the repository's hooks: %q, %v, want a commit", id, err)
		}
	})
}

// identityConfig names an author, a committer and a user other than gitrun, for a repository's own
// configuration.
const identityConfig = "[user]\n\tname = repo\n\temail = repo@example.invalid\n" +
	"[author]\n\tname = repo\n\temail = repo@example.invalid\n" +
	"[committer]\n\tname = repo\n\temail = repo@example.invalid\n"

// gitrunsOwn fails the test unless each of revs, in repo, is an unsigned commit whose author and
// committer are gitrun <gitrun@invalid>.
func gitrunsOwn(t *testing.T, repo string, revs ...string) {
	t.Helper()
	for _, rev := range revs {
		body := hostGit(t, repo, "cat-file", "commit", rev)
		for _, who := range []string{"author", "committer"} {
			if !strings.Contains(body, "\n"+who+" gitrun <gitrun@invalid> ") {
				t.Errorf("%s's %s is not gitrun <gitrun@invalid>:\n%s", rev, who, body)
			}
		}
		if strings.Contains(body, "\ngpgsig") {
			t.Errorf("%s is signed:\n%s", rev, body)
		}
	}
}
