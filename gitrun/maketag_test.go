package gitrun

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

// TestMakeTagWritesATagTagMessageReads: MakeTag of a commit, with a message that has no final
// newline, writes an unsigned annotated tag whose tagger is who and whose message TagMessage gives
// back with a final newline; one of a tree is a tag whose type is tree. A second MakeTag of the
// same name is fs.ErrExist, and the tag does not move.
//
// What it costs when this fails: a release's tag names another object or another tagger than the
// caller asked for, or a retried release moves a tag already pushed.
func TestMakeTagWritesATagTagMessageReads(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	ctx := t.Context()
	head := r.head()
	who := Identity{"Rel Ease", "rel@example.com"}
	treeID := strings.TrimSpace(hostGit(t, r.dir, "rev-parse", head+"^{tree}"))
	id, err := r.g.MakeTag(ctx, r.dir, "v1.0.0", head, "v1.0.0\n\nThe notes.", who)
	if err != nil {
		t.Fatalf("MakeTag: %v", err)
	}
	if got := strings.TrimSpace(hostGit(t, r.dir, "rev-parse", "refs/tags/v1.0.0")); got != id {
		t.Errorf("refs/tags/v1.0.0 is %s, want MakeTag's %s", got, id)
	}
	body := hostGit(t, r.dir, "cat-file", "tag", id)
	for _, line := range []string{"object " + head + "\n", "type commit\n", "tag v1.0.0\n", "tagger Rel Ease <rel@example.com> "} {
		if !strings.Contains(body, line) {
			t.Errorf("the tag lacks %q:\n%s", line, body)
		}
	}
	if strings.Contains(body, "-----BEGIN") {
		t.Errorf("the tag is signed:\n%s", body)
	}
	if got, err := r.g.TagMessage(ctx, r.dir, "v1.0.0"); got != "v1.0.0\n\nThe notes.\n" || err != nil {
		t.Errorf("TagMessage(MakeTag(...)): %q, %v, want the message with a final newline", got, err)
	}
	if _, err := r.g.MakeTag(ctx, r.dir, "v1.0.0", treeID, "again\n", who); !errors.Is(err, fs.ErrExist) {
		t.Errorf("MakeTag over v1.0.0: %v, want fs.ErrExist", err)
	}
	if got := strings.TrimSpace(hostGit(t, r.dir, "rev-parse", "refs/tags/v1.0.0")); got != id {
		t.Errorf("refs/tags/v1.0.0 moved to %s, want %s", got, id)
	}
	tree, err := r.g.MakeTag(ctx, r.dir, "tree", treeID, "a tree\n", who)
	if err != nil {
		t.Fatalf("MakeTag of a tree: %v", err)
	}
	if body := hostGit(t, r.dir, "cat-file", "tag", tree); !strings.Contains(body, "\ntype tree\n") {
		t.Errorf("a tag of a tree:\n%s", body)
	}
}

// TestMakeTagRefusesWhatGitWouldNotTag: MakeTag with a NUL in the message or a name TagName refuses
// is an error with nothing written; one of an object that is not there is a *Missing; one with no
// identity given and none in config is a *NotReady naming the key; one whose who holds a '<' is an
// ErrValue.
//
// What it costs when this fails: a release writes a tag git's fsck refuses, or one whose tagger is
// gitrun, not the person who made it.
func TestMakeTagRefusesWhatGitWouldNotTag(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	ctx := t.Context()
	head := r.head()
	who := Identity{"Rel Ease", "rel@example.com"}
	if _, err := r.g.MakeTag(ctx, r.dir, "nul", head, "a\x00b\n", who); !errors.Is(err, ErrValue) {
		t.Errorf("MakeTag with a NUL: %v, want ErrValue", err)
	}
	for _, name := range []string{"", "-x", "a..b", "a b", "refs/tags/x", "x.lock"} {
		if _, err := r.g.MakeTag(ctx, r.dir, name, head, "m\n", who); !errors.Is(err, ErrBadRev) {
			t.Errorf("MakeTag named %q: %v, want ErrBadRev", name, err)
		}
	}
	if _, err := r.g.MakeTag(ctx, r.dir, "none", strings.Repeat("1", len(head)), "m\n", who); !isA[*Missing](err) {
		t.Errorf("MakeTag of no object: %v, want a *Missing", err)
	}
	if _, err := r.g.MakeTag(ctx, r.dir, "nobody", head, "m\n", Identity{}); !isNotReady(err, NoIdentity) {
		t.Errorf("MakeTag with no identity: %v, want a *NotReady, NoIdentity", err)
	}
	if _, err := r.g.MakeTag(ctx, r.dir, "angle", head, "m\n", Identity{"A <b>", "a@b"}); !errors.Is(err, ErrValue) {
		t.Errorf("MakeTag with '<' in the name: %v, want ErrValue", err)
	}
	if got := hostGit(t, r.dir, "tag", "--list"); got != "" {
		t.Errorf("tags after the refusals: %q, want none", got)
	}
}

// isA is whether err holds a T.
func isA[T error](err error) bool {
	_, ok := errors.AsType[T](err)
	return ok
}
