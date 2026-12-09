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
	"github.com/birdtable/go-testkit/fake"
)

// untracked is Untracked of root through a Git at the host's git, failing the test on an error.
func untracked(t *testing.T, root string) []string {
	t.Helper()
	got, err := newGit(t, gittest.GitPath(t), &runs{}).Untracked(t.Context(), root)
	if err != nil {
		t.Fatalf("Untracked(%s): %v", root, err)
	}
	return got
}

// TestUntrackedLeavesOutAnIgnoredFile: a file that the work tree's .gitignore or the repository's
// info/exclude ignores is not listed; the .gitignore itself, untracked, and a file neither
// ignores are, in git's order.
//
// What it costs when this fails: a caller that adds each untracked path stages build output and
// secrets that the repository's ignore rules keep out.
func TestUntrackedLeavesOutAnIgnoredFile(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	writeFile(t, filepath.Join(repo, ".gitignore"), "*.log\n", 0o600)
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "x.tmp\n", 0o600)
	for _, name := range []string{"a.log", "x.tmp", "keep.txt"} {
		writeFile(t, filepath.Join(repo, name), "u\n", 0o600)
	}
	if got, want := untracked(t, repo), []string{".gitignore", "keep.txt"}; !slices.Equal(got, want) {
		t.Errorf("Untracked beside a.log and x.tmp ignored: %q, want %q", got, want)
	}
}

// TestUntrackedListsAFileInANewFolder: each file in an untracked folder, and in a folder within
// it, is listed by its own path, not the folder's; from root, a folder of the work tree, the paths
// are relative to root and nothing outside it is listed.
//
// What it costs when this fails: a caller reads "new/" as one path and stages, or reports, a
// folder where git would add each file, or reads paths relative to the top for paths relative to
// the folder it named.
func TestUntrackedListsAFileInANewFolder(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	for _, name := range []string{"new/deep/f.txt", "new/g.txt", "top.txt"} {
		writeFile(t, filepath.Join(repo, filepath.FromSlash(name)), "u\n", 0o600)
	}
	if got, want := untracked(t, repo), []string{"new/deep/f.txt", "new/g.txt", "top.txt"}; !slices.Equal(got, want) {
		t.Errorf("Untracked of a new folder: %q, want %q", got, want)
	}
	if got, want := untracked(t, filepath.Join(repo, "new")), []string{"deep/f.txt", "g.txt"}; !slices.Equal(got, want) {
		t.Errorf("Untracked from new/: %q, want %q", got, want)
	}
}

// TestUntrackedGivesANameWithANewlineOrASpaceWhole: names with a space, a tab, a double quote, a
// backslash and a letter past ASCII come back as they are on disk, unquoted, and, where the
// system allows one in a name (not on Windows), so does a name with a newline in it.
//
// What it costs when this fails: a caller reads "\"c\\nd.txt\"" for c<newline>d.txt, or cuts a
// name at its newline into two paths, and adds a file that is not there or misses one that is.
func TestUntrackedGivesANameWithANewlineOrASpaceWhole(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	names := untrackedNames()
	for _, name := range names {
		writeFile(t, filepath.Join(repo, name), "u\n", 0o600)
	}
	got, want := untracked(t, repo), slices.Sorted(slices.Values(names))
	if !slices.Equal(got, want) {
		t.Errorf("Untracked of names git quotes: %q, want %q", got, want)
	}
}

// TestUntrackedOfACleanTreeIsAnEmptyList: a work tree with no untracked file is a list of length
// 0 that is not nil, and no error.
//
// What it costs when this fails: a caller that tells "none" from "not read" by nil reads a clean
// tree as one it never listed.
func TestUntrackedOfACleanTreeIsAnEmptyList(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	if got := untracked(t, repo); got == nil || len(got) != 0 {
		t.Errorf("Untracked of a clean tree: %#v, want an empty list, not nil", got)
	}
}

