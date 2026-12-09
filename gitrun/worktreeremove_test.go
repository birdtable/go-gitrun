package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// verbRemove is a caller's Writes verb worktree remove -- <Path>, never forced.
func verbRemove() Verb {
	return Verb{Name: "remove", Args: append(words("worktree", "remove", "--"), Slot(Path())), Max: maxStdout, Writes: true}
}

// removeTree runs v, a caller's worktree remove, through g in repo on tree, with a hooks folder of
// its own.
func removeTree(t *testing.T, g *Git, repo, tree string, v Verb) error {
	t.Helper()
	_, err := g.Run(t.Context(), repo, v, Input{Hooks: value(t, Path(), t.TempDir())}, value(t, Path(), tree))
	return err
}

// refusedByGit fails the test unless err is git's own refusal, an *Exited whose stderr holds why,
// and tree is still there.
func refusedByGit(t *testing.T, what string, err error, why, tree string) {
	t.Helper()
	x, isExited := errors.AsType[*Exited](err)
	if !isExited || !strings.Contains(string(x.Stderr), why) {
		t.Errorf("%s: %v, want git's refusal, an *Exited saying %q", what, err, why)
	}
	if _, serr := os.Stat(tree); serr != nil {
		t.Errorf("%s: the tree is gone: %v", what, serr)
	}
}

// removed fails the test unless err is nil, tree is gone, its admin folder under repo's git dir is
// gone, and the repository lists the main work tree alone.
func removed(t *testing.T, g *Git, what string, err error, repo, tree string) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: %v, want the tree removed", what, err)
	}
	if _, serr := os.Stat(tree); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("%s: the tree is still there: %v", what, serr)
	}
	if _, serr := os.Stat(filepath.Join(repo, ".git", "worktrees", filepath.Base(tree))); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("%s: the tree's admin folder is still there: %v", what, serr)
	}
	if trees, err := g.Worktrees(t.Context(), repo); err != nil || len(trees) != 1 {
		t.Errorf("%s: Worktrees after = %+v, %v, want the main one alone", what, trees, err)
	}
}

// restat sets the time of the file at path to 2001, so git's clean check, which finds its stat
// changed and its size not, hashes it again, through the filter its attributes name.
func restat(t *testing.T, path string) {
	t.Helper()
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

// TestWorktreeRemoveRefusesATreeWithAModifiedFile: a caller's worktree remove of a linked tree
// whose tracked a.txt is changed is git's refusal, an *Exited, and the tree is still there.
//
// What it costs when this fails: a caller's remove deletes a change no commit holds.
func TestWorktreeRemoveRefusesATreeWithAModifiedFile(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := addedTree(t, g, repo, "wt")
	writeFile(t, filepath.Join(tree, "a.txt"), "changed\n", 0o600)
	err := removeTree(t, g, repo, tree, verbRemove())
	refusedByGit(t, "worktree remove of a modified tree", err, "contains modified or untracked files", tree)
}

// TestWorktreeRemoveRefusesATreeWithAnUntrackedFile: a caller's worktree remove of a linked tree
// with a new file no commit or index holds is git's refusal, an *Exited, and the tree is still
// there.
//
// What it costs when this fails: a caller's remove deletes a file that is nowhere else.
func TestWorktreeRemoveRefusesATreeWithAnUntrackedFile(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := addedTree(t, g, repo, "wt")
	writeFile(t, filepath.Join(tree, "new.txt"), "n\n", 0o600)
	err := removeTree(t, g, repo, tree, verbRemove())
	refusedByGit(t, "worktree remove of a tree with an untracked file", err, "contains modified or untracked files", tree)
}

// TestWorktreeRemoveRefusesALockedTree: a caller's worktree remove of a clean linked tree that
// worktree lock locked is git's refusal, an *Exited, and the tree is still there.
//
// What it costs when this fails: a caller's remove deletes a tree its owner locked.
func TestWorktreeRemoveRefusesALockedTree(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := addedTree(t, g, repo, "wt")
	hostGit(t, repo, "worktree", "lock", "--", tree)
	err := removeTree(t, g, repo, tree, verbRemove())
	refusedByGit(t, "worktree remove of a locked tree", err, "cannot remove a locked working tree", tree)
}

// TestWorktreeRemoveRefusesTheMainTree: a caller's worktree remove of the main work tree, as
// Worktrees answers its path, is git's refusal, an *Exited, and the tree is still there.
//
// What it costs when this fails: a caller's remove deletes the repository's own work tree.
func TestWorktreeRemoveRefusesTheMainTree(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	trees, err := g.Worktrees(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	err = removeTree(t, g, repo, trees[0].Path, verbRemove())
	refusedByGit(t, "worktree remove of the main tree", err, "is a main working tree", filepath.Join(trees[0].Path, "a.txt"))
}

// TestWorktreeRemoveRefusesAFolderThatIsNoTree: a caller's worktree remove of a folder that holds
// a file and is no work tree of the repository's is git's refusal, an *Exited, and the folder and
// its file are still there.
//
// What it costs when this fails: a caller's remove deletes a folder git never made.
func TestWorktreeRemoveRefusesAFolderThatIsNoTree(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "keep.txt"), "k\n", 0o600)
	err := removeTree(t, g, repo, folder, verbRemove())
	refusedByGit(t, "worktree remove of a folder that is no tree", err, "is not a working tree", filepath.Join(folder, "keep.txt"))
}

