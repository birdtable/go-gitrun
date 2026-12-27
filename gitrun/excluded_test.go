package gitrun

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// setIndex adds paths to the index of the repository at dir, each as a file of blob, and nothing to
// its work tree, which could not hold two that differ by case alone on every system. core.protectNTFS
// is off for this git alone, so that a path git takes by no default can be planted.
func setIndex(t *testing.T, dir, blob string, paths ...string) {
	t.Helper()
	args := []string{"-c", "core.protectNTFS=false", "update-index", "--add"}
	for _, p := range paths {
		args = append(args, "--cacheinfo", "100644,"+blob+","+p)
	}
	hostGit(t, dir, args...)
}

// excludedRepo is a repository whose index holds README, empty, new.txt, rules/a.yaml, the link to-a
// and the submodule sub, and whose work tree holds an untracked file, left.txt.
func excludedRepo(t *testing.T) *repo {
	t.Helper()
	r := newRepo(t, map[string]string{"README": "r\n", "empty": "", "new.txt": "n\n", "rules/a.yaml": "a\n"})
	hostGit(t, r.dir, "update-index", "--add", "--cacheinfo", "120000,"+r.blob("README")+",to-a",
		"--cacheinfo", "160000,"+r.head()+",sub")
	r.write("left.txt", "u\n")
	return r
}

// excludedBy is the files one text leaves out below folder, failing the test on an error or on a text
// that is Unwritable.
func excludedBy(t *testing.T, r *repo, folder, text string, fold bool) []string {
	t.Helper()
	got, err := r.g.Excluded(t.Context(), r.dir, folder, [][]byte{[]byte(text)}, fold)
	if err != nil || len(got) != 1 || got[0].Unwritable {
		t.Fatalf("Excluded(%q, %q, fold %t): %+v, %v, want one Match with files", folder, text, fold, got, err)
	}
	return got[0].Files
}

// TestExcludedAnswersWhatAnIgnoreFileLeavesOut: a text is read as an ignore file standing in the
// folder, comments, a negation, a folder's pattern and an anchored one among it, and the answer is
// the tracked files it leaves out there, a link among them, from root and sorted; a submodule, an
// untracked file and a file outside the folder are never in it, and none is an empty list, not nil.
//
// What it costs when this fails: a caller that keeps what an ignore file names out of what it reads
// or sends takes in a file the text leaves out.
func TestExcludedAnswersWhatAnIgnoreFileLeavesOut(t *testing.T) {
	t.Parallel()
	r := excludedRepo(t)
	for _, c := range []struct {
		folder, text string
		fold         bool
		want         []string
	}{
		{"", "*.TXT\n", true, []string{"new.txt"}},
		{"", "*.TXT\n", false, []string{}},
		{"", "# README\n\nempty\n", false, []string{"empty"}},
		{"", "*\n!README\n", false, []string{"empty", "new.txt", "rules/a.yaml", "to-a"}},
		{"", "rules/\n", false, []string{"rules/a.yaml"}},
		{"rules", "/a.yaml\n", false, []string{"rules/a.yaml"}},
		{"rules", "/A.YAML\nREADME\n", true, []string{"rules/a.yaml"}},
		{"", "/a.yaml\n", false, []string{}},
		{"", "sub\nsub/\nleft.txt\n", false, []string{}},
		{"none", "*\n", false, []string{}},
		{"", "", false, []string{}},
	} {
		if got := excludedBy(t, r, c.folder, c.text, c.fold); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Excluded(%q, %q, fold %t): %#v, want %#v", c.folder, c.text, c.fold, got, c.want)
		}
	}
}

