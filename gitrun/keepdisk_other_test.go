//go:build !windows

package gitrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestKeptReadsAgain: each change the done-when names reads again in a new Git on the same store,
// for the reads it changes: a moved ref, a fetch that moved a ref, a checkout, a config change and
// an included config's change.
//
// What it costs when this fails: skein status shows a branch where it was before a commit, a fetch
// or a checkout, or reads under a configuration no longer there.
func TestKeptReadsAgain(t *testing.T) {
	t.Parallel()
	all := []string{"refs", "count", "common", "folder"}
	rows := []struct {
		name   string
		change func(t *testing.T, repo, home, other string)
		reads  []string
	}{
		{"a moved ref", func(t *testing.T, repo, _, _ string) {
			t.Helper()
			hostGit(t, repo, "update-ref", "HEAD", "HEAD~1")
		}, []string{"refs", "count", "folder"}},
		{"a fetch that moved a ref", func(t *testing.T, repo, _, other string) {
			t.Helper()
			hostGit(t, other, "-c", "user.name=x", "-c", "user.email=x@invalid", "commit", "-q", "--allow-empty", "-m", "three")
			hostGit(t, repo, "fetch", "-q", other, "+HEAD:refs/heads/fetched")
		}, []string{"refs"}},
		{"a checkout", func(t *testing.T, repo, _, _ string) {
			t.Helper()
			hostGit(t, repo, "checkout", "-q", "--detach", "HEAD~1")
		}, all},
		{"a config change", func(t *testing.T, repo, _, _ string) {
			t.Helper()
			hostGit(t, repo, "config", "core.abbrev", "10")
		}, all},
		{"an included config's change", func(t *testing.T, _, home, _ string) {
			t.Helper()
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
			t.Parallel()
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

// TestKeptMissesPerPath is the ruling's miss test per row: every path any kept entry of a read's
// print holds, rewritten, removed, touched (a folder) or made where it is not, reads again in a new
// Git on the same store, for each read whose entries hold it; and a clone where nothing moved
// starts none. The paths are the prints' own, so a path the set gains is tested with no change
// here. The git's own file, outside the clone and the home, is the one path not changed.
//
// What it costs when this fails: a file a read rests on changes, and a kept answer stands over it.
func TestKeptMissesPerPath(t *testing.T) {
	t.Parallel()
	probeRepo, probeHome := keptClone(t)
	settle(t)
	held := map[string][]string{} // a path, relative to "repo/" or "home/", and the reads that hold it
	for _, c := range keptCalls() {
		g, s := spied(t, &runs{}, probeHome, keepFolder(t))
		c.run(t, g, probeRepo)
		for _, p := range s.paths() {
			rel, ok := relTo(p, probeRepo, probeHome)
			if !ok {
				if p != gittest.GitPath(t) {
					t.Errorf("%s's print holds %s, outside the clone and the home, and not the git", c.name, p)
				}
				continue
			}
			held[rel] = append(held[rel], c.name)
		}
	}
	type row struct{ rel, how string }
	var rows []row
	for rel := range held {
		fi, err := os.Lstat(abs(rel, probeRepo, probeHome))
		switch {
		case errors.Is(err, os.ErrNotExist):
			rows = append(rows, row{rel, "made"})
		case err != nil:
			t.Fatal(err)
		case fi.IsDir():
			rows = append(rows, row{rel, "touched"})
		default:
			rows = append(rows, row{rel, "rewritten"}, row{rel, "removed"})
		}
	}
	rows = append(rows, row{"", "nothing moved"})
	slices.SortFunc(rows, func(a, b row) int { return strings.Compare(a.rel+a.how, b.rel+b.how) })
	for _, want := range []string{"repo/.git/packed-refs", "repo/.git/shallow", "repo/.git/objects/info/alternates", "repo/.git/reftable", "repo/.git/HEAD", "repo/.git/config", "home/inc"} {
		if _, ok := held[want]; !ok {
			t.Errorf("no print holds %s", want)
		}
	}
	type made struct{ repo, home string }
	clones := make([]made, len(rows))
	for i := range rows {
		clones[i].repo, clones[i].home = keptClone(t)
	}
	settle(t)
	for i, w := range rows {
		t.Run(w.how+" "+w.rel, func(t *testing.T) {
			t.Parallel()
			c := clones[i]
			folder := keepFolder(t)
			fillStore(t, folder, c.repo, c.home)
			if w.rel != "" {
				move(t, abs(w.rel, c.repo, c.home), w.how)
			}
			r := &runs{}
			g := newGit(t, gittest.GitPath(t), r, WithHome(c.home), KeepIn(folder))
			for _, call := range keptCalls() {
				n := len(r.list())
				_ = runQuiet(t, call, g, c.repo)
				started := len(read(r, n)) > 0
				switch {
				case w.rel == "" && started:
					t.Errorf("%s started %q with nothing moved", call.name, read(r, n))
				case slices.Contains(held[w.rel], call.name) && !started:
					t.Errorf("%s answered from the store with %s %s", call.name, w.rel, w.how)
				}
			}
		})
	}
}

// runQuiet runs call where a changed file may make git fail: the test asks only whether git started.
func runQuiet(t *testing.T, call keptCall, g *Git, repo string) error {
	t.Helper()
	if call.name == "folder" {
		_, err := g.HasFolder(t.Context(), repo, "HEAD", "d", "e")
		return err
	}
	_, err := g.Run(t.Context(), repo, verbOf(call.name), Input{})
	return err
}

func relTo(p, repo, home string) (string, bool) {
	if rest, ok := strings.CutPrefix(p, repo+string(filepath.Separator)); ok {
		return "repo/" + filepath.ToSlash(rest), true
	}
	if rest, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
		return "home/" + filepath.ToSlash(rest), true
	}
	return "", false
}

func abs(rel, repo, home string) string {
	if rest, ok := strings.CutPrefix(rel, "repo/"); ok {
		return filepath.Join(repo, filepath.FromSlash(rest))
	}
	return filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(rel, "home/")))
}

// move changes p as how says: made where it is not, a folder touched, or a file rewritten with
// the bytes it holds, or removed.
func move(t *testing.T, p, how string) {
	t.Helper()
	switch how {
	case "made":
		writeFile(t, p, "", 0o600)
	case "touched":
		now := time.Now()
		if err := os.Chtimes(p, now, now); err != nil {
			t.Fatal(err)
		}
	case "rewritten":
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	case "removed":
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
}

// TestKeptNothingUnsettled: a read whose files changed inside fileprint's window keeps nothing,
// in the store (gitrun puts no print not settled, which spyStore fails, and keep keeps nothing of one): the configuration is settled, so its
// set is kept, and a ref moved just before the reads leaves each read of refs to run again in a new
// Git.
//
// What it costs when this fails: a ref written in the same tick as the read leaves the old answer
// kept under a print that cannot tell it moved.
func TestKeptNothingUnsettled(t *testing.T) {
	t.Parallel()
	repo, home := keptClone(t)
	settle(t)
	hostGit(t, repo, "update-ref", "HEAD", "HEAD~1")
	folder := keepFolder(t)
	fillStore(t, folder, repo, home)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r, WithHome(home), KeepIn(folder))
	for _, call := range keptCalls() {
		n := len(r.list())
		call.run(t, g, repo)
		if call.name != "common" && len(read(r, n)) == 0 {
			t.Errorf("%s of a ref moved just before it was kept", call.name)
		}
	}
}

// TestKeptPerWorktreeFolder: a for-each-ref of refs/bisect, refs/worktree or refs/rewritten in a
// linked worktree is kept on that worktree's own folder, as git lists it there: a ref made there
// (as git bisect bad makes refs/bisect/bad) reads again in a new Git on the same store.
//
// What it costs when this fails: a git bisect in a linked worktree leaves the list it had before
// kept, and the next process answers it.
func TestKeptPerWorktreeFolder(t *testing.T) {
	t.Parallel()
	type made struct{ tree, home string }
	folders := []string{"refs/bisect", "refs/worktree", "refs/rewritten"}
	trees := make([]made, len(folders))
	for i := range folders {
		repo, home := keptClone(t)
		tree := filepath.Join(t.TempDir(), "tree")
		hostGit(t, repo, "worktree", "add", "-q", "--detach", "--", tree)
		trees[i] = made{tree, home}
	}
	settle(t)
	for i, prefix := range folders {
		t.Run(prefix, func(t *testing.T) {
			t.Parallel()
			c := trees[i]
			v := Verb{Name: "listed", Args: words("for-each-ref", "--format=%(refname) %(objectname)", prefix), Max: maxListing, Objects: true}
			folder := keepFolder(t)
			list := func() (string, bool) {
				t.Helper()
				r := &runs{}
				g := newGit(t, gittest.GitPath(t), r, WithHome(c.home), KeepIn(folder))
				out, err := g.Run(t.Context(), c.tree, v, Input{})
				if err != nil {
					t.Fatalf("for-each-ref %s: %v", prefix, err)
				}
				return string(out), len(read(r, 0)) > 0
			}
			list()
			if _, started := list(); started {
				t.Fatalf("for-each-ref %s in a linked worktree was not kept", prefix)
			}
			hostGit(t, c.tree, "update-ref", prefix+"/bad", "HEAD")
			got, started := list()
			if !started {
				t.Errorf("for-each-ref %s answered from the store after %s/bad was made in the worktree", prefix, prefix)
			}
			if !strings.Contains(got, prefix+"/bad ") {
				t.Errorf("for-each-ref %s answered %q; want %s/bad listed", prefix, got, prefix)
			}
		})
	}
}

// paths is every path a print gitrun put holds.
func (s *spyStore) paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []string
	for _, p := range s.put {
		all = append(all, p.Paths()...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// TestKeptByVersion: a store filled through a launcher whose git read one version answers a new Git
// that reads the same version from it, and nothing to one that reads another: each read starts
// again. The launcher's file, which every print holds, does not move; the key holds the version.
//
// What it costs when this fails: a git upgraded behind /usr/bin/git answers from what the old git
// read, as an include whose condition only one of them takes.
func TestKeptByVersion(t *testing.T) {
	t.Parallel()
	repo, home := keptClone(t)
	dir := t.TempDir()
	line, launcher := filepath.Join(dir, "version"), filepath.Join(dir, "git")
	writeFile(t, line, "git version 2.98.0\n", 0o600)
	writeFile(t, launcher, fmt.Sprintf("#!/bin/sh\nfor a; do [ \"$a\" = version ] && exec cat '%s'; done\nexec '%s' \"$@\"\n", line, gittest.GitPath(t)), 0o700)
	settle(t)
	folder := keepFolder(t)
	g := newGit(t, launcher, &runs{}, WithHome(home), KeepIn(folder))
	for _, c := range keptCalls() {
		c.run(t, g, repo)
	}
	for _, v := range []string{"2.98.0", "2.99.0"} {
		writeFile(t, line, "git version "+v+"\n", 0o600)
		r := &runs{}
		g := newGit(t, launcher, r, WithHome(home), KeepIn(folder))
		for _, c := range keptCalls() {
			n := len(r.list())
			c.run(t, g, repo)
			switch started := len(read(r, n)) > 0; {
			case v == "2.98.0" && started:
				t.Errorf("%s started %q through the version that filled the store", c.name, read(r, n))
			case v == "2.99.0" && !started:
				t.Errorf("%s answered from a store git %s filled, through git %s", c.name, "2.98.0", v)
			}
		}
	}
}

// againAfter runs each call in dir on a Git made with KeepIn, applies change, and fails for each
// call that then answers without starting git, on a new Git on the same store (kept across
// processes) or on the first Git (kept in the process). Each Git reads the version first (Ready),
// as a process does before its first read of objects, so even a call that reads none may be kept
// on disk.
func againAfter(t *testing.T, home, dir string, calls []keptCall, change func()) {
	t.Helper()
	folder := keepFolder(t)
	r, fresh := &runs{}, &runs{}
	ready := func(g *Git) *Git {
		t.Helper()
		if err := g.Ready(t.Context(), dir); err != nil {
			t.Fatalf("Ready: %v", err)
		}
		return g
	}
	g := ready(newGit(t, gittest.GitPath(t), r, WithHome(home), KeepIn(folder)))
	for _, c := range calls {
		c.run(t, g, dir)
	}
	change()
	for _, h := range []struct {
		name string
		g    *Git
		r    *runs
	}{{"a new Git", ready(newGit(t, gittest.GitPath(t), fresh, WithHome(home), KeepIn(folder))), fresh}, {"the same Git", g, r}} {
		for _, c := range calls {
			n := len(h.r.list())
			c.run(t, h.g, dir)
			// HasFolder tells a missing name's cause by is-shallow, which it runs live: not the read kept.
			if len(slices.DeleteFunc(read(h.r, n), func(v string) bool { return v == "is-shallow" })) == 0 {
				t.Errorf("%s answered %s without starting git after the change", h.name, c.name)
			}
		}
	}
}

// TestKeptNotEmptyDotGit: in a folder sub of a repository's work tree whose .git is an empty
// folder, which git passes over to answer from the repository above, nothing is kept: a branch
// moved in the repository above reads again, in the process and across processes.
//
// What it costs when this fails: under a container mount or a failed init, every process answers
// the parent repository's refs and configuration as they were when the store was filled.
func TestKeptNotEmptyDotGit(t *testing.T) {
	t.Parallel()
	repo, home := keptClone(t)
	sub := filepath.Join(repo, "sub")
	if err := os.MkdirAll(filepath.Join(sub, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	settle(t)
	againAfter(t, home, sub, keptCalls(), func() { hostGit(t, repo, "update-ref", "HEAD", "HEAD~1") })
}

// TestKeptByEveryLookup: a kept read of a full name rests on every name git looks it up as, as
// gitrevisions' rules try each for any name: with no refs/heads/x, a rev-parse --verify of it that
// git answers from refs/tags/refs/heads/x, and a HasFolder of refs/heads/y that git answers as
// missing, each read again once that other ref moves or is made.
//
// What it costs when this fails: a tag named like a branch moves, and every process answers the
// object it named before.
func TestKeptByEveryLookup(t *testing.T) {
	t.Parallel()
	repo, home := keptClone(t)
	hostGit(t, repo, "update-ref", "refs/tags/refs/heads/x", "HEAD~1")
	settle(t)
	verify := Verb{Name: "verify", Args: words("rev-parse", "--verify", "refs/heads/x"), Max: maxStdout, Objects: true}
	calls := []keptCall{
		{"rev-parse --verify refs/heads/x", func(t *testing.T, g *Git, repo string) string {
			t.Helper()
			out, err := g.Run(t.Context(), repo, verify, Input{})
			if err != nil {
				t.Fatalf("rev-parse --verify refs/heads/x: %v", err)
			}
			return string(out)
		}},
		{"HasFolder of refs/heads/y", func(t *testing.T, g *Git, repo string) string {
			t.Helper()
			got, err := g.HasFolder(t.Context(), repo, "refs/heads/y", "d")
			return fmt.Sprint(got, err)
		}},
	}
	againAfter(t, home, repo, calls, func() {
		hostGit(t, repo, "update-ref", "refs/tags/refs/heads/x", "HEAD")
		hostGit(t, repo, "update-ref", "refs/tags/refs/heads/y", "HEAD")
	})
}

// TestKeptNotByName: a caller's Verb that takes the name of one of gitrun's own kept reads is kept
// only in keptShape's forms, never by the name: a rev-parse of a branch named "git-dir" reads again
// once the branch moves, in the process and across processes.
//
// What it costs when this fails: a caller's read under a name gitrun keeps answers a branch where it
// was, in every process, and the caller's environment is written into the store.
func TestKeptNotByName(t *testing.T) {
	t.Parallel()
	repo, home := keptClone(t)
	hostGit(t, repo, "update-ref", "refs/heads/main", "HEAD")
	settle(t)
	v := Verb{Name: "git-dir", Args: []Arg{Word("rev-parse"), Word("refs/heads/main")}, Max: 1024}
	call := keptCall{"a caller's git-dir", func(t *testing.T, g *Git, repo string) string {
		t.Helper()
		out, err := g.Run(t.Context(), repo, v, Input{})
		if err != nil {
			t.Fatalf("rev-parse refs/heads/main: %v", err)
		}
		return string(out)
	}}
	againAfter(t, home, repo, []keptCall{call}, func() { hostGit(t, repo, "update-ref", "refs/heads/main", "HEAD~1") })
}
