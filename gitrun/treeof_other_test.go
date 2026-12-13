//go:build !windows

package gitrun

import (
	"errors"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// ownerRuns is whether the system keeps a bit git reads as a file's owner's to run, and linksMayFail
// whether os.Symlink may be refused to a test: on this system, yes and no.
const ownerRuns, linksMayFail = true, false

// TestTreeOfRefusesAPieceAfterABackslashGitReadsAsDotGit: on a system whose names may hold a
// backslash, TreeOf of a folder holding a file named a\.git, or a link named a\.gitmodules, is
// ErrGitPath and runs nothing, as git's fsck reads each piece after a backslash; a file a\b is a
// tree.
//
// What it costs when this fails: a tree made on Linux or macOS holds a\.git, which Windows checks
// out as .git below a, and a remote with receive.fsckObjects refuses the push of it.
func TestTreeOfRefusesAPieceAfterABackslashGitReadsAsDotGit(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"x.txt": "x\n"})
	for _, c := range []struct{ files, links map[string]string }{
		{map[string]string{`a\.git`: "x\n"}, nil},
		{map[string]string{"a.txt": "a\n"}, map[string]string{`a\.gitmodules`: "a.txt"}},
	} {
		folder, _ := treeFolder(t, c.files, c.links)
		ran := &runs{}
		g := newGit(t, gittest.GitPath(t), ran)
		if _, err := g.TreeOf(t.Context(), r.dir, folder); !errors.Is(err, ErrGitPath) || len(ran.verbs()) > 0 {
			t.Errorf("TreeOf of %v and links %v: %v, ran %q, want ErrGitPath with nothing run", c.files, c.links, err, ran.verbs())
		}
	}
	folder, _ := treeFolder(t, map[string]string{`a\b`: "b\n"}, nil)
	if _, err := r.g.TreeOf(t.Context(), r.dir, folder); err != nil {
		t.Errorf(`TreeOf of a\b: %v, want a tree`, err)
	}
}