// TestUntrackedPastTheBandIsNoShortList: a listing that runs past 4 MiB is a *Failed matching
// ErrPastCap, with no list; one past 64 KiB but within 4 MiB is listed whole. Output git does not
// print, an entry not ended by NUL or an empty entry, is a *Failed with no list.
//
// What it costs when this fails: a caller reads the first 4 MiB of a tree's untracked files as
// all of them, or a large but real listing is turned away at stdout's 64 KiB.
func TestUntrackedPastTheBandIsNoShortList(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	ready := []fake.Step{fake.When("* version", fake.Out(gitVersion)), fake.When("* config -z --get-regexp *", noKey()...), fake.When("* rev-parse --is-inside-work-tree --show-prefix", fake.Out("true\n\n")), fake.When("* rev-parse --show-toplevel", fake.Out(filepath.ToSlash(root)+"\n")), fake.When("* rev-parse --absolute-git-dir", fake.Out(filepath.ToSlash(filepath.Join(root, ".git"))+"\n"))}
	ls := "* ls-files --others --exclude-standard -z"
	g := newGit(t, standIn(t, append(ready, fake.When(ls, fake.Flood("u.txt\x00")))...), &runs{})
	got, err := g.Untracked(t.Context(), root)
	if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, ErrPastCap) || got != nil {
		t.Errorf("Untracked past the cap: %d paths, %v, want a *Failed matching ErrPastCap and none", len(got), err)
	}
	n := maxStdout/len("u.txt\x00") + 1
	g = newGit(t, standIn(t, append(ready, fake.When(ls, fake.Out(strings.Repeat("u.txt\x00", n))))...), &runs{})
	if got, err := g.Untracked(t.Context(), root); err != nil || len(got) != n {
		t.Errorf("Untracked of %d paths past 64 KiB: %d, %v, want each", n, len(got), err)
	}
	for name, out := range map[string]string{"an entry with no NUL": "a.txt\x00b.txt", "an empty entry": "a.txt\x00\x00"} {
		g = newGit(t, standIn(t, append(ready, fake.When(ls, fake.Out(out)))...), &runs{})
		got, err := g.Untracked(t.Context(), root)
		if _, ok := errors.AsType[*Failed](err); !ok || got != nil {
			t.Errorf("Untracked of %s: %q, %v, want a *Failed and no list", name, got, err)
		}
	}
	g = newGit(t, standIn(t, append(ready, fake.When(ls, fake.Out("u.txt\x00"), fake.Err("warning: one\nwarning: two\n")))...), &runs{})
	got, err = g.Untracked(t.Context(), root)
	if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, errSpoke) || !strings.Contains(err.Error(), `"warning: one"`) || strings.Contains(err.Error(), "two") || got != nil {
		t.Errorf("Untracked of an exit 0 with two lines on stderr: %q, %v, want a *Failed matching errSpoke naming the first line alone, and no list", got, err)
	}
}

// TestUntrackedOutsideTheWorkTreeIsNotReady: in a repository whose local core.worktree names
// another folder, which holds a file, Untracked of the repository's folder is a *NotReady,
// OutsideWorkTree, and no list, as is Untracked when core.worktree names a folder below root,
// and of the repository's .git folder. (A root below the top still lists, relative to root:
// TestUntrackedListsAFileInANewFolder.)
//
// What it costs when this fails: a caller asks for the untracked files of the folder it holds and
// is answered, with nil, another folder's files, or an empty list for a tree that has untracked
// files, and reads the tree as clean.
func TestUntrackedOutsideTheWorkTreeIsNotReady(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})
	outside := func(what, root string) {
		t.Helper()
		got, err := g.Untracked(t.Context(), root)
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != OutsideWorkTree || got != nil {
			t.Errorf("Untracked %s: %q, %v, want a *NotReady, OutsideWorkTree, and no list", what, got, err)
		}
	}
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	writeFile(t, filepath.Join(repo, "mine.txt"), "m\n", 0o600)
	other := t.TempDir()
	writeFile(t, filepath.Join(other, "theirs.txt"), "o\n", 0o600)
	hostGit(t, repo, "config", "core.worktree", other)
	outside("under a core.worktree naming another folder", repo)
	writeFile(t, filepath.Join(repo, "sub", "keep"), "", 0o600)
	hostGit(t, repo, "config", "core.worktree", filepath.Join(repo, "sub"))
	outside("under a core.worktree naming a folder below root", repo)
	hostGit(t, repo, "config", "--unset", "core.worktree")
	outside("of the .git folder", filepath.Join(repo, ".git"))
}

