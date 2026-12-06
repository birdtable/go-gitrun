package gitrun

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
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
