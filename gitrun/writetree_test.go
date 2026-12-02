package gitrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestWriteTreeWritesAnIndexsTrees: WriteTree of an index in a folder of os.MkdirTemp's, of one in
// the repository's own git dir, and of the repository's own ("") each answers the tree the host's
// git write-tree prints of the same index, in a repository whose core.hooksPath and .git/hooks
// hold post-index-change. An index in the work tree, one in another repository's git dir, one
// that is itself a link (in a temporary folder or in the git dir, to a file in the work tree), one
// reached through a folder that is a link to the work tree, a folder, a missing file and a path not
// absolute are each an ErrValue, and write-tree never starts. An index with an unmerged path is a
// *Failed that says so; a root below the top is a *NotReady, BelowTop. No answer leaves a mark.
//
// What it costs when this fails: a hatch check's write-tree reads, and writes back, an index a
// repository planted in its own work tree or links to, or a hook fires.
func TestWriteTreeWritesAnIndexsTrees(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})

	t.Run("a temporary index, one in the git dir and the repository's own", func(t *testing.T) {
		t.Parallel()
		repo, _, mark := planted(t)
		writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
		hostGit(t, repo, "add", "a.txt")
		want := strings.TrimSuffix(hostGit(t, repo, "write-tree"), "\n")
		temp := tempIndex(t, repo)
		inGitDir := filepath.Join(repo, ".git", "gitrun-index")
		copyFile(t, filepath.Join(repo, ".git", "index"), inGitDir)
		// the hooks go in after the host's add and write-tree, which fire post-index-change, so a
		// mark is WriteTree's alone
		hooks := t.TempDir()
		plantConfig(t, repo, hooks)
		plantHooks(t, hooks, mark)
		plantHooks(t, filepath.Join(repo, ".git", "hooks"), mark)
		for _, c := range []struct{ what, index string }{{"a temporary index", temp}, {"an index in the git dir", inGitDir}, {"the repository's own", ""}} {
			got, err := g.WriteTree(t.Context(), repo, c.index)
			noMark(t, "WriteTree, "+c.what, mark, err)
			if err != nil || got != want {
				t.Errorf("WriteTree, %s: %q, %v, want the host's %q", c.what, got, err, want)
			}
		}
		if head := strings.TrimSuffix(hostGit(t, repo, "rev-parse", "HEAD^{tree}"), "\n"); head == want {
			t.Errorf("the index's tree is HEAD's, %s: the rows read nothing staged", head)
		}
	})

	t.Run("an index in the wrong place", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		other := gittest.Repo(t, map[string]string{"b.txt": "b\n"}, nil)
		inTree := filepath.Join(repo, "idx")
		copyFile(t, filepath.Join(repo, ".git", "index"), inTree)
		type row struct{ what, index string }
		rows := []row{
			{"an index in the work tree", inTree},
			{"an index in another repository's git dir", filepath.Join(other, ".git", "index")},
			{"a folder", t.TempDir()},
			{"a missing file", filepath.Join(t.TempDir(), "index")},
			{"a path not absolute", "index"},
		}
		dir := t.TempDir()
		links := []struct{ what, link, to string }{
			{"a link in a temporary folder to a file in the work tree", filepath.Join(dir, "index"), inTree},
			{"a link in the git dir to a file in the work tree", filepath.Join(repo, ".git", "gitrun-index"), inTree},
			{"an index through a folder linked to the work tree", filepath.Join(dir, "tree"), repo},
		}
		for _, l := range links {
			if err := os.Symlink(l.to, l.link); err != nil {
				t.Logf("%s: no link made, so the row is not run: %v", l.what, err)
				continue
			}
			index := l.link
			if l.to == repo {
				index = filepath.Join(l.link, "idx")
			}
			rows = append(rows, row{l.what, index})
		}
		seen := &runs{}
		lg := newGit(t, gittest.GitPath(t), seen)
		for _, c := range rows {
			if got, err := lg.WriteTree(t.Context(), repo, c.index); !errors.Is(err, ErrValue) {
				t.Errorf("WriteTree, %s: %q, %v, want ErrValue", c.what, got, err)
			}
		}
		if slices.Contains(seen.verbs(), "write-tree") {
			t.Errorf("WriteTree of an index in the wrong place ran %q, want no write-tree", seen.verbs())
		}
	})

	t.Run("an unmerged index", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		base := strings.TrimSuffix(hostGit(t, repo, "rev-parse", "HEAD"), "\n")
		writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
		hostGit(t, repo, "commit", "-q", "-am", "theirs")
		theirs := strings.TrimSuffix(hostGit(t, repo, "rev-parse", "HEAD"), "\n")
		hostGit(t, repo, "reset", "-q", "--hard", base)
		writeFile(t, filepath.Join(repo, "a.txt"), "c\n", 0o600)
		hostGit(t, repo, "commit", "-q", "-am", "ours")
		hostGit(t, repo, "read-tree", "-m", base, "HEAD", theirs)
		got, err := g.WriteTree(t.Context(), repo, "")
		if f, ok := errors.AsType[*Failed](err); !ok || !strings.Contains(f.What, "unmerged") {
			t.Errorf("WriteTree of an unmerged index: %q, %v, want a *Failed that says unmerged", got, err)
		}
	})

	t.Run("a root below the top", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"d/a.txt": "a\n"}, nil)
		if got, err := g.WriteTree(t.Context(), filepath.Join(repo, "d"), ""); !isNotReady(err, BelowTop) {
			t.Errorf("WriteTree below the top: %q, %v, want a *NotReady, BelowTop", got, err)
		}
	})
}