// TestUntrackedListsANestedRepositoryAsOneEntry: an untracked folder that holds a repository of
// its own is one entry, its path and a slash, and no file within it is listed.
//
// What it costs when this fails: a caller lists, and adds, another repository's files as this
// one's, or reads "sub/" as a file named sub.
func TestUntrackedListsANestedRepositoryAsOneEntry(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	sub := filepath.Join(repo, "sub")
	writeFile(t, filepath.Join(sub, "x.txt"), "x\n", 0o600)
	hostGit(t, sub, "init", "-q")
	writeFile(t, filepath.Join(repo, "z.txt"), "z\n", 0o600)
	if got, want := untracked(t, repo), []string{"sub/", "z.txt"}; !slices.Equal(got, want) {
		t.Errorf("Untracked beside a nested repository: %q, want %q", got, want)
	}
}

// TestUntrackedRunsNoFilterTheRepositoryDefines: in a repository whose local configuration sets
// filter.x.clean and filter.x.process to a program that leaves a mark and exits 1, and whose
// .gitattributes gives the untracked file filter=x, Untracked lists the file and answers nil, and
// the program leaves no mark: ls-files --others reads no file's content, so a filter is no refusal
// of Untracked's, as it is of Status's.
//
// What it costs when this fails: Untracked refuses every repository that names a filter, LFS's
// among them, though it runs none; or its read runs the repository's program on the caller's
// account.
func TestUntrackedRunsNoFilterTheRepositoryDefines(t *testing.T) {
	t.Parallel()
	repo, prog, mark := attributed(t, "u.txt filter=x\n")
	appendConfig(t, repo, fmt.Sprintf("[filter \"x\"]\n\tclean = %[1]s\n\tprocess = %[1]s\n", slash(prog)))
	writeFile(t, filepath.Join(repo, "u.txt"), "u\n", 0o600)
	got, err := newGit(t, gittest.GitPath(t), &runs{}).Untracked(t.Context(), repo)
	noMark(t, "Untracked under a planted clean and process filter", mark, err)
	if err != nil || !slices.Equal(got, []string{"u.txt"}) {
		t.Errorf("Untracked under a planted filter: %q, %v, want [u.txt] and nil", got, err)
	}
}

// TestUntrackedRunsNoFsmonitorAndPinsTheUntrackedCacheOff: in a repository whose local
// configuration sets core.fsmonitor to a program that leaves a mark and exits 1, Untracked lists
// the untracked file and the program leaves no mark; its run gives git core.fsmonitor=false and
// core.untrackedCache=false, so neither the repository's monitor nor its cache of untracked
// folders, which the monitor keeps, takes part.
//
// What it costs when this fails: Untracked runs the repository's program on the caller's account
// at its first read of the index, or answers from a cache the repository wrote.
func TestUntrackedRunsNoFsmonitorAndPinsTheUntrackedCacheOff(t *testing.T) {
	t.Parallel()
	repo, prog, mark := planted(t)
	appendConfig(t, repo, fmt.Sprintf("[core]\n\tfsmonitor = %s\n\tuntrackedCache = true\n", slash(prog)))
	writeFile(t, filepath.Join(repo, "u.txt"), "u\n", 0o600)
	r := &runs{}
	got, err := newGit(t, gittest.GitPath(t), r).Untracked(t.Context(), repo)
	noMark(t, "Untracked under a planted core.fsmonitor", mark, err)
	if err != nil || !slices.Equal(got, []string{"u.txt"}) {
		t.Errorf("Untracked under a planted fsmonitor: %q, %v, want [u.txt] and nil", got, err)
	}
	var argv []string
	for _, x := range r.list() {
		if x.Verb == "untracked" {
			argv = x.Argv
		}
	}
	for _, pin := range []string{"core.fsmonitor=false", "core.untrackedCache=false"} {
		if i := slices.Index(argv, pin); i < 1 || argv[i-1] != "-c" {
			t.Errorf("the untracked run's argv %q holds no -c %s", argv, pin)
		}
	}
}