// TestExcludedByExactCaseIsExactWhateverIgnoreCaseSays: without fold a text is matched by exact case
// in a repository whose own configuration says core.ignoreCase=true and in one that says false, on a
// disk of either kind, with git's classes and a range over the capitals' bounds as git reads them.
//
// What it costs when this fails: one text leaves out other files on a Mac than on Linux, or in a
// clone whose configuration was written by another system.
func TestExcludedByExactCaseIsExactWhateverIgnoreCaseSays(t *testing.T) {
	t.Parallel()
	for _, says := range []string{"true", "false"} {
		r := excludedRepo(t)
		gittest.SetConfig(t, r.dir, "core.ignoreCase", says)
		for text, want := range map[string][]string{
			"readme\n": {}, "README\n": {"README"}, "READM?\n": {"README"}, "[A-Z]EADME\n": {"README"}, "\\README\n": {"README"},
			"[[:upper:]]EADME\n": {"README"}, "[[:lower:]]EADME\n": {}, "[A-z]EADME\n": {"README"},
		} {
			if got := excludedBy(t, r, "", text, false); !reflect.DeepEqual(got, want) {
				t.Errorf("Excluded(%q) by exact case under core.ignoreCase=%s: %q, want %q", text, says, got, want)
			}
		}
	}
}

// TestExcludedFoldsAsciiLettersInEveryPattern: with fold a letter is its other case wherever it
// stands in a pattern: the first four rows are patterns git 2.56.0 answers otherwise under
// core.ignoreCase=true. A set that only looks like a class, and a class of no name git knows, are
// read as git reads them. Every file of one spelling is answered, and no letter past ASCII is folded.
// Beside each, the same text by exact case.
//
// What it costs when this fails: a file is left in, or out, for how the ignore file spells one
// letter of its name.
func TestExcludedFoldsAsciiLettersInEveryPattern(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"README": "r\n"})
	setIndex(t, r.dir, r.blob("x\n"), "readme", "a", "l", "p", "u", "z", "é")
	both, none, unwritable := Match{Files: []string{"README", "readme"}}, Match{Files: []string{}}, Match{Unwritable: true}
	files := func(names ...string) Match { return Match{Files: names} }
	rows := []struct {
		text          string
		folded, exact Match
	}{
		{"[R]EADME", both, files("README")},
		{"READM[E]", both, files("README")},
		{"\\README", both, files("README")},
		{"[^R]EADME", none, none},
		{"[^R]eadme", none, files("readme")},
		{"[:upper:]", files("p", "u"), files("p", "u")},
		{"[[:UPPER:]]", none, none},
		{"[a-Z]", unwritable, files("a")},
		{"[[:upper:]]EADME", both, files("README")},
		{"[^[:upper:]]eadme", none, files("readme")},
		{"[Q-S]eadme", both, none},
		{"[[:digit:]-Z]", files("z"), none},
		{"[A-C-Z]", files("a", "z"), none},
		{"[\\A\\-Z]", files("a", "z"), none},
		{"É", none, none},
		{"[A", none, none},
		{"[]A", unwritable, none},
		{"[A-z]*", unwritable, files("README", "a", "l", "p", "readme", "u", "z")},
		{"[A-[:alpha:]*", unwritable, files("README", "a", "l", "p")},
		{"[0-z]", unwritable, files("a", "l", "p", "u", "z")},
		{"# [A-z]", none, none},
		{"\\[A-z]", none, none},
	}
	texts := make([][]byte, len(rows))
	for i, c := range rows {
		texts[i] = []byte(c.text + "\n")
	}
	for _, fold := range []bool{true, false} {
		got, err := r.g.Excluded(t.Context(), r.dir, "", texts, fold)
		if err != nil || len(got) != len(rows) {
			t.Fatalf("Excluded, fold %t: %+v, %v, want %d answers", fold, got, err, len(rows))
		}
		for i, c := range rows {
			want := c.exact
			if fold {
				want = c.folded
			}
			if !reflect.DeepEqual(got[i], want) {
				t.Errorf("Excluded(%q, fold %t): %+v, want %+v", c.text, fold, got[i], want)
			}
		}
	}
}

