package gitrun

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestPatchIsWhatTheRangeAddsAsText: in a repository whose attributes give every path the diff
// driver x and a file -diff, and whose configuration names diff.x.textconv, diff.x.command and
// diff.external, sets diff.noprefix and diff.relative, renames a file and changes a line of it,
// deletes another, and has a replace ref over the -diff file's blob, Patch answers the stored
// file's added line as text, a/ and b/ before each path, the rename as one with its changed line,
// the deleted file as its header lines alone, and leaves no mark.
//
// What it costs when this fails: a secrets scan of a pushed range reads "Binary files differ" for
// a file the pusher marked -diff, and passes what it never saw; or a range's patch runs a program
// its repository names.
func TestPatchIsWhatTheRangeAddsAsText(t *testing.T) {
	t.Parallel()
	repo, prog, mark := planted(t)
	writeFile(t, filepath.Join(repo, "moved.txt"), "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\n", 0o600)
	hostGit(t, repo, "add", "moved.txt")
	hostGit(t, repo, "commit", "-q", "-m", "moved")
	first := strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD"))
	writeFile(t, filepath.Join(repo, ".gitattributes"), "* diff=x\nkey.bin -diff\n", 0o600)
	writeFile(t, filepath.Join(repo, "key.bin"), "token=planted\n", 0o600)
	hostGit(t, repo, "add", ".gitattributes", "key.bin")
	hostGit(t, repo, "mv", "moved.txt", "renamed.txt")
	writeFile(t, filepath.Join(repo, "renamed.txt"), "one\ntwo\nthree\nfour\nfive\nsix\nseven\nEIGHT\n", 0o600)
	hostGit(t, repo, "add", "renamed.txt")
	hostGit(t, repo, "rm", "-q", "a.txt")
	hostGit(t, repo, "commit", "-q", "-m", "attributes")
	// info/attributes outranks the tree's file, so it says key.bin -diff too, after its * line: a
	// later line wins, and without it key.bin would take diff=x and read as text with no --text.
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* diff=x\nkey.bin -diff\n", 0o600)
	appendConfig(t, repo, fmt.Sprintf("[diff \"x\"]\n\ttextconv = %[1]s\n\tcommand = %[1]s\n[diff]\n\texternal = %[1]s\n\tnoprefix = true\n\trelative = true\n", slash(prog)))
	// a replace ref over the pushed blob: a scan reads what a push sends, never the replacement
	other := filepath.Join(t.TempDir(), "other")
	writeFile(t, other, "token=hidden-by-replace\n", 0o600)
	stored := strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD:key.bin"))
	hostGit(t, repo, "replace", stored, strings.TrimSpace(hostGit(t, repo, "hash-object", "-w", other)))
	g := newGit(t, gittest.GitPath(t), &runs{})
	patch, err := g.Patch(t.Context(), repo, first, "HEAD")
	noMark(t, "Patch with diff.x.textconv", mark, err)
	if err != nil {
		t.Fatalf("Patch: %v", err)
	}
	for _, want := range []string{"diff --git a/key.bin b/key.bin\n", "+token=planted\n", "rename from moved.txt\nrename to renamed.txt\n", "-eight\n+EIGHT\n", "diff --git a/a.txt b/a.txt\ndeleted file mode 100644\nindex "} {
		if !bytes.Contains(patch, []byte(want)) {
			t.Errorf("Patch = %q, want it to hold %q", patch, want)
		}
	}
	if bytes.Contains(patch, []byte("--- a/a.txt")) || bytes.Contains(patch, []byte("\n-a\n")) {
		t.Errorf("Patch = %q, want the deleted a.txt as its header lines alone", patch)
	}
	if bytes.Contains(patch, []byte("Binary files")) {
		t.Errorf("Patch = %q, want key.bin as text", patch)
	}
	if bytes.Contains(patch, []byte("hidden-by-replace")) {
		t.Errorf("Patch = %q, want key.bin's stored blob, not its replacement", patch)
	}
	none, err := g.Patch(t.Context(), repo, "HEAD", "HEAD")
	if err != nil || len(none) != 0 {
		t.Errorf("Patch HEAD HEAD = %q, %v, want an empty patch", none, err)
	}
}

