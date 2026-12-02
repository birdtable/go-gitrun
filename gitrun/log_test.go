package gitrun

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLogAnswersEachCommitAsStored: Log of a range answers each commit head has and base lacks,
// each after its parents, with its parents, author, committer and message as its object stores
// them; a base of "" answers the whole history from its root. In a repository whose configuration
// turns on a mailmap that maps every address, with a refs/replace/ entry over a commit, the stored
// commit is answered, its name with an escape sequence in it and its address in its own case. A
// commit whose header names Latin-1 is ErrHidden; a short name, an option and a tag's object are
// ErrBadRev, the first two with nothing run; no commit is an empty list. parseIdents takes each
// header's first line of its name and refuses one with no address, or a commit with none.
//
// What it costs when this fails: hatch's leak and names scans read a range's authors, committers
// and messages through Log. A commit a replace ref hides, an address a mailmap rewrites or a name
// cleaned of what the push holds is scanned as what the push does not send, and passes.
func TestLogAnswersEachCommitAsStored(t *testing.T) {
	t.Parallel()
	h := newHistory(t)
	ctx := t.Context()
	thor := Person{Name: "A U Thor", Email: "author@example.com"}

	got, err := h.g.Log(ctx, h.dir, h.base, h.merge)
	if err != nil || len(got) == 0 {
		t.Fatalf("Log(base, merge): %+v, %v, want three commits", got, err)
	}
	sameIDs(t, "Log(base, merge)", got, h.left, h.right, h.merge)
	afterParents(t, "Log(base, merge)", got)
	if last := got[len(got)-1]; last.ID != h.merge || !slices.Equal(last.Parents, []string{h.left, h.right}) ||
		last.Author != thor || last.Committer != thor || last.Message != "merge\n" {
		t.Errorf("Log(base, merge)'s last entry: %+v, want the merge of left and right by %+v, its message merge", last, thor)
	}

	root := strings.TrimSpace(hostGit(t, h.dir, "rev-parse", h.base+"^"))
	all, err := h.g.Log(ctx, h.dir, "", h.merge)
	if err != nil {
		t.Fatalf("Log of the whole history: %v", err)
	}
	sameIDs(t, "Log of the whole history", all, root, h.base, h.left, h.right, h.merge)
	afterParents(t, "Log of the whole history", all)
	if len(all) == 0 || all[0].ID != root || len(all[0].Parents) != 0 {
		t.Errorf("Log of the whole history: %+v, want the root commit first, with no parent", all)
	}

	odd := h.object("commit", "tree "+h.t1+"\nparent "+h.merge+
		"\nauthor Odd\x1b[31m Name <Odd@Example.COM> 1700000000 +0000\ncommitter C Ommitter <c@example.com> 1700000000 +0000\n\nodd\n")
	h.write(".mailmap", "Mapped <m@example.com> <Odd@Example.COM>\nMapped <m@example.com> <c@example.com>\n")
	appendConfig(t, h.dir, "[log]\n\tmailmap = true\n[mailmap]\n\tfile = "+slash(filepath.Join(h.dir, ".mailmap"))+"\n")
	hostGit(t, h.dir, "replace", odd, h.commit(h.t1, "replaced\n", h.merge))
	got, err = h.g.Log(ctx, h.dir, h.merge, odd)
	want := LogEntry{
		ID: odd, Parents: []string{h.merge}, Message: "odd\n",
		Author: Person{Name: "Odd\x1b[31m Name", Email: "Odd@Example.COM"}, Committer: Person{Name: "C Ommitter", Email: "c@example.com"},
	}
	if err != nil || len(got) != 1 || !sameEntry(got[0], want) {
		t.Errorf("Log(merge, odd) under a mailmap and a replace ref: %+v, %v, want %+v as stored", got, err, want)
	}

	hidden := h.commitWith("encoding ISO-8859-1\n", h.t1, "caf\xe9\n", h.base)
	if _, err := h.g.Log(ctx, h.dir, h.base, hidden); !errors.Is(err, ErrHidden) {
		t.Errorf("Log of a Latin-1 commit: %v, want ErrHidden", err)
	}
	for name, ends := range map[string][2]string{
		"a short head":    {h.base, h.merge[:12]},
		"a short base":    {h.base[:12], h.merge},
		"an option":       {h.base, "--all"},
		"an option, \"\"": {"", "--output=x"},
	} {
		before := len(h.ran.verbs())
		if got, err := h.g.Log(ctx, h.dir, ends[0], ends[1]); !errors.Is(err, ErrBadRev) {
			t.Errorf("Log of %s: %+v, %v, want ErrBadRev", name, got, err)
		}
		ranNothing(t, h.repo, "Log of "+name, before)
	}
	tag := h.annotated("v1", h.merge, "commit")
	if _, err := h.g.Log(ctx, h.dir, h.base, tag); !errors.Is(err, ErrBadRev) {
		t.Errorf("Log to a tag's object: %v, want ErrBadRev", err)
	}
	if got, err := h.g.Log(ctx, h.dir, h.merge, h.base); got == nil || len(got) != 0 || err != nil {
		t.Errorf("Log(merge, base): %#v, %v, want an empty list", got, err)
	}

	const ok = "author A <a@x> 1 +0000\ncommitter C <c@x> 1 +0000\n"
	if a, c, err := parseIdents([]byte("tree t\n" + ok + "author B <b@x> 1 +0000\n gpgsig author D <d@x>\n\nm\n")); err != nil || a.Name != "A" || c.Email != "c@x" {
		t.Errorf("parseIdents of a header with two author lines: %+v, %+v, %v, want the first", a, c, err)
	}
	for name, obj := range map[string]string{
		"no committer":          "tree t\nauthor A <a@x> 1 +0000\n\nm\n",
		"no author":             "tree t\ncommitter C <c@x> 1 +0000\n\nm\n",
		"an author with no <":   "tree t\nauthor A a@x 1 +0000\ncommitter C <c@x> 1 +0000\n\nm\n",
		"an author with no >":   "tree t\nauthor A <a@x 1 +0000\ncommitter C <c@x> 1 +0000\n\nm\n",
		"the lines in the body": "tree t\n\n" + ok,
	} {
		if a, c, err := parseIdents([]byte(obj)); err == nil {
			t.Errorf("parseIdents of %s: %+v, %+v, want an error", name, a, c)
		}
	}
}

// sameIDs fails t unless entries are the commits ids, in any order.
func sameIDs(t *testing.T, what string, entries []LogEntry, ids ...string) {
	t.Helper()
	got := make([]string, len(entries))
	for i, e := range entries {
		got[i] = e.ID
	}
	slices.Sort(got)
	slices.Sort(ids)
	if !slices.Equal(got, ids) {
		t.Errorf("%s answered %q, want %q", what, got, ids)
	}
}

// afterParents fails t when an entry comes before one of its parents that entries hold.
func afterParents(t *testing.T, what string, entries []LogEntry) {
	t.Helper()
	at := map[string]int{}
	for i, e := range entries {
		at[e.ID] = i
	}
	for i, e := range entries {
		for _, p := range e.Parents {
			if j, ok := at[p]; ok && j > i {
				t.Errorf("%s answered %s before its parent %s", what, e.ID, p)
			}
		}
	}
}

// sameEntry is whether a and b are the same entry.
func sameEntry(a, b LogEntry) bool {
	return a.ID == b.ID && slices.Equal(a.Parents, b.Parents) && a.Author == b.Author && a.Committer == b.Committer && a.Message == b.Message
}