// TestExcludedRefusesWhatItCannotAsk: a file beside a folder of its spelling, once case is folded, is
// an ErrValue, and by exact case it is answered; a folder that is no path of a tree is ErrBadPath;
// a root below its top is Files' *NotReady. No answer is beside any.
//
// What it costs when this fails: git drops one of the two paths from the index, and a file goes
// unanswered as though nothing left it out, or a folder outside root is asked about.
func TestExcludedRefusesWhatItCannotAsk(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"README": "r\n", "rules/a.yaml": "a\n"})
	setIndex(t, r.dir, r.blob("x\n"), "docs", "Docs/x")
	texts := [][]byte{[]byte("x\n")}
	if got, err := r.g.Excluded(t.Context(), r.dir, "", texts, true); !errors.Is(err, ErrValue) || got != nil {
		t.Errorf("Excluded of docs beside Docs/x, folded: %+v, %v, want nil and an ErrValue", got, err)
	}
	if got := excludedBy(t, r, "", "x\n", false); !slices.Equal(got, []string{"Docs/x"}) {
		t.Errorf("Excluded of docs beside Docs/x by exact case: %q, want Docs/x", got)
	}
	for _, folder := range []string{"../x", "rules/", "/rules", "."} {
		if got, err := r.g.Excluded(t.Context(), r.dir, folder, texts, false); !errors.Is(err, ErrBadPath) || got != nil {
			t.Errorf("Excluded below %q: %+v, %v, want nil and an ErrBadPath", folder, got, err)
		}
	}
	got, err := r.g.Excluded(t.Context(), filepath.Join(r.dir, "rules"), "", texts, false)
	if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != BelowTop || got != nil {
		t.Errorf("Excluded of a root below its top: %+v, %v, want nil and a *NotReady, BelowTop", got, err)
	}
}

// TestExcludedAnswersEachTextByItself: several texts are answered in their order, each alone, the
// first asked again as at first, and one that is Unwritable takes no other with it.
//
// What it costs when this fails: a text's answer holds what the text before it left out.
func TestExcludedAnswersEachTextByItself(t *testing.T) {
	t.Parallel()
	r := excludedRepo(t)
	long := []byte("README\nempty\n")
	got, err := r.g.Excluded(t.Context(), r.dir, "", [][]byte{long, []byte("x\n"), []byte("[A-z]*\n"), []byte("rules/\n"), long}, true)
	both := Match{Files: []string{"README", "empty"}}
	want := []Match{both, {Files: []string{}}, {Unwritable: true}, {Files: []string{"rules/a.yaml"}}, both}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Excluded of five texts: %+v, %v, want %+v", got, err, want)
	}
}

// TestExcludedMakesItsIndexOnce: the files are set in the run's index once and the index is listed
// once for any number of texts, and each text is one match more; with no text, with no file below
// the folder, and with every text Unwritable, git is started for none of it. Every run holds
// LC_ALL=C, so git folds no letter by the account's locale.
//
// What it costs when this fails: a caller with an ignore file in each of many folders pays an index
// of the whole repository for every text.
func TestExcludedMakesItsIndexOnce(t *testing.T) {
	t.Parallel()
	texts := [][]byte{[]byte("README\n"), []byte("empty\n"), []byte("rules/\n")}
	for _, c := range []struct {
		name, folder string
		texts        [][]byte
		once, each   int
	}{
		{"three texts", "", texts, 1, 3},
		{"no text", "", nil, 0, 0},
		{"no file below the folder", "none", texts, 0, 0},
		{"every text Unwritable", "", [][]byte{[]byte("[A-z]\n")}, 0, 0},
	} {
		r := excludedRepo(t)
		before := len(r.ran.list())
		if got, err := r.g.Excluded(t.Context(), r.dir, c.folder, c.texts, true); err != nil || got == nil || len(got) != len(c.texts) {
			t.Fatalf("%s: Excluded: %+v, %v, want %d answers", c.name, got, err, len(c.texts))
		}
		ran := map[string]int{}
		for _, x := range r.ran.list()[before:] {
			ran[x.Verb]++
			if !slices.Contains(x.Env, "LC_ALL=C") {
				t.Errorf("%s: the run %s holds no LC_ALL=C", c.name, x.Verb)
			}
		}
		for verb, want := range map[string]int{"match-init": c.once, "match-index": c.once, "match-taken": c.once, "match": c.each} {
			if ran[verb] != want {
				t.Errorf("%s: %d runs of %s, want %d: %v", c.name, ran[verb], verb, want, ran)
			}
		}
	}
}