// TestAPatchPastTheCapIsAnsweredWhenDeletionsMakeIt: Patch and CommitPatch answer a patch that
// deletes two files of more than 4 MiB each as each file's diff --git, deleted file mode and index
// lines alone, none of its text, a marker line among it; a patch that deletes one such file,
// changes a line of another and adds a third as the deletion's header lines, the changed line and
// the added one; and a patch that adds such a file as a *Failed matching ErrPastCap.
//
// What it costs when this fails: a push that deletes a large folder is refused by a scan of the
// lines it adds, the patch past the cap with lines the scan never reads; or a patch past the cap
// is answered cut short, and the scan passes added lines it never saw.
func TestAPatchPastTheCapIsAnsweredWhenDeletionsMakeIt(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"seed.txt": "seed\n"})
	const marker = "deleted-text-marker"
	big := func(name string) string {
		return name + " " + marker + "\n" + strings.Repeat(strings.Repeat("d", 63)+"\n", maxListing/64)
	}
	c0 := r.commit(r.files(map[string]string{"a.big": big("a.big"), "b.big": big("b.big"), "keep.txt": "one\ntwo\n"}), "two files past the cap")
	c1 := r.commit(r.files(map[string]string{"keep.txt": "one\ntwo\n"}), "both deleted", c0)
	c2 := r.commit(r.files(map[string]string{"c.big": big("c.big"), "keep.txt": "one\ntwo\n"}), "one added", c1)
	c3 := r.commit(r.files(map[string]string{"keep.txt": "one\nTWO\n", "new.txt": "added\n"}), "one deleted, one changed, one added", c2)
	// header is the lines git prints for a deleted file with -D: no --- and +++ pair, no hunk
	header := func(name, commit string) string {
		blob := r.git("", "", "rev-parse", "--short", commit+":"+name)
		return "diff --git a/" + name + " b/" + name + "\ndeleted file mode 100644\nindex " + blob + ".." + strings.Repeat("0", len(blob)) + "\n"
	}
	reads := map[string]func(base, head string) ([]byte, error){
		"Patch":       func(base, head string) ([]byte, error) { return r.g.Patch(t.Context(), r.dir, base, head) },
		"CommitPatch": func(_, head string) ([]byte, error) { return r.g.CommitPatch(t.Context(), r.dir, head) },
	}
	for name, read := range reads {
		got, err := read(c0, c1)
		if want := header("a.big", c0) + header("b.big", c0); err != nil || string(got) != want {
			t.Errorf("%s of two deletions past the cap = %.300q, %v, want %q", name, got, err, want)
		}
		if bytes.Contains(got, []byte(marker)) {
			t.Errorf("%s of two deletions past the cap holds the deleted files' text", name)
		}
		got, err = read(c2, c3)
		if err != nil {
			t.Errorf("%s of a deletion past the cap, a change and an addition: %v, want the patch", name, err)
		}
		if !bytes.HasPrefix(got, []byte(header("c.big", c2)+"diff --git a/keep.txt b/keep.txt\n")) || bytes.Contains(got, []byte(marker)) {
			t.Errorf("%s of a deletion past the cap, a change and an addition = %.300q, want c.big's header lines alone first", name, got)
		}
		// a hunk header is compared up to its closing @@: git may print the line before the change
		// after it, as the function the change is in
		for _, want := range [][2]string{{"--- a/keep.txt\n+++ b/keep.txt\n@@ -2 +2 @@", "-two\n+TWO\n"}, {"--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1 @@", "+added\n"}} {
			if !hunk(got, want[0], want[1]) {
				t.Errorf("%s of a deletion past the cap, a change and an addition = %.300q, want it to hold %q, the rest of that line, then %q", name, got, want[0], want[1])
			}
		}
		got, err = read(c1, c2)
		if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, ErrPastCap) || got != nil {
			t.Errorf("%s of an addition past the cap: %d bytes, %v, want a *Failed matching ErrPastCap and nothing", name, len(got), err)
		}
	}
}

// hunk reports whether patch holds head, a hunk header up to its closing @@, then the rest of that
// line, whatever git printed after the @@, then body.
func hunk(patch []byte, head, body string) bool {
	_, rest, ok := bytes.Cut(patch, []byte(head))
	if !ok {
		return false
	}
	_, rest, ok = bytes.Cut(rest, []byte("\n"))
	return ok && bytes.HasPrefix(rest, []byte(body))
}

