package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
)

// caseSensitive sets dir, a folder of a checked-out tree, case-sensitive with fsutil file
// setCaseSensitiveInfo, below a top that folds case: its files move aside, it is made again empty
// and set, as fsutil asks, and they move back.
func caseSensitive(t *testing.T, dir string) {
	t.Helper()
	aside := dir + ".aside"
	if err := os.Rename(dir, aside); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	fsutil := filepath.Join(os.Getenv("SystemRoot"), "System32", "fsutil.exe")
	c := proc.Cmd{Path: fsutil, Args: []string{"file", "setCaseSensitiveInfo", dir, "enable"}, Env: os.Environ(), Timeout: time.Minute, MaxOutput: maxStdout, Drain: drain}
	res, err := proc.Run(t.Context(), c)
	if err != nil || res.Code != 0 {
		t.Fatalf("fsutil file setCaseSensitiveInfo %s enable: %v, exit %d: %s%s", dir, err, res.Code, res.Stdout, res.Stderr)
	}
	entries, err := os.ReadDir(aside)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := os.Rename(filepath.Join(aside, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(aside); err != nil {
		t.Fatal(err)
	}
}

// TestWorktreeRemoveRefusesIgnoreCaseBelowAFolderRenamedByCaseAlone: under core.ignoreCase=true, a
// linked tree with Docs/d/a.txt tracked, Docs spelled docs on disk (one folder under the new
// spelling, which git's status does not list), d set case-sensitive below it, and an untracked
// docs/d/A.TXT, which git's status folds to Docs/d/a.txt and does not list, refuses a caller's
// worktree remove: a *NotReady, IgnoreCase, Found Docs/d/A.TXT, git's remove never runs and the
// file stays. The walk reads docs as its tracked spelling Docs and reaches d. Where fsutil leaves
// d folding case, A.TXT is a.txt, and the clean tree is removed. What it costs when this fails: a
// caller's remove deletes a file below a folder renamed by case alone, which is nowhere else.
func TestWorktreeRemoveRefusesIgnoreCaseBelowAFolderRenamedByCaseAlone(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"top.txt": "t\n", "Docs/d/a.txt": "a\n"}, nil)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	tree := addedTree(t, g, repo, "wt")
	hostGit(t, tree, "config", "core.ignoreCase", "true")
	renamedByCase(t, tree, "Docs", "docs")
	d := filepath.Join(tree, "docs", "d")
	caseSensitive(t, d)
	if _, err := os.Lstat(filepath.Join(d, "A.TXT")); err == nil {
		err := removeTree(t, g, repo, tree, verbRemove())
		removed(t, g, "worktree remove under core.ignoreCase=true where docs/d folds case", err, repo, tree)
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(d, "A.TXT"), "untracked\n", 0o600)
	if got := hostGit(t, tree, "status", "--porcelain", "--untracked-files=normal"); got != "" {
		t.Fatalf("git status in the tree printed %q, want nothing, so this proves nothing", got)
	}
	err := removeTree(t, g, repo, tree, verbRemove())
	if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != IgnoreCase || nr.Found != "Docs/d/A.TXT" {
		t.Errorf("worktree remove under core.ignoreCase=true with Docs spelled docs and an untracked docs/d/A.TXT: %v, want a *NotReady, IgnoreCase, Found Docs/d/A.TXT", err)
	}
	if slices.Contains(r.verbs(), "remove") {
		t.Errorf("worktree remove under core.ignoreCase=true, docs/d/A.TXT: git's remove ran: %q", r.verbs())
	}
	if _, serr := os.Stat(filepath.Join(d, "A.TXT")); serr != nil {
		t.Errorf("worktree remove under core.ignoreCase=true: docs/d/A.TXT is gone: %v", serr)
	}
}