// TestCommitTreeMakesACommitOfATree: CommitTree of HEAD's tree with no parent, and with HEAD its
// parent, answers commits of that tree, the parent HEAD or none, the message as given, whose
// author and committer are gitrun <gitrun@invalid> and which are unsigned, in a repository whose
// configuration names another author, committer and user, sets commit.gpgSign and a gpg.program,
// and whose core.hooksPath and .git/hooks hold hooks. A tree or parent naming nothing is a
// *Missing; one that starts with -, a message holding a NUL and one past 64 KiB are an ErrValue
// and start nothing. No answer leaves a mark.
//
// What it costs when this fails: a commit a hatch check makes carries a name the repository chose,
// runs the signing program it names, or a hook.
func TestCommitTreeMakesACommitOfATree(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})

	t.Run("no parent and one parent", func(t *testing.T) {
		t.Parallel()
		repo, prog, mark := planted(t)
		appendConfig(t, repo, identityConfig+fmt.Sprintf("[commit]\n\tgpgSign = true\n[gpg]\n\tprogram = %[1]s\n[gpg \"openpgp\"]\n\tprogram = %[1]s\n", slash(prog)))
		hooks := t.TempDir()
		plantConfig(t, repo, hooks)
		plantHooks(t, hooks, mark)
		plantHooks(t, filepath.Join(repo, ".git", "hooks"), mark)
		head := strings.TrimSuffix(hostGit(t, repo, "rev-parse", "HEAD"), "\n")
		tree := strings.TrimSuffix(hostGit(t, repo, "rev-parse", "HEAD^{tree}"), "\n")
		for _, c := range []struct{ what, parent, want string }{{"no parent", "", ""}, {"HEAD its parent", "HEAD", "parent " + head + "\n"}} {
			id, err := g.CommitTree(t.Context(), repo, "HEAD", c.parent, "a message\n\nits body\n")
			noMark(t, "CommitTree, "+c.what, mark, err)
			if err != nil {
				t.Errorf("CommitTree, %s: %v", c.what, err)
				continue
			}
			gitrunsOwn(t, repo, id)
			body := hostGit(t, repo, "cat-file", "commit", id)
			header, message, _ := strings.Cut(body, "\n\n")
			parents := ""
			for line := range strings.SplitSeq(header, "\n") {
				if strings.HasPrefix(line, "parent ") {
					parents += line + "\n"
				}
			}
			if !strings.HasPrefix(header, "tree "+tree+"\n") || parents != c.want || message != "a message\n\nits body\n" {
				t.Errorf("CommitTree, %s: the commit\n%s\nwant tree %s, %q and the message as given", c.what, body, tree, c.want)
			}
		}
	})

	t.Run("a tree or parent naming nothing", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		for _, c := range [][2]string{{"nosuch", ""}, {"HEAD", "nosuch"}} {
			id, err := g.CommitTree(t.Context(), repo, c[0], c[1], "m\n")
			if _, ok := errors.AsType[*Missing](err); !ok {
				t.Errorf("CommitTree of %q on %q: %q, %v, want a *Missing", c[0], c[1], id, err)
			}
		}
	})

	t.Run("a dash, a NUL or a message past 64 KiB", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		logPath, log := logged(t)
		none := &runs{}
		lg := newGit(t, logPath, none)
		for _, c := range []struct{ what, tree, parent, message string }{
			{"a tree of -x", "-x", "", "m\n"},
			{"a parent of -x", "HEAD", "-x", "m\n"},
			{"a message holding a NUL", "HEAD", "", "m\x00\n"},
			{"a message past 64 KiB", "HEAD", "", strings.Repeat("m", maxMessage+1)},
		} {
			if id, err := lg.CommitTree(t.Context(), repo, c.tree, c.parent, c.message); !errors.Is(err, ErrValue) {
				t.Errorf("CommitTree, %s: %q, %v, want ErrValue", c.what, id, err)
			}
		}
		startedNothing(t, "CommitTree handed a dash, a NUL or a message past 64 KiB", log, none)
	})
}

// tempIndex is a copy of repo's index in a folder of os.MkdirTemp's, removed after the test.
func tempIndex(t *testing.T, repo string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "gitrun-index-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	index := filepath.Join(dir, "index")
	copyFile(t, filepath.Join(repo, ".git", "index"), index)
	return index
}

// copyFile writes to's bytes as from's.
func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o600); err != nil {
		t.Fatal(err)
	}
}