// TestPatchPathsReadsARangePastTheCapInBatches: of a range that adds three files, each under the
// cap and past it together, Patch and PatchPaths of all three are a *Failed matching ErrPastCap,
// and PatchPaths of two of them, then of the third, answers each file's patch; a folder's path
// reads every file under it. Of a range that adds one file past the cap, PatchPaths of that path
// is a *Failed matching ErrPastCap whose message names the path.
//
// What it costs when this fails: a range past the cap can be read in no way at all, so a scan
// of a push that adds a few large files refuses it whole; or the scan of a file past the cap
// cannot say which file it is.
func TestPatchPathsReadsARangePastTheCapInBatches(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"seed.txt": "seed\n"})
	ctx := t.Context()
	// each file's patch is about 2/5 of the cap: two fit under it, three do not
	text := func(name string, lines int) string {
		return name + "\n" + strings.Repeat(strings.Repeat("p", 63)+"\n", lines)
	}
	part := maxListing * 2 / 5 / 64
	c0 := r.commit(r.files(map[string]string{"keep.txt": "keep\n"}), "one file")
	c1 := r.commit(r.files(map[string]string{"keep.txt": "keep\n", "one/a.big": text("one/a.big", part), "one/b.big": text("one/b.big", part), "c.big": text("c.big", part)}), "three files", c0)
	whole, err := r.g.Patch(ctx, r.dir, c0, c1)
	if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, ErrPastCap) || whole != nil {
		t.Errorf("Patch of three files past the cap together: %d bytes, %v, want a *Failed matching ErrPastCap", len(whole), err)
	}
	all, err := r.g.PatchPaths(ctx, r.dir, c0, c1, []string{"one/a.big", "one/b.big", "c.big"})
	if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, ErrPastCap) || all != nil {
		t.Errorf("PatchPaths of three files past the cap together: %d bytes, %v, want a *Failed matching ErrPastCap", len(all), err)
	}
	added := func(name string) string {
		return "--- /dev/null\n+++ b/" + name + "\n@@ -0,0 +1," + fmt.Sprint(part+1) + " @@\n+" + name + "\n"
	}
	batches := [][]string{{"one/a.big", "one/b.big"}, {"one"}, {"c.big"}}
	for _, paths := range batches {
		got, err := r.g.PatchPaths(ctx, r.dir, c0, c1, paths)
		if err != nil {
			t.Errorf("PatchPaths of %q: %v, want its patch", paths, err)
			continue
		}
		for _, name := range []string{"one/a.big", "one/b.big", "c.big", "keep.txt"} {
			in := strings.HasPrefix(name, "one/") && paths[0] != "c.big" || name == "c.big" && paths[0] == "c.big"
			if has := bytes.Contains(got, []byte(added(name))); has != in {
				t.Errorf("PatchPaths of %q holds %s's addition: %v, want %v", paths, name, has, in)
			}
		}
	}
	if got, err := r.g.PatchPaths(ctx, r.dir, c0, c1, []string{"keep.txt"}); err != nil || len(got) != 0 {
		t.Errorf("PatchPaths of a path the range does not change = %.200q, %v, want nothing", got, err)
	}

	over := strings.Repeat(strings.Repeat("o", 63)+"\n", maxListing/64)
	c2 := r.commit(r.files(map[string]string{"keep.txt": "keep\n", "dir/over.big": over}), "one file past the cap", c0)
	got, err := r.g.PatchPaths(ctx, r.dir, c0, c2, []string{"dir/over.big"})
	if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, ErrPastCap) || got != nil || !strings.Contains(fmt.Sprint(err), `"dir/over.big"`) {
		t.Errorf("PatchPaths of one file past the cap: %d bytes, %v, want a *Failed matching ErrPastCap that names dir/over.big", len(got), err)
	}
}

