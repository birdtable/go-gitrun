package gitrun

import (
	"errors"
	"strings"
	"testing"
)

// TestCommitTreeAsIsWho: CommitTreeAs with who writes a commit whose author and committer are who;
// with no who it is user.name and user.email from config, and not the GIT_AUTHOR_* or
// GIT_COMMITTER_* the process holds; with neither half in config it is a *NotReady naming
// user.name; a half that is empty or holds '<', '>', a newline or a NUL is ErrValue. Not parallel:
// it sets the process's environment.
//
// What it costs when this fails: a release commit is by gitrun, or by whoever's environment ran
// the release, not the person it names.
func TestCommitTreeAsIsWho(t *testing.T) {
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "env")
	}
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	ctx := t.Context()
	head := r.head()
	tree := strings.TrimSpace(hostGit(t, r.dir, "rev-parse", head+"^{tree}"))
	if _, err := r.g.CommitTreeAs(ctx, r.dir, tree, head, "m\n", Identity{}); !isNotReady(err, NoIdentity) {
		t.Errorf("CommitTreeAs with no identity: %v, want a *NotReady, NoIdentity", err)
	}
	authored := func(id, want string) {
		t.Helper()
		body := hostGit(t, r.dir, "cat-file", "commit", id)
		for _, role := range []string{"author", "committer"} {
			if !strings.Contains(body, "\n"+role+" "+want+" ") {
				t.Errorf("%s's %s is not %s:\n%s", id, role, want, body)
			}
		}
	}
	id, err := r.g.CommitTreeAs(ctx, r.dir, tree, head, "m\n", Identity{"Rel Ease", "rel@example.com"})
	if err != nil {
		t.Fatalf("CommitTreeAs: %v", err)
	}
	authored(id, "Rel Ease <rel@example.com>")
	appendConfig(t, r.dir, "[user]\n\tname = Con Fig\n\temail = config@example.com\n")
	if id, err = r.g.CommitTreeAs(ctx, r.dir, tree, "", "root\n", Identity{}); err != nil {
		t.Fatalf("CommitTreeAs from config: %v", err)
	}
	authored(id, "Con Fig <config@example.com>")
	for _, who := range []Identity{
		{"", "a@b"}, {"a", ""}, {"a<", "a@b"}, {"a", "a>b"}, {"a\nb", "a@b"}, {"a", "a\x00b"},
	} {
		if _, err := r.g.CommitTreeAs(ctx, r.dir, tree, head, "m\n", who); !errors.Is(err, ErrValue) {
			t.Errorf("CommitTreeAs as %q: %v, want ErrValue", who, err)
		}
	}
	if id, err = r.g.CommitTree(ctx, r.dir, tree, head, "m\n"); err != nil {
		t.Fatalf("CommitTree: %v", err)
	}
	gitrunsOwn(t, r.dir, id)
}
