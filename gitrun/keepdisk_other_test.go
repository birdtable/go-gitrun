//go:build !windows

package gitrun

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestKeptReadsAgain: each change the done-when names reads again in a new Git on the same store,
// for the reads it changes: a moved ref, a fetch that moved a ref, a checkout, a config change and
// an included config's change.
//
// What it costs when this fails: skein status shows a branch where it was before a commit, a fetch
// or a checkout, or reads under a configuration no longer there.
func TestKeptReadsAgain(t *testing.T) {
	all := []string{"refs", "count", "common", "folder"}
	rows := []struct {
		name   string
		change func(t *testing.T, repo, home, other string)
		reads  []string
	}{
		{"a moved ref", func(t *testing.T, repo, _, _ string) {
			hostGit(t, repo, "update-ref", "HEAD", "HEAD~1")
		}, []string{"refs", "count", "folder"}},
		{"a fetch that moved a ref", func(t *testing.T, repo, _, other string) {
			hostGit(t, other, "-c", "user.name=x", "-c", "user.email=x@invalid", "commit", "-q", "--allow-empty", "-m", "three")
			hostGit(t, repo, "fetch", "-q", other, "+HEAD:refs/heads/fetched")
		}, []string{"refs"}},
		{"a checkout", func(t *testing.T, repo, _, _ string) {
			hostGit(t, repo, "checkout", "-q", "--detach", "HEAD~1")
		}, all},
		{"a config change", func(t *testing.T, repo, _, _ string) {
			hostGit(t, repo, "config", "core.abbrev", "10")
		}, all},
		{"an included config's change", func(t *testing.T, _, home, _ string) {
			writeFile(t, filepath.Join(home, "inc"), "[core]\n\tabbrev = 11\n", 0o600)
		}, all},
	}
	type made struct{ repo, home, other string }
	clones := make([]made, len(rows))
	for i := range rows {
		repo, home := keptClone(t)
		other := gittest.Repo(t, map[string]string{"o.txt": "o\n"}, nil)
		hostGit(t, repo, "fetch", "-q", other, "+HEAD:refs/heads/fetched")
		clones[i] = made{repo, home, other}
	}
	settle(t)
	for i, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			c := clones[i]
			folder := keepFolder(t)
			fillStore(t, folder, c.repo, c.home)
			row.change(t, c.repo, c.home, c.other)
			r := &runs{}
			g := newGit(t, gittest.GitPath(t), r, WithHome(c.home), KeepIn(folder))
			for _, call := range keptCalls() {
				n := len(r.list())
				call.run(t, g, c.repo)
				if slices.Contains(row.reads, call.name) && len(read(r, n)) == 0 {
					t.Errorf("%s after %s: answered from the store, with no git started", call.name, row.name)
				}
			}
		})
	}
}
