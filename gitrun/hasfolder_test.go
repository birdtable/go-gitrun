package gitrun

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// hasFolderVerbs is the verbs HasFolder ran on r for folders at rev, and its answer.
func hasFolderVerbs(t *testing.T, r *repo, rev string, folders ...string) ([]Ran, map[string]bool) {
	t.Helper()
	before := len(r.ran.list())
	has, err := r.g.HasFolder(t.Context(), r.dir, rev, folders...)
	if err != nil {
		t.Fatalf("HasFolder(%q, %q): %v", rev, folders, err)
	}
	return r.ran.list()[before:], has
}

// TestHasFolderAnswersATreeOf10000FilesInOneRunWithNoListing: in a commit of 10,000 files, HasFolder
// answers a top-level folder that is there, one that is not, and a nested folder of the same name
// as the absent one, which is not taken for it, in one run of cat-file --batch-check, with no -r,
// no ls-tree and no folder on its argv; a second call on the same Git runs that one verb alone, as
// the promisor read is kept. Planted failure: the promisor read's answer of none not kept.
func TestHasFolderAnswersATreeOf10000FilesInOneRunWithNoListing(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	// one blob at every path, written by one update-index, so the fixture is three runs of git
	// and not one per file: the count is of entries, which need not differ
	blob := r.blob("x\n")
	paths := []string{"hooks/pre-commit", "nested/.githooks/pre-push"}
	for i := range 10000 {
		paths = append(paths, fmt.Sprintf("src/%02d/f%d.txt", i%100, i))
	}
	var info strings.Builder
	for _, p := range paths {
		fmt.Fprintf(&info, "100644 %s\t%s\n", blob, p)
	}
	index := filepath.Join(t.TempDir(), "index")
	r.git(info.String(), index, "update-index", "--add", "--index-info")
	tree := r.git("", index, "write-tree")
	if n := strings.Count(r.git("", "", "ls-tree", "-r", "--name-only", tree), "\n") + 1; n != len(paths) {
		t.Fatalf("the tree holds %d files, want %d", n, len(paths))
	}
	commit := r.commit(tree, "big\n")
	folders := []string{"hooks", ".githooks", "nested/.githooks", "src", "src/07"}
	want := map[string]bool{"hooks": true, ".githooks": false, "nested/.githooks": true, "src": true, "src/07": true}
	for _, pass := range []string{"first", "second"} {
		ran, has := hasFolderVerbs(t, r, commit, folders...)
		if !maps.Equal(has, want) {
			t.Errorf("%s call: HasFolder answered %v, want %v", pass, has, want)
		}
		var verbs []string
		for _, x := range ran {
			verbs = append(verbs, x.Verb)
			if slices.Contains(x.Argv, "-r") || slices.Contains(x.Argv, "ls-tree") || slices.ContainsFunc(x.Argv, func(a string) bool { return strings.Contains(a, "hooks") }) {
				t.Errorf("%s call: %s ran %q, want no -r, no ls-tree and no folder on argv", pass, x.Verb, x.Argv)
			}
		}
		if n := strings.Count(" "+strings.Join(verbs, " ")+" ", " object-types "); n != 1 {
			t.Errorf("%s call: ran %q, want object-types once", pass, verbs)
		}
		if pass == "second" && !slices.Equal(verbs, []string{"object-types"}) {
			t.Errorf("second call: ran %q, want object-types alone", verbs)
		}
	}
}

// TestHasFolderIsFalseForABlobALinkASubmoduleAndNoEntry: a regular file, a link to a folder, a
// submodule and a name the tree lacks are each false, a folder whose name holds a space or ends as
// describe's output does (-g and a commit's short name) is true, and an absent one of that form
// false. Planted failure: the line written with no slash after the folder, so a blob reads "blob".
func TestHasFolderIsFalseForABlobALinkASubmoduleAndNoEntry(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	first := r.commit(r.files(map[string]string{"a.txt": "a\n"}), "first\n")
	described := "x-g" + first[:7]
	tree := r.tree(map[string]entry{
		"hooks/f":            file("f\n"),
		"blob":               file("b\n"),
		"link":               link("hooks"),
		"sub":                submodule(first),
		"sp ace/f":           file("s\n"),
		described + "/f":     file("d\n"),
		"deep/er/folder/f":   file("e\n"),
		"deep/er/folder.txt": file("t\n"),
	})
	commit := r.commit(tree, "second\n", first)
	want := map[string]bool{
		"hooks": true, "blob": false, "link": false, "sub": false, "nope": false, "sp ace": true, "sp ace2": false,
		described: true, "y-g" + first[:7]: false, "deep/er/folder": true, "deep/er/folder.txt": false, "deep/nope/folder": false,
	}
	_, has := hasFolderVerbs(t, r, commit, slices.Sorted(maps.Keys(want))...)
	if !maps.Equal(has, want) {
		t.Errorf("HasFolder answered %v, want %v", has, want)
	}
}