// TestWorktreeRemoveRemovesACleanTree: a caller's worktree remove of a clean linked tree is nil,
// and the tree, its admin folder and its entry in worktree list are gone.
//
// What it costs when this fails: a caller cannot remove a tree it is done with, or the admin
// folder stays and git lists a tree that is not there.
func TestWorktreeRemoveRemovesACleanTree(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := addedTree(t, g, repo, "wt")
	err := removeTree(t, g, repo, tree, verbRemove())
	removed(t, g, "worktree remove of a clean tree", err, repo, tree)
}

// TestWorktreeRemoveRemovesATreeWhoseOnlyExtraFileIsIgnored: a caller's worktree remove of a
// linked tree whose only file no commit holds is one info/exclude ignores is nil, and the tree,
// the ignored file with it, is gone: git's clean check does not count an ignored file.
//
// What it costs when this fails: the doc's word that ignored files go with the tree is wrong, and
// a caller that keeps a build output there loses it unwarned, or cannot remove a tree it may.
func TestWorktreeRemoveRemovesATreeWhoseOnlyExtraFileIsIgnored(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := addedTree(t, g, repo, "wt")
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "*.log\n", 0o600)
	writeFile(t, filepath.Join(tree, "build.log"), "b\n", 0o600)
	err := removeTree(t, g, repo, tree, verbRemove())
	removed(t, g, "worktree remove of a tree with an ignored file", err, repo, tree)
}

// TestWorktreeRemoveWithNoAccountReadsNoGlobalConfig: under WithHome, whose .gitconfig defines a
// clean filter that leaves a mark and exits 1, which the repository's info/attributes give every
// path, a caller's NoAccount worktree remove of a clean linked tree whose a.txt git's clean check
// hashes again is nil, removes the tree, and leaves no mark: the status git runs in the tree
// reads no global configuration either.
//
// What it costs when this fails: a caller that asks for no account's configuration runs the
// account's filter when it removes a tree.
func TestWorktreeRemoveWithNoAccountReadsNoGlobalConfig(t *testing.T) {
	t.Parallel()
	repo, _, mark := planted(t)
	home := t.TempDir()
	prog := markProgram(t, filepath.Dir(mark), mark, "filter.x.clean")
	writeFile(t, filepath.Join(home, ".gitconfig"), "[filter \"x\"]\n\tclean = "+slash(prog)+"\n", 0o600)
	g := newGit(t, gittest.GitPath(t), &runs{}, WithHome(home))
	tree := addedTree(t, g, repo, "wt")
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=x\n", 0o600)
	restat(t, filepath.Join(tree, "a.txt"))
	v := verbRemove()
	v.NoAccount = true
	err := removeTree(t, g, repo, tree, v)
	noMark(t, "a NoAccount worktree remove", mark, err)
	removed(t, g, "a NoAccount worktree remove", err, repo, tree)
}

