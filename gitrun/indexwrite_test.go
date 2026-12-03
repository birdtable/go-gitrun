package gitrun

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestAnIndexWriteRefusesAFilterTheRepositoryDefines: every verb that writes an index (a caller's
// update-index, read-tree, write-tree, merge and worktree add, and WriteTree, Snapshot and
// WorkDiffers) is a *NotReady, FilterConfig, whose Found is the key, when the repository's own
// configuration defines a clean, smudge or process filter, and the verb never starts. The filter
// is a program that leaves a mark, every path's attribute names it, and a.txt's index entry is
// racily clean: the index file's mtime is set to a.txt's, so a git that writes the index reads
// a.txt again through the filter. The mark is never left and the index is unchanged.
//
// What it costs when this fails: a caller sets an index for chosen paths in a repository whose
// configuration names a filter, and the index write runs that program on the caller's account,
// when the timing makes an entry racily clean.
func TestAnIndexWriteRefusesAFilterTheRepositoryDefines(t *testing.T) {
	t.Parallel()
	hooks := func(t *testing.T) Input {
		t.Helper()
		return Input{Hooks: value(t, Path(), t.TempDir())}
	}
	run := func(v Verb, in func(*testing.T, string) Input, vals ...func(*testing.T) Value) func(*testing.T, *Git, string) error {
		return func(t *testing.T, g *Git, repo string) error {
			t.Helper()
			var vs []Value
			for _, f := range vals {
				vs = append(vs, f(t))
			}
			_, err := g.Run(t.Context(), repo, v, in(t, repo), vs...)
			return err
		}
	}
	plain := func(t *testing.T, _ string) Input {
		t.Helper()
		return hooks(t)
	}
	info := func(t *testing.T, repo string) Input {
		t.Helper()
		in := hooks(t)
		blob := strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD:a.txt"))
		in.Stdin = []byte("100644 " + blob + " 0\tb.txt\n")
		return in
	}
	head := func(t *testing.T) Value {
		t.Helper()
		return value(t, Rev(), "HEAD")
	}
	folder := func(t *testing.T) Value {
		t.Helper()
		return value(t, Path(), filepath.Join(t.TempDir(), "w"))
	}
	for _, c := range []struct {
		name, key, verb string
		do              func(*testing.T, *Git, string) error
	}{
		{"update-index --index-info, a process filter", "process", "update-index",
			run(Verb{Name: "update-index", Args: words("update-index", "--index-info"), Max: maxStdout, Stdin: true, Writes: true}, info)},
		{"update-index --index-info, a clean filter", "clean", "update-index",
			run(Verb{Name: "update-index", Args: words("update-index", "--index-info"), Max: maxStdout, Stdin: true, Writes: true}, info)},
		{"update-index --index-info, a smudge filter", "smudge", "update-index",
			run(Verb{Name: "update-index", Args: words("update-index", "--index-info"), Max: maxStdout, Stdin: true, Writes: true}, info)},
		{"read-tree", "process", "read-tree",
			run(Verb{Name: "read-tree", Args: append(words("read-tree"), Slot(Rev())), Max: maxStdout, Writes: true}, plain, head)},
		{"write-tree", "process", "write-tree",
			run(Verb{Name: "write-tree", Args: words("write-tree"), Max: maxStdout, Writes: true}, plain)},
		{"merge --ff-only", "process", "merge",
			run(Verb{Name: "merge", Args: append(words("merge", "--ff-only"), Slot(Rev())), Max: maxStdout, Writes: true}, plain, head)},
		{"worktree add", "process", "worktree",
			run(Verb{Name: "worktree", Args: append(append(words("worktree", "add", "--detach", "--"), Slot(Path())), Word("HEAD")), Max: maxStdout, Writes: true}, plain, folder)},
		{"WriteTree", "process", "write-tree", func(t *testing.T, g *Git, repo string) error {
			t.Helper()
			_, err := g.WriteTree(t.Context(), repo, "")
			return err
		}},
		{"Snapshot, a smudge filter", "smudge", "stash", func(t *testing.T, g *Git, repo string) error {
			t.Helper()
			_, err := g.Snapshot(t.Context(), repo)
			return err
		}},
		{"WorkDiffers, a smudge filter", "smudge", "diff", func(t *testing.T, g *Git, repo string) error {
			t.Helper()
			_, err := g.WorkDiffers(t.Context(), repo, "HEAD", []string{"a.txt"})
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo, prog, mark := planted(t)
			key := "filter.x." + c.key
			writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=x\n", 0o600)
			appendConfig(t, repo, "[filter \"x\"]\n\t"+c.key+" = "+slash(prog)+"\n")
			index := racy(t, repo, "a.txt")
			r := &runs{}
			err := c.do(t, newGit(t, gittest.GitPath(t), r), repo)
			noMark(t, c.name, mark, err)
			if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != FilterConfig || nr.Found != key {
				t.Errorf("%s: %v, want a *NotReady, FilterConfig, whose Found is %s", c.name, err, key)
			}
			if slices.ContainsFunc(r.list(), func(x Ran) bool { return slices.Contains(x.Argv, c.verb) }) {
				t.Errorf("%s: git %s ran after the filter was found: %q", c.name, c.verb, r.verbs())
			}
			if now, err := os.ReadFile(filepath.Join(repo, ".git", "index")); err != nil || !bytes.Equal(now, index) {
				t.Errorf("%s: the index changed (%v)", c.name, err)
			}
		})
	}
}

// TestWorktreeAddRefusesAnIncludeTheRepositoryDefines: a caller's worktree add is a *NotReady,
// FilterConfig, whose Found is the include's key, where the repository's own configuration holds
// an includeIf whose condition holds only for the new work tree (gitdir:worktrees/, or onbranch:
// of the branch it checks out), and the file it names defines a smudge filter every path's
// attribute names. The read before the verb runs in the repository's own git dir and on its
// branch, where the condition does not hold, so the filter is not in what it reads; worktree add's
// checkout runs under the new work tree's git dir and branch, where it is. The mark is never left
// and no work tree is made.
//
// What it costs when this fails: a caller adds a work tree to a repository whose configuration
// names a filter behind such an include, and the checkout runs that program on the caller's
// account.
func TestWorktreeAddRefusesAnIncludeTheRepositoryDefines(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, condition, commit string }{
		{"includeIf gitdir:worktrees/", "gitdir:worktrees/", "HEAD"},
		{"includeIf onbranch:", "onbranch:side", "side"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo, prog, mark := planted(t)
			hostGit(t, repo, "branch", "side")
			writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=x\n", 0o600)
			writeFile(t, filepath.Join(repo, ".git", "f.cfg"), "[filter \"x\"]\n\tsmudge = "+slash(prog)+"\n", 0o600)
			appendConfig(t, repo, "[includeIf \""+c.condition+"\"]\n\tpath = f.cfg\n")
			at := filepath.Join(t.TempDir(), "w")
			v := Verb{Name: "worktree", Args: append(append(words("worktree", "add", "--"), Slot(Path())), Word(c.commit)), Max: maxStdout, Writes: true}
			in := Input{Hooks: value(t, Path(), t.TempDir())}
			_, err := newGit(t, gittest.GitPath(t), &runs{}).Run(t.Context(), repo, v, in, value(t, Path(), at))
			noMark(t, c.name, mark, err)
			key := "includeif." + c.condition + ".path"
			if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != FilterConfig || nr.Found != key {
				t.Errorf("%s: %v, want a *NotReady, FilterConfig, whose Found is %s", c.name, err, key)
			}
			if _, err := os.Lstat(at); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s: worktree add made %s (%v)", c.name, at, err)
			}
		})
	}
}

// racy makes path's index entry in repo racily clean, the index file's mtime set to the file's own
// to the second, and answers the index's bytes.
func racy(t *testing.T, repo, path string) []byte {
	t.Helper()
	fi, err := os.Lstat(filepath.Join(repo, path))
	if err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(repo, ".git", "index")
	at := fi.ModTime().Truncate(time.Second)
	if err := os.Chtimes(index, at, at); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