// TestHasFolderOfARevThatNamesNoTreeIsMissing: a rev the repository lacks, and one that names a
// blob, are each a *Missing matching ErrNoRev, told apart from a folder that is not there by the
// first line. Planted failure: the first line dropped, so each folder reads false.
func TestHasFolderOfARevThatNamesNoTreeIsMissing(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	blob := strings.TrimSpace(r.git("b\n", "", "hash-object", "-w", "--stdin"))
	for _, rev := range []string{"nope", blob} {
		has, err := r.g.HasFolder(t.Context(), r.dir, rev, "hooks")
		var missing *Missing
		if !errors.As(err, &missing) || !errors.Is(err, ErrNoRev) || missing.Rev != rev || has != nil {
			t.Errorf("HasFolder(%q): %v, %v; want a *Missing for it matching ErrNoRev, and no answer", rev, has, err)
		}
	}
}

// TestHasFolderRefusesANameBeforeGitRuns: a folder checkTreePath refuses (empty, a leading or
// trailing slash, a "." or ".." or ".git" part, a backslash, a newline) is an ErrBadPath, as is a
// rev Rev refuses an ErrBadRev, and no git runs; no folder is an empty map and no git runs either.
// Planted failure: the folders checked after the run.
func TestHasFolderRefusesANameBeforeGitRuns(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	commit := r.commit(r.files(map[string]string{"hooks/f": "f\n"}), "one\n")
	for _, f := range []string{"", "/hooks", "hooks/", "a//b", "./hooks", "a/../hooks", "..", ".git", "a/.GIT", `a\b`, "a\nb"} {
		before := len(r.ran.list())
		has, err := r.g.HasFolder(t.Context(), r.dir, commit, "hooks", f)
		if !errors.Is(err, ErrBadPath) || has != nil {
			t.Errorf("HasFolder(%q): %v, %v; want ErrBadPath and no answer", f, has, err)
		}
		if ran := r.ran.list()[before:]; len(ran) > 0 {
			t.Errorf("HasFolder(%q) ran %d verbs, want none", f, len(ran))
		}
	}
	before := len(r.ran.list())
	if has, err := r.g.HasFolder(t.Context(), r.dir, "-x", "hooks"); !errors.Is(err, ErrBadRev) || has != nil {
		t.Errorf("HasFolder of -x: %v, %v; want ErrBadRev and no answer", has, err)
	}
	if has, err := r.g.HasFolder(t.Context(), r.dir, commit); err != nil || has == nil || len(has) != 0 {
		t.Errorf("HasFolder of no folder: %v, %v; want an empty map", has, err)
	}
	if ran := r.ran.list()[before:]; len(ran) > 0 {
		t.Errorf("a refused rev and no folder ran %d verbs, want none", len(ran))
	}
}

// TestHasFolderRefusesAPromisorRepository: a repository whose configuration names a promisor
// remote, by remote.<name>.promisor, remote.<name>.partialclonefilter or extensions.partialClone,
// is a *NotReady, Promisor, on a git 2.44 or later (Ready's PartialClone on an older one), and
// cat-file never runs; a second call is refused again, as only an answer of none is kept. Planted
// failure: the promisor read not called.
func TestHasFolderRefusesAPromisorRepository(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"[remote \"origin\"]\n\tpromisor = true\n", "[remote \"origin\"]\n\tpartialclonefilter = tree:0\n", "[extensions]\n\tpartialClone = origin\n"} {
		r := newRepo(t, map[string]string{"a.txt": "a\n"})
		commit := r.commit(r.files(map[string]string{"hooks/f": "f\n"}), "one\n")
		config, err := os.OpenFile(filepath.Join(r.dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := config.WriteString(key); err != nil {
			t.Fatal(err)
		}
		if err := config.Close(); err != nil {
			t.Fatal(err)
		}
		for _, pass := range []string{"first", "second"} {
			before := len(r.ran.list())
			has, err := r.g.HasFolder(t.Context(), r.dir, commit, "hooks")
			r.g.mu.Lock()
			want := Promisor
			if bandOf(r.g.found) != bandNoLazy {
				want = PartialClone
			}
			r.g.mu.Unlock()
			if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != want || has != nil {
				t.Errorf("%q, %s call: %v, %v; want a *NotReady, reason %d, and no answer", key, pass, has, err, want)
			}
			for _, x := range r.ran.list()[before:] {
				if x.Verb == "object-types" {
					t.Errorf("%q, %s call: cat-file ran in a promisor repository", key, pass)
				}
			}
		}
	}
}