// TestWorktreeRemoveRunsNoProgramItsTreesConfigWorktreeNames: with extensions.worktreeConfig on
// and the repository's info/attributes giving every path filter=x, a caller's worktree remove of a
// linked tree whose own config.worktree, which the read at the repository does not see, defines a
// clean filter that leaves a mark and exits 1, and whose a.txt git's clean check would hash again,
// is a *NotReady, FilterConfig, Found filter.x.clean, leaves no mark and the tree is still there;
// one whose config.worktree names a core.fsmonitor program that leaves a mark is nil, removes the
// tree and leaves no mark: the prefix's core.fsmonitor=false reaches the status git runs there.
//
// What it costs when this fails: a tree's own configuration runs a program of its choosing when a
// caller removes the tree.
func TestWorktreeRemoveRunsNoProgramItsTreesConfigWorktreeNames(t *testing.T) {
	t.Parallel()
	repo, _, mark := planted(t)
	hostGit(t, repo, "config", "extensions.worktreeConfig", "true")
	g := newGit(t, gittest.GitPath(t), &runs{})
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=x\n", 0o600)

	filtered := addedTree(t, g, repo, "filtered")
	hostGit(t, filtered, "config", "--worktree", "filter.x.clean", slash(markProgram(t, filepath.Dir(mark), mark, "filter.x.clean")))
	restat(t, filepath.Join(filtered, "a.txt"))
	err := removeTree(t, g, repo, filtered, verbRemove())
	noMark(t, "worktree remove under a config.worktree filter", mark, err)
	if nr, isNR := errors.AsType[*NotReady](err); !isNR || nr.Reason != FilterConfig || nr.Found != "filter.x.clean" {
		t.Errorf("worktree remove under a config.worktree filter: %v, want a *NotReady, FilterConfig, Found filter.x.clean", err)
	}
	if _, serr := os.Stat(filtered); serr != nil {
		t.Errorf("worktree remove under a config.worktree filter: the tree is gone: %v", serr)
	}

	monitorMark := filepath.Join(filepath.Dir(mark), "monitor-mark")
	monitored := addedTree(t, g, repo, "monitored")
	hostGit(t, monitored, "config", "--worktree", "core.fsmonitor", slash(markProgram(t, filepath.Dir(mark), monitorMark, "core.fsmonitor")))
	restat(t, filepath.Join(monitored, "a.txt"))
	err = removeTree(t, g, repo, monitored, verbRemove())
	noMark(t, "worktree remove under a config.worktree fsmonitor", monitorMark, err)
	if err != nil {
		t.Errorf("worktree remove under a config.worktree fsmonitor: %v, want the tree removed", err)
	}
	if _, serr := os.Stat(monitored); !errors.Is(serr, os.ErrNotExist) {
		t.Errorf("worktree remove under a config.worktree fsmonitor: the tree is still there: %v", serr)
	}
}

