package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestSetHooksPathWritesAFolderOfTheGitDirAsTheLocalValue: SetHooksPath of a folder below the git
// dir, given through the temporary folder's own links where the system has them, replaces both
// local core.hooksPath values with it; of the git dir itself, and from a linked work tree of a
// folder below the common git dir, it writes that folder.
//
// What it costs when this fails: hatch cannot arm a clone's hooks in its git dir, or arms them
// beside a value git reads after its own.
func TestSetHooksPathWritesAFolderOfTheGitDirAsTheLocalValue(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	appendConfig(t, repo, "[core]\n\thooksPath = /old\n\thooksPath = /older\n")
	armed := filepath.Join(repo, ".git", "armed")
	if err := os.Mkdir(armed, 0o700); err != nil {
		t.Fatal(err)
	}
	wt := linkedWorktree(t, repo, "")
	g := newGit(t, gittest.GitPath(t), &runs{})
	for _, c := range []struct{ name, root, dir string }{
		{"a folder below the git dir", repo, armed},
		{"the git dir", repo, filepath.Join(repo, ".git")},
		{"from a linked work tree", wt, armed},
	} {
		if err := g.SetHooksPath(ctx, c.root, c.dir); err != nil {
			t.Errorf("SetHooksPath of %s: %v, want it written", c.name, err)
		}
		if got, err := g.ScopeValues(ctx, repo, ScopeLocal, HooksPathKey); err != nil || !slices.Equal(got, []string{c.dir}) {
			t.Errorf("SetHooksPath of %s: the local values are %q, %v, want %q alone", c.name, got, err, c.dir)
		}
	}
}

// TestSetHooksPathOfAnythingButAGitDirFolderWritesNothing: SetHooksPath of a value git would read
// as an option (-c...), of a path not absolute, not clean or holding a newline, is ErrBadPath; of a
// folder outside the git dir, the work tree above it, a link in the git dir to a folder outside it,
// a folder that does not exist, and a file of the git dir, is ErrValue. config is never started to
// write, and the local value is still the one there was.
//
// What it costs when this fails: a caller's bug aims every hook git runs at a folder of another's,
// or a value read as an option sets another key.
func TestSetHooksPathOfAnythingButAGitDirFolderWritesNothing(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	appendConfig(t, repo, "[core]\n\thooksPath = /old\n")
	gitDir := filepath.Join(repo, ".git")
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	rows := []struct {
		name, dir string
		want      error
	}{
		{"a -c value", "-ccore.fsmonitor=/x", ErrBadPath},
		{"a path not absolute", "armed", ErrBadPath},
		{"a path not clean", gitDir + string(os.PathSeparator) + "..", ErrBadPath},
		{"a path holding a newline", gitDir + string(os.PathSeparator) + "a\nb", ErrBadPath},
		{"a folder outside the git dir", t.TempDir(), ErrValue},
		{"the work tree", repo, ErrValue},
		{"a folder that does not exist", filepath.Join(gitDir, "none"), ErrValue},
		{"a file of the git dir", filepath.Join(gitDir, "config"), ErrValue},
	}
	out := filepath.Join(gitDir, "out")
	if err := os.Symlink(t.TempDir(), out); err != nil {
		t.Logf("a link out of the git dir: no link made, so the row is not run: %v", err)
	} else {
		rows = append(rows, struct {
			name, dir string
			want      error
		}{"a link out of the git dir", out, ErrValue})
	}
	for _, c := range rows {
		if err := g.SetHooksPath(ctx, repo, c.dir); !errors.Is(err, c.want) {
			t.Errorf("SetHooksPath of %s: %v, want %v", c.name, err, c.want)
		}
	}
	if slices.Contains(r.verbs(), verbSetHooksPath().Name) {
		t.Errorf("config was started to write: %q", r.verbs())
	}
	if got, err := g.ScopeValues(ctx, repo, ScopeLocal, HooksPathKey); err != nil || !slices.Equal(got, []string{"/old"}) {
		t.Errorf("the local values after are %q, %v, want [\"/old\"]", got, err)
	}
}