// TestPatchPathsReadsEachPathAsAName: in a range that adds files named *.txt, [an].txt, -x,
// :(glob)*, a.txt and n.txt, written as a tree object since some systems' git takes no such name
// into an index, PatchPaths of each of the first four answers that file alone: no path is a
// wildcard, magic or an option. A rename is one with both its paths, and an addition with the new path alone. A root
// below the top of its work tree is a *NotReady, BelowTop.
//
// What it costs when this fails: a scan handed a file's name reads other files, or every file, in
// its place, and passes the one it was handed unread; or a scan run from a folder reads paths of
// the folder, not of the tree.
func TestPatchPathsReadsEachPathAsAName(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"seed.txt": "seed\n"})
	ctx := t.Context()
	// raw is a tree object of blobs: each entry its mode, name, a NUL and the blob's name as bytes,
	// in git's order, which for blobs alone is the names' byte order
	raw := func(texts map[string]string) string {
		names := make([]string, 0, len(texts))
		for name := range texts {
			names = append(names, name)
		}
		slices.Sort(names)
		var b strings.Builder
		for _, name := range names {
			oid, err := hex.DecodeString(r.blob(texts[name]))
			if err != nil {
				t.Fatal(err)
			}
			b.WriteString("100644 " + name + "\x00" + string(oid))
		}
		return r.object("tree", b.String())
	}
	c0 := r.commit(raw(map[string]string{"old.txt": "moved\nlines\nhere\n"}), "one file")
	c1 := r.commit(raw(map[string]string{"*.txt": "star\n", "[an].txt": "class\n", "-x": "dash\n", ":(glob)*": "magic\n", "a.txt": "plain\n", "n.txt": "plain\n", "new.txt": "moved\nlines\nhere\n"}), "names", c0)
	for _, c := range []struct{ path, text string }{{"*.txt", "star"}, {"[an].txt", "class"}, {":(glob)*", "magic"}, {"-x", "dash"}} {
		got, err := r.g.PatchPaths(ctx, r.dir, c0, c1, []string{c.path})
		want := "diff --git a/" + c.path + " b/" + c.path + "\nnew file mode 100644\n"
		if err != nil || !bytes.HasPrefix(got, []byte(want)) || !bytes.HasSuffix(got, []byte("\n+"+c.text+"\n")) || bytes.Count(got, []byte("diff --git ")) != 1 {
			t.Errorf("PatchPaths of %q = %q, %v, want that file's addition alone", c.path, got, err)
		}
	}
	got, err := r.g.PatchPaths(ctx, r.dir, c0, c1, []string{"old.txt", "new.txt"})
	if err != nil || !bytes.Contains(got, []byte("rename from old.txt\nrename to new.txt\n")) {
		t.Errorf("PatchPaths of a rename's two paths = %q, %v, want the rename", got, err)
	}
	got, err = r.g.PatchPaths(ctx, r.dir, c0, c1, []string{"new.txt"})
	if err != nil || !bytes.HasPrefix(got, []byte("diff --git a/new.txt b/new.txt\nnew file mode 100644\n")) {
		t.Errorf("PatchPaths of a rename's new path = %q, %v, want its addition", got, err)
	}
	below := filepath.Join(r.dir, "below")
	if err := os.Mkdir(below, 0o750); err != nil {
		t.Fatal(err)
	}
	if got, err := r.g.PatchPaths(ctx, below, c0, c1, []string{"a.txt"}); !isNotReady(err, BelowTop) || got != nil {
		t.Errorf("PatchPaths below the top = %q, %v, want a *NotReady, BelowTop", got, err)
	}
}

// TestPatchPathsRefusesAPathOutOfATree: PatchPaths handed no paths, or a path that is no path of a
// tree (empty, absolute, with an empty, . or .. part, a .git part, a backslash or a NUL), is an
// ErrValue, and gitrun starts no program, git's version read included.
//
// What it costs when this fails: a list that came out empty reads the whole range, past the cap a
// batch was cut to keep under; or a path outside the tree reaches git as a pathspec.
func TestPatchPathsRefusesAPathOutOfATree(t *testing.T) {
	t.Parallel()
	logPath, log := logged(t)
	r := &runs{}
	g := newGit(t, logPath, r)
	ctx, root := t.Context(), t.TempDir()
	lists := map[string][]string{
		"no paths":      nil,
		"an empty list": {},
		"..":            {".."},
		"a/../b":        {"a.txt", "a/../b"},
		"/abs":          {"/abs"},
		"empty":         {""},
		"a//b":          {"a//b"},
		"./a":           {"./a"},
		"a/.":           {"a/."},
		".git/config":   {".git/config"},
		`a\b`:           {`a\b`},
		"a NUL":         {"a\x00b"},
	}
	for name, paths := range lists {
		if got, err := g.PatchPaths(ctx, root, "main", "HEAD", paths); !errors.Is(err, ErrValue) || got != nil {
			t.Errorf("PatchPaths of %s: %q, %v, want ErrValue", name, got, err)
		}
	}
	startedNothing(t, "PatchPaths handed a path out of a tree", log, r)
}