// TestWorktreeRemoveRefusesATreeHoldingASubmodule: a caller's worktree remove of a linked tree
// holding a populated submodule, whose own configuration defines a clean filter that leaves a mark
// and exits 1, whose attributes give every path filter=x, and whose file git's clean check would
// hash again, is git's refusal, an *Exited, before any status runs in the submodule: no mark, and
// the tree is still there. git 2.56.0's check_clean_worktree runs validate_no_submodules first.
//
// What it costs when this fails: a caller's remove runs a program a submodule's configuration
// names, or deletes a submodule's work with the tree.
func TestWorktreeRemoveRefusesATreeHoldingASubmodule(t *testing.T) {
	t.Parallel()
	sub := gittest.Repo(t, map[string]string{"s.txt": "s\n"}, nil)
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	hostGit(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", "--", sub, "sub")
	hostGit(t, repo, "commit", "-m", "sub")
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := addedTree(t, g, repo, "wt")
	hostGit(t, tree, "-c", "protocol.file.allow=always", "submodule", "update", "--init")

	inSub := filepath.Join(tree, "sub")
	mark := filepath.Join(t.TempDir(), "mark")
	hostGit(t, inSub, "config", "filter.x.clean", slash(markProgram(t, filepath.Dir(mark), mark, "filter.x.clean")))
	subGitDir := strings.TrimSpace(hostGit(t, inSub, "rev-parse", "--absolute-git-dir"))
	writeFile(t, filepath.Join(subGitDir, "info", "attributes"), "* filter=x\n", 0o600)
	restat(t, filepath.Join(inSub, "s.txt"))

	err := removeTree(t, g, repo, tree, verbRemove())
	noMark(t, "worktree remove of a tree holding a submodule", mark, err)
	refusedByGit(t, "worktree remove of a tree holding a submodule", err, "containing submodules", filepath.Join(inSub, "s.txt"))
}

// TestWorktreeRemoveRefusesAnUntrackedFileWhateverShowUntrackedFilesSays: with
// status.showUntrackedFiles=no in the repository's own configuration, in the tree's config.worktree
// under extensions.worktreeConfig, or in the account's .gitconfig under WithHome, a caller's worktree
// remove of a linked tree holding a file nothing tracks or ignores is git's refusal, an *Exited, and
// the tree is still there: the remove's -c status.showUntrackedFiles=normal reaches the status git's
// clean check runs, which passes no --untracked-files of its own.
//
// What it costs when this fails: a configuration in any of the three scopes lets a caller's remove
// delete a file that is nowhere else, with the tree.
func TestWorktreeRemoveRefusesAnUntrackedFileWhateverShowUntrackedFilesSays(t *testing.T) {
	t.Parallel()
	for _, scope := range []string{"local", "config.worktree", "home .gitconfig"} {
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		var opts []Option
		if scope == "home .gitconfig" {
			home := t.TempDir()
			writeFile(t, filepath.Join(home, ".gitconfig"), "[status]\n\tshowUntrackedFiles = no\n", 0o600)
			opts = append(opts, WithHome(home))
		}
		g := newGit(t, gittest.GitPath(t), &runs{}, opts...)
		tree := addedTree(t, g, repo, "wt")
		switch scope {
		case "local":
			hostGit(t, repo, "config", "status.showUntrackedFiles", "no")
		case "config.worktree":
			hostGit(t, repo, "config", "extensions.worktreeConfig", "true")
			hostGit(t, tree, "config", "--worktree", "status.showUntrackedFiles", "no")
		}
		writeFile(t, filepath.Join(tree, "new.txt"), "n\n", 0o600)
		err := removeTree(t, g, repo, tree, verbRemove())
		refusedByGit(t, "worktree remove under status.showUntrackedFiles=no in "+scope, err, "contains modified or untracked files", tree)
	}
}

// TestWorktreeRemoveRefusesAnEntryThatHidesAChange: a caller's worktree remove of a linked tree
// whose changed a.txt git's clean check would not see is a *NotReady, HiddenEntry, Found a.txt,
// git's remove never runs, and the tree stays: under core.ignoreStat=true when the tree was added,
// which marks every entry assume-unchanged; with a.txt marked assume-unchanged by hand; and with
// a.txt marked skip-worktree by hand, its file present. A sparse tree, whose skip-worktree entries'
// files are absent, is removed.
//
// What it costs when this fails: git's status skips each such file, so the remove answers nil and
// deletes the change with the tree, and no commit holds it.
func TestWorktreeRemoveRefusesAnEntryThatHidesAChange(t *testing.T) {
	t.Parallel()
	refused := func(t *testing.T, what string, set func(repo, tree string), before func(repo string)) {
		t.Helper()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"}, nil)
		if before != nil {
			before(repo)
		}
		r := &runs{}
		g := newGit(t, gittest.GitPath(t), r)
		tree := addedTree(t, g, repo, "wt")
		if set != nil {
			set(repo, tree)
		}
		writeFile(t, filepath.Join(tree, "a.txt"), "changed\n", 0o600)
		err := removeTree(t, g, repo, tree, verbRemove())
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != HiddenEntry || nr.Found != "a.txt" {
			t.Errorf("worktree remove %s: %v, want a *NotReady, HiddenEntry, Found a.txt", what, err)
		}
		if slices.Contains(r.verbs(), "remove") {
			t.Errorf("worktree remove %s: git's remove ran: %q", what, r.verbs())
		}
		if _, serr := os.Stat(filepath.Join(tree, "a.txt")); serr != nil {
			t.Errorf("worktree remove %s: the tree is gone: %v", what, serr)
		}
	}
	t.Run("core.ignoreStat=true at the add", func(t *testing.T) {
		t.Parallel()
		refused(t, "under core.ignoreStat=true at the add", nil, func(repo string) { hostGit(t, repo, "config", "core.ignoreStat", "true") })
	})
	t.Run("assume-unchanged by hand", func(t *testing.T) {
		t.Parallel()
		refused(t, "with a.txt assume-unchanged", func(_, tree string) { hostGit(t, tree, "update-index", "--assume-unchanged", "a.txt") }, nil)
	})
	t.Run("skip-worktree by hand, the file present", func(t *testing.T) {
		t.Parallel()
		refused(t, "with a.txt skip-worktree and present", func(_, tree string) { hostGit(t, tree, "update-index", "--skip-worktree", "a.txt") }, nil)
	})
	t.Run("a sparse tree, its skip-worktree files absent", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "keep/k.txt": "k\n", "gone/g.txt": "g\n"}, nil)
		g := newGit(t, gittest.GitPath(t), &runs{})
		tree := addedTree(t, g, repo, "wt")
		hostGit(t, tree, "sparse-checkout", "set", "keep")
		if _, err := os.Stat(filepath.Join(tree, "gone", "g.txt")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("sparse-checkout left gone/g.txt: %v", err)
		}
		if got := hostGit(t, tree, "ls-files", "-v", "--", "gone/g.txt"); got != "S gone/g.txt\n" {
			t.Fatalf("ls-files -v of gone/g.txt: %q, want it skip-worktree, so this proves nothing", got)
		}
		err := removeTree(t, g, repo, tree, verbRemove())
		removed(t, g, "worktree remove of a sparse tree", err, repo, tree)
	})
}

