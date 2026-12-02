package gitrun

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestPatchIsWhatTheRangeAddsAsText: in a repository whose attributes give every path the diff
// driver x and a file -diff, and whose configuration names diff.x.textconv, diff.x.command and
// diff.external, sets diff.noprefix and diff.relative, renames a file, and has a replace ref over
// the -diff file's blob, Patch answers the stored file's added line as text, a/ and b/ before each
// path, the rename as one, and leaves no mark.
//
// What it costs when this fails: a secrets scan of a pushed range reads "Binary files differ" for
// a file the pusher marked -diff, and passes what it never saw; or a range's patch runs a program
// its repository names.
func TestPatchIsWhatTheRangeAddsAsText(t *testing.T) {
	t.Parallel()
	repo, prog, mark := planted(t)
	writeFile(t, filepath.Join(repo, "moved.txt"), "one\ntwo\nthree\nfour\n", 0o600)
	hostGit(t, repo, "add", "moved.txt")
	hostGit(t, repo, "commit", "-q", "-m", "moved")
	first := strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD"))
	writeFile(t, filepath.Join(repo, ".gitattributes"), "* diff=x\nkey.bin -diff\n", 0o600)
	writeFile(t, filepath.Join(repo, "key.bin"), "token=planted\n", 0o600)
	hostGit(t, repo, "add", ".gitattributes", "key.bin")
	hostGit(t, repo, "mv", "moved.txt", "renamed.txt")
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
	for _, want := range []string{"diff --git a/key.bin b/key.bin\n", "+token=planted\n", "rename from moved.txt\nrename to renamed.txt\n"} {
		if !bytes.Contains(patch, []byte(want)) {
			t.Errorf("Patch = %q, want it to hold %q", patch, want)
		}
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
