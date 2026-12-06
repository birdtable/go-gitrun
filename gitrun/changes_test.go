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

// patchHistory is planted's repository with a.txt's root commit; a second commit that renames a.txt
// to r.txt and adds x.sh; a third that marks x.sh executable; a branch side's commit adding b.txt,
// merged with --no-ff over a main commit adding c.txt; and an empty commit. The repository sets
// diff.renames and names diff.x.textconv, diff.x.command and diff.external for every path. It
// answers the repository, the planted mark, and the commits in that order: root, rename, exec,
// merge, empty.
func patchHistory(t *testing.T) (repo, mark string, commits [5]string) {
	t.Helper()
	repo, prog, mark := planted(t)
	head := func() string { return strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD")) }
	commits[0] = head()
	writeFile(t, filepath.Join(repo, "x.sh"), "echo x\n", 0o600)
	hostGit(t, repo, "add", "x.sh")
	hostGit(t, repo, "mv", "a.txt", "r.txt")
	hostGit(t, repo, "commit", "-q", "-m", "rename")
	commits[1] = head()
	hostGit(t, repo, "update-index", "--chmod=+x", "--", "x.sh")
	hostGit(t, repo, "commit", "-q", "-m", "exec")
	commits[2] = head()
	branch := strings.TrimSpace(hostGit(t, repo, "symbolic-ref", "--short", "HEAD"))
	hostGit(t, repo, "branch", "--", "side")
	writeFile(t, filepath.Join(repo, "c.txt"), "c\n", 0o600)
	hostGit(t, repo, "add", "c.txt")
	hostGit(t, repo, "commit", "-q", "-m", "main")
	hostGit(t, repo, "checkout", "-q", "side", "--")
	writeFile(t, filepath.Join(repo, "b.txt"), "b\n", 0o600)
	hostGit(t, repo, "add", "b.txt")
	hostGit(t, repo, "commit", "-q", "-m", "side")
	hostGit(t, repo, "checkout", "-q", branch, "--")
	hostGit(t, repo, "merge", "-q", "--no-ff", "--no-edit", "side")
	commits[3] = head()
	hostGit(t, repo, "commit", "-q", "--allow-empty", "-m", "empty")
	commits[4] = head()
	writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* diff=x\n", 0o600)
	appendConfig(t, repo, fmt.Sprintf("[diff \"x\"]\n\ttextconv = %[1]s\n\tcommand = %[1]s\n[diff]\n\texternal = %[1]s\n\trenames = true\n", slash(prog)))
	return repo, mark, commits
}

// TestCommitPatchIsAgainstTheFirstParentOrNothing: on patchHistory's repository, CommitPatch answers
// the root commit's file as added, the rename as the path it left, its header lines alone, and the
// path it took, the merge as what it brings over its first parent and nothing of the main commit's,
// the empty commit as an empty patch, and leaves no mark.
//
// What it costs when this fails: a per-commit secrets scan reads a merge as nothing and passes
// what the merge brings, or reads a rename as a rename and never sees the file's lines.
func TestCommitPatchIsAgainstTheFirstParentOrNothing(t *testing.T) {
	t.Parallel()
	repo, mark, commits := patchHistory(t)
	g := newGit(t, gittest.GitPath(t), &runs{})
	patch := func(c string) string {
		t.Helper()
		p, err := g.CommitPatch(t.Context(), repo, c)
		noMark(t, "CommitPatch with diff.x.textconv", mark, err)
		if err != nil {
			t.Fatalf("CommitPatch %s: %v", c, err)
		}
		return string(p)
	}
	if got := patch(commits[0]); !strings.HasPrefix(got, "diff --git a/a.txt b/a.txt\nnew file mode 100644\n") || !strings.Contains(got, "+a\n") {
		t.Errorf("CommitPatch of the root = %q, want a.txt added", got)
	}
	got := patch(commits[1])
	for _, want := range []string{"diff --git a/a.txt b/a.txt\ndeleted file mode 100644\n", "diff --git a/r.txt b/r.txt\nnew file mode 100644\n", "+echo x\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("CommitPatch of the rename = %q, want it to hold %q", got, want)
		}
	}
	if strings.Contains(got, "rename from") {
		t.Errorf("CommitPatch of the rename = %q, want no rename", got)
	}
	if strings.Contains(got, "--- a/a.txt") || strings.Contains(got, "\n-a\n") {
		t.Errorf("CommitPatch of the rename = %q, want the path it left as its header lines alone", got)
	}
	if got := patch(commits[3]); !strings.Contains(got, "diff --git a/b.txt b/b.txt\nnew file mode 100644\n") || strings.Contains(got, "c.txt") {
		t.Errorf("CommitPatch of the merge = %q, want b.txt added over its first parent, and no c.txt", got)
	}
	if got := patch(commits[4]); got != "" {
		t.Errorf("CommitPatch of the empty commit = %q, want an empty patch", got)
	}
}