// TestWorktreeRemoveRefusesAFileTheUntrackedCacheWouldHide: under core.untrackedCache=true and
// core.trustctime=false, after one plain status in a linked tree writes the untracked cache into
// its index, a file d/n.txt that took the place of the ignored d/x.log, d's time set back to what
// the cache holds, is one a plain status there does not list; a caller's worktree remove of that
// tree is git's refusal, an *Exited, and the tree and d/n.txt are still there: the remove's -c
// core.untrackedCache=false has git's clean check read d.
//
// What it costs when this fails: the clean check answers d from the cache, lists nothing, and the
// remove deletes a file no commit holds.
func TestWorktreeRemoveRefusesAFileTheUntrackedCacheWouldHide(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "d/k.txt": "k\n"}, nil)
	appendConfig(t, repo, "[core]\n\tuntrackedCache = true\n\ttrustctime = false\n")
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "*.log\n", 0o600)
	g := newGit(t, gittest.GitPath(t), &runs{})
	tree := addedTree(t, g, repo, "wt")
	d := filepath.Join(tree, "d")
	writeFile(t, filepath.Join(d, "x.log"), "x\n", 0o600)
	restat(t, d)
	if got := hostGit(t, tree, "status", "--porcelain"); got != "" {
		t.Fatalf("the first status in the tree: %q, want none", got)
	}
	if err := os.Remove(filepath.Join(d, "x.log")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(d, "n.txt"), "n\n", 0o600)
	restat(t, d)
	if got := hostGit(t, tree, "--no-optional-locks", "status", "--porcelain"); got != "" {
		t.Fatalf("a plain status after the swap lists %q: the cache hides no file here, so this proves nothing", got)
	}
	err := removeTree(t, g, repo, tree, verbRemove())
	refusedByGit(t, "worktree remove of a file the untracked cache would hide", err, "contains modified or untracked files", tree)
	if _, serr := os.Stat(filepath.Join(d, "n.txt")); serr != nil {
		t.Errorf("worktree remove of a file the untracked cache would hide: d/n.txt is gone: %v", serr)
	}
}