// TestExcludedOfAPathGitDoesNotTakeIsNotTaken: a tracked path that git update-index leaves out of an
// index, exit 0, as it does git~1 under core.protectNTFS, its default on every system, is a
// *NotTaken that counts it and names it, with fold and without, and no text is answered; a home whose
// configuration turns the protection off does not change it.
//
// What it costs when this fails: the file is in no index, so no text leaves it out, and a caller
// reads or sends a file its ignore file names.
func TestExcludedOfAPathGitDoesNotTakeIsNotTaken(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"README": "r\n"})
	setIndex(t, r.dir, r.blob("x\n"), "sub/GIT~1", "git~1")
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), "[core]\n\tprotectNTFS = false\n", 0o600)
	for _, g := range []*Git{r.g, newGit(t, gittest.GitPath(t), &runs{}, WithHome(home))} {
		for _, fold := range []bool{true, false} {
			got, err := g.Excluded(t.Context(), r.dir, "", [][]byte{[]byte("README\n"), []byte("x\n")}, fold)
			nt, ok := errors.AsType[*NotTaken](err)
			if !ok || *nt != (NotTaken{Count: 2, First: "git~1"}) || got != nil {
				t.Errorf("Excluded of git~1 and sub/GIT~1, fold %t: %+v, %v, want nil and a *NotTaken of 2, the first git~1", fold, got, err)
			}
			if want := "git took 2 of the paths into no index, the first \"git~1\""; ok && !strings.Contains(err.Error(), want) {
				t.Errorf("the *NotTaken says %q, want %q in it", err, want)
			}
		}
	}
}

// TestExcludedInARepositoryOfSHA256: the files of a repository of 64-digit object names are matched
// as any other's.
//
// What it costs when this fails: Excluded answers no repository of the newer object format.
func TestExcludedInARepositoryOfSHA256(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	hostGit(t, dir, "init", "-q", "--object-format=sha256")
	writeFile(t, filepath.Join(dir, "README"), "r\n", 0o600)
	hostGit(t, dir, "add", "README")
	r := &repo{t: t, g: newGit(t, gittest.GitPath(t), &runs{}), dir: dir}
	if got := excludedBy(t, r, "", "README\n", false); !slices.Equal(got, []string{"README"}) {
		t.Errorf("Excluded in a SHA-256 repository: %q, want README", got)
	}
}

// everyFile is the bytes of each file under dir, by its path, and each folder.
func everyFile(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			all[p] = "a folder"
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("reading %s: %w", p, err)
		}
		all[p] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// TestExcludedLeavesNothingBehind: after an answer and after an error, the repository is byte for
// byte as it was, its git folder with it, and the folder the match ran in, which is not in the
// repository, is gone.
//
// What it costs when this fails: a question about a project writes to it, or each one leaves a
// repository behind in the account's temporary folder.
func TestExcludedLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		after string
		plant []string
		fails bool
	}{{"an answer", nil, false}, {"an error", []string{"git~1"}, true}} {
		r := excludedRepo(t)
		if c.plant != nil {
			setIndex(t, r.dir, r.blob("x\n"), c.plant...)
		}
		before := everyFile(t, r.dir)
		if got, err := r.g.Excluded(t.Context(), r.dir, "", [][]byte{[]byte("readme\n")}, true); (err != nil) != c.fails {
			t.Fatalf("%s: Excluded: %+v, %v", c.after, got, err)
		}
		if now := everyFile(t, r.dir); !maps.Equal(now, before) {
			t.Errorf("the repository after %s is not as it was: %d files and folders, were %d", c.after, len(now), len(before))
		}
		matches := 0
		for _, x := range r.ran.list() {
			if !strings.HasPrefix(x.Verb, "match") {
				continue
			}
			matches++
			if _, err := os.Stat(x.Dir); !errors.Is(err, fs.ErrNotExist) || strings.HasPrefix(x.Dir, r.dir) {
				t.Errorf("after %s the folder %s ran in, %q, is there or is the repository's: %v", c.after, x.Verb, x.Dir, err)
			}
		}
		if matches == 0 {
			t.Errorf("no run of the match is recorded before %s", c.after)
		}
	}
}