// TestChangesReadsEachCommitsRawDiff: on patchHistory's repository, Changes answers each commit given,
// in the order given, with what it changes against its first parent: the root's a.txt added, the
// rename as a.txt deleted and r.txt added with x.sh, the mode change, the merge's b.txt alone, and
// the empty commit as an empty list; and leaves no mark.
//
// What it costs when this fails: a scan of the names and modes a push adds skips a commit, takes
// one commit's files for another's, or reads a merge as what both its sides changed.
func TestChangesReadsEachCommitsRawDiff(t *testing.T) {
	t.Parallel()
	repo, mark, commits := patchHistory(t)
	g := newGit(t, gittest.GitPath(t), &runs{})
	object := func(spec string) string { return strings.TrimSpace(hostGit(t, repo, "rev-parse", spec)) }
	zero := strings.Repeat("0", len(commits[0]))
	added := func(path, mode, spec string) FileChange {
		return FileChange{Status: 'A', OldMode: "000000", NewMode: mode, OldObject: zero, NewObject: object(spec), Path: path}
	}
	order := []string{commits[3], commits[0], commits[1], commits[2], commits[4]}
	got, err := g.Changes(t.Context(), repo, order)
	noMark(t, "Changes with diff.x.textconv", mark, err)
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	want := []CommitChanges{
		{Commit: commits[3], Files: []FileChange{added("b.txt", "100644", "HEAD:b.txt")}},
		{Commit: commits[0], Files: []FileChange{added("a.txt", "100644", commits[0]+":a.txt")}},
		{Commit: commits[1], Files: []FileChange{
			{Status: 'D', OldMode: "100644", NewMode: "000000", OldObject: object(commits[0] + ":a.txt"), NewObject: zero, Path: "a.txt"},
			added("r.txt", "100644", commits[1]+":r.txt"),
			added("x.sh", "100644", commits[1]+":x.sh"),
		}},
		{Commit: commits[2], Files: []FileChange{{Status: 'M', OldMode: "100644", NewMode: "100755", OldObject: object(commits[1] + ":x.sh"), NewObject: object(commits[2] + ":x.sh"), Path: "x.sh"}}},
		{Commit: commits[4], Files: []FileChange{}},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("Changes = %+v\nwant %+v", got, want)
	}
	if none, err := g.Changes(t.Context(), repo, nil); err != nil || none == nil || len(none) != 0 {
		t.Errorf("Changes of no commits = %v, %v, want an empty list", none, err)
	}
}