// keepsCase is whether the file system at dir keeps case apart: a file written there under a
// lower-case name is not found under its upper-case one. The test reads it itself, apart from
// gitrun's own check, so the check's answer is held against the file system's.
func keepsCase(t *testing.T, dir string) bool {
	t.Helper()
	writeFile(t, filepath.Join(dir, "case-probe"), "p\n", 0o600)
	_, err := os.Lstat(filepath.Join(dir, "CASE-PROBE"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err != nil
}

// TestWorktreeRemoveRefusesIgnoreCaseWhereTheFileSystemKeepsCase: a caller's worktree remove of a
// linked tree whose configuration sets core.ignoreCase=true, on a file system that keeps case
// apart (Linux's), with a.txt tracked and an untracked A.TXT beside it, which git's status there
// takes as a.txt and does not list, is a *NotReady, IgnoreCase, Found A.TXT; git's remove never
// runs, and A.TXT stays. On a file system that folds case (macOS's and Windows' default), where the key is the one
// git sets itself, a caller's remove of the clean tree under it removes the tree, as before.
//
// What it costs when this fails: a repository made on macOS or Windows and copied to Linux carries
// core.ignoreCase=true, and a caller's remove deletes a file no commit holds; or, on macOS, every
// caller's remove is refused.
func TestWorktreeRemoveRefusesIgnoreCaseWhereTheFileSystemKeepsCase(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	tree := addedTree(t, g, repo, "wt")
	hostGit(t, tree, "config", "core.ignoreCase", "true")
	if !keepsCase(t, t.TempDir()) {
		err := removeTree(t, g, repo, tree, verbRemove())
		removed(t, g, "worktree remove under core.ignoreCase=true on a file system that folds case", err, repo, tree)
		return
	}
	writeFile(t, filepath.Join(tree, "A.TXT"), "untracked\n", 0o600)
	if got := hostGit(t, tree, "status", "--porcelain", "--untracked-files=normal"); got != "" {
		t.Fatalf("git status in the tree printed %q, want nothing, so this proves nothing", got)
	}
	err := removeTree(t, g, repo, tree, verbRemove())
	if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != IgnoreCase || nr.Found != "A.TXT" {
		t.Errorf("worktree remove under core.ignoreCase=true with an untracked A.TXT beside a.txt: %v, want a *NotReady, IgnoreCase, Found A.TXT", err)
	}
	if slices.Contains(r.verbs(), "remove") {
		t.Errorf("worktree remove under core.ignoreCase=true: git's remove ran: %q", r.verbs())
	}
	if _, serr := os.Stat(filepath.Join(tree, "A.TXT")); serr != nil {
		t.Errorf("worktree remove under core.ignoreCase=true: A.TXT is gone: %v", serr)
	}
}

// TestWorktreeRemoveRefusesIgnoreCaseInAFolderBelowTheTop: under core.ignoreCase=true, a folder
// below the tree's top that keeps case apart, with d/a.txt tracked and an untracked d/A.TXT beside
// it, which git's status takes as d/a.txt and does not list, refuses a caller's worktree remove:
// a *NotReady, IgnoreCase, Found d/A.TXT; git's remove never runs, and d/A.TXT stays. On Windows d
// is set case-sensitive (fsutil file setCaseSensitiveInfo) below a top that folds case; on Linux
// every folder keeps case apart; where d folds case (macOS), it cannot hold both names, and the
// clean tree under the key is removed.
//
// What it costs when this fails: on Windows, a check of the top folder alone finds it folds case
// and passes a tree whose case-sensitive folder holds a file no commit holds, and the remove
// deletes it.
func TestWorktreeRemoveRefusesIgnoreCaseInAFolderBelowTheTop(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"top.txt": "t\n", "d/a.txt": "a\n"}, nil)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	tree := addedTree(t, g, repo, "wt")
	hostGit(t, tree, "config", "core.ignoreCase", "true")
	d := filepath.Join(tree, "d")
	caseSensitive(t, d)
	if _, err := os.Lstat(filepath.Join(d, "A.TXT")); err == nil {
		err := removeTree(t, g, repo, tree, verbRemove())
		removed(t, g, "worktree remove under core.ignoreCase=true where d folds case", err, repo, tree)
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(d, "A.TXT"), "untracked\n", 0o600)
	if got := hostGit(t, tree, "status", "--porcelain", "--untracked-files=normal"); got != "" {
		t.Fatalf("git status in the tree printed %q, want nothing, so this proves nothing", got)
	}
	err := removeTree(t, g, repo, tree, verbRemove())
	if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != IgnoreCase || nr.Found != "d/A.TXT" {
		t.Errorf("worktree remove under core.ignoreCase=true with an untracked d/A.TXT beside d/a.txt: %v, want a *NotReady, IgnoreCase, Found d/A.TXT", err)
	}
	if slices.Contains(r.verbs(), "remove") {
		t.Errorf("worktree remove under core.ignoreCase=true, d/A.TXT: git's remove ran: %q", r.verbs())
	}
	if _, serr := os.Stat(filepath.Join(d, "A.TXT")); serr != nil {
		t.Errorf("worktree remove under core.ignoreCase=true: d/A.TXT is gone: %v", serr)
	}
}