// TestChangesRefusesAnythingButFullCommitNames: Changes handed a full name with a space and more,
// two names on one line, a name and a line break, a short name, HEAD, a dash, or names of two
// lengths is ErrBadRev and starts nothing; handed a tree's, a blob's or an unknown full name, it is
// ErrBadRev and diff-tree never starts.
//
// What it costs when this fails: diff-tree --stdin reads a line as a commit and its parents, so a
// value with a space or a line break would have the read diff against a commit the caller never
// resolved, or a commit it did not ask for.
func TestChangesRefusesAnythingButFullCommitNames(t *testing.T) {
	t.Parallel()
	full := strings.Repeat("a", 40)
	logPath, log := logged(t)
	r := &runs{}
	g := newGit(t, logPath, r)
	for name, commits := range map[string][]string{
		"a space and more":  {full + " " + strings.Repeat("b", 40)},
		"a line break":      {full + "\n" + strings.Repeat("b", 40)},
		"an ended line":     {full + "\n"},
		"a short name":      {full[:12]},
		"HEAD":              {"HEAD"},
		"a dash":            {"--always"},
		"two lengths":       {full, strings.Repeat("b", 64)},
		"an empty name":     {""},
		"a good then a bad": {full, "main"},
	} {
		if _, err := g.Changes(t.Context(), t.TempDir(), commits); !errors.Is(err, ErrBadRev) {
			t.Errorf("Changes of %s: %v, want ErrBadRev", name, err)
		}
	}
	startedNothing(t, "Changes handed a name that is not a full one", log, r)

	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	head := strings.TrimSpace(hostGit(t, repo, "rev-parse", "HEAD"))
	ran := &runs{}
	reader := newGit(t, gittest.GitPath(t), ran)
	for _, other := range []string{"HEAD^{tree}", "HEAD:a.txt"} {
		id := strings.TrimSpace(hostGit(t, repo, "rev-parse", other))
		if _, err := reader.Changes(t.Context(), repo, []string{head, id}); !errors.Is(err, ErrBadRev) {
			t.Errorf("Changes of %s's full name: %v, want ErrBadRev", other, err)
		}
	}
	if _, err := reader.Changes(t.Context(), repo, []string{strings.Repeat("e", len(head))}); !errors.Is(err, ErrBadRev) {
		t.Errorf("Changes of an unknown full name: %v, want ErrBadRev", err)
	}
	for _, v := range ran.verbs() {
		if v == verbChanges().Name {
			t.Errorf("Changes ran diff-tree for a name that is no commit's: %q", ran.verbs())
		}
	}
}

// TestParseChangesRefusesWhatDiffTreePrintsNot: parseChanges refuses a commit out of the order
// given, one missing or one more, a status or mode git does not print, a side absent in its mode
// but not its object, a path no tree holds, and a change with no path.
//
// What it costs when this fails: a listing that does not match the commits asked for is read as
// theirs, and a scan reads one commit's files as another's.
func TestParseChangesRefusesWhatDiffTreePrintsNot(t *testing.T) {
	t.Parallel()
	a, b, o := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("1", 40)
	zero := strings.Repeat("0", 40)
	ids := []Value{value(t, OID(), a), value(t, OID(), b)}
	rec := func(parts ...string) []byte { return []byte(strings.Join(parts, "\x00") + "\x00") }
	ok := rec(a, ":000000 100644 "+zero+" "+o+" A", "f.txt", b)
	if got, err := parseChanges(ok, ids); err != nil || len(got) != 2 || len(got[0].Files) != 1 || len(got[1].Files) != 0 {
		t.Fatalf("parseChanges of a good listing = %+v, %v", got, err)
	}
	for name, out := range map[string][]byte{
		"out of order":      rec(b, a),
		"one missing":       rec(a),
		"one more":          rec(a, b, a),
		"status R":          rec(a, ":100644 100644 "+o+" "+o+" R100", "f.txt", "g.txt", b),
		"status X":          rec(a, ":100644 100644 "+o+" "+o+" X", "f.txt", b),
		"a tree's mode":     rec(a, ":040000 040000 "+o+" "+o+" M", "d", b),
		"added with an old": rec(a, ":000000 100644 "+o+" "+o+" A", "f.txt", b),
		"added, old mode":   rec(a, ":100644 100644 "+zero+" "+o+" A", "f.txt", b),
		"a short object":    rec(a, ":100644 100644 "+o[:7]+" "+o+" M", "f.txt", b),
		"a .git path":       rec(a, ":000000 100644 "+zero+" "+o+" A", ".git/config", b),
		"a path with a tab": rec(a, ":000000 100644 "+zero+" "+o+" A", "f\tg", b),
		"no path":           rec(a, ":000000 100644 "+zero+" "+o+" A"),
		"not NUL-ended":     bytes.TrimSuffix(ok, []byte{0}),
		"six fields":        rec(a, ":000000 100644 "+zero+" "+o+" A A", "f.txt", b),
	} {
		if got, err := parseChanges(out, ids); err == nil {
			t.Errorf("parseChanges of %s = %+v, want an error", name, got)
		}
	}
}
