package gitrun

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdtable/go-files/fileprint"
	"github.com/birdtable/go-files/keep"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
)

// spyStore is go-files' keep store of a Git made with KeepIn, which records each key gitrun puts
// there and the print it puts it with, and fails the test on a Put of a print not settled: gitrun
// offers none (keep would refuse it, and keep nothing). Every Get and Put is keep's own.
type spyStore struct {
	*keep.Store
	t   *testing.T
	mu  sync.Mutex
	put map[string]fileprint.Print
}

func (s *spyStore) Put(key string, val []byte, p fileprint.Print) error {
	if !p.Settled() {
		s.t.Errorf("Put(%q) of a print not settled", key)
	}
	s.mu.Lock()
	s.put[key] = p
	s.mu.Unlock()
	return s.Store.Put(key, val, p)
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

// keepFolder is a folder for a keep store, which KeepIn makes.
func keepFolder(t *testing.T) string { return filepath.Join(t.TempDir(), "kept") }

// spied is a Git made with KeepIn(folder) and WithHome(home), its store watched by a spyStore; on
// a system that keeps nothing the spyStore records nothing.
func spied(t *testing.T, r *runs, home, folder string) (*Git, *spyStore) {
	t.Helper()
	g := newGit(t, gittest.GitPath(t), r, WithHome(home), KeepIn(folder))
	s := &spyStore{t: t, put: map[string]fileprint.Print{}}
	if ks, ok := g.disk.(*keep.Store); ok {
		s.Store = ks
		g.disk = s
	}
	return g, s
}

// keptCall is one read the done-when names, run on a Git in a repository.
type keptCall struct {
	name string
	run  func(t *testing.T, g *Git, repo string) string
}

func keptCalls() []keptCall {
	caller := func(v Verb) func(t *testing.T, g *Git, repo string) string {
		return func(t *testing.T, g *Git, repo string) string {
			t.Helper()
			out, err := g.Run(t.Context(), repo, v, Input{})
			if err != nil {
				t.Fatalf("%s: %v", v.Name, err)
			}
			return string(out)
		}
	}
	return []keptCall{
		{"refs", caller(Verb{Name: "refs", Args: words("for-each-ref", "--format=%(refname) %(objectname) %(symref)", "refs/heads"), Max: maxListing, Objects: true})},
		{"count", caller(Verb{Name: "count", Args: words("rev-list", "--count", "HEAD"), Max: maxStdout, Objects: true})},
		{"common", caller(Verb{Name: "common", Args: words("rev-parse", "--git-common-dir"), Max: maxStdout})},
		{"folder", func(t *testing.T, g *Git, repo string) string {
			t.Helper()
			got, err := g.HasFolder(t.Context(), repo, "HEAD", "d", "e")
			if err != nil {
				t.Fatalf("HasFolder: %v", err)
			}
			return fmt.Sprint(got)
		}},
	}
}

// keptClone is a repository with a folder d and two commits, and a home whose .gitconfig includes
// a file of its own.
func keptClone(t *testing.T) (repo, home string) {
	t.Helper()
	repo = gittest.Repo(t, map[string]string{"a.txt": "a\n", "d/b.txt": "b\n"}, nil)
	hostGit(t, repo, "-c", "user.name=x", "-c", "user.email=x@invalid", "commit", "-q", "--allow-empty", "-m", "two")
	home = t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), "[include]\n\tpath = inc\n", 0o600)
	writeFile(t, filepath.Join(home, "inc"), "[core]\n\tabbrev = 12\n", 0o600)
	return repo, home
}

// fillStore runs every call on a new Git made with KeepIn(folder), and answers what each printed
// and the spyStore of its store.
func fillStore(t *testing.T, folder, repo, home string) (map[string]string, *spyStore) {
	t.Helper()
	g, s := spied(t, &runs{}, home, folder)
	got := map[string]string{}
	for _, c := range keptCalls() {
		got[c.name] = c.run(t, g, repo)
	}
	return got, s
}

// TestKeptAcrossProcesses is the done-when: a new Git with the same store, as a new process is,
// starts no git for for-each-ref, rev-list --count, rev-parse --git-common-dir and HasFolder of an
// unchanged clone but the one git version that Ready reads in each process (the version is not kept
// across processes: a launcher stays the same file while the git it starts changes), and answers
// what the first read; on Windows it keeps nothing, and starts each.
//
// What it costs when this fails: skein status starts every read again in every process, or answers
// a read another process kept wrong.
func TestKeptAcrossProcesses(t *testing.T) {
	repo, home := keptClone(t)
	folder := keepFolder(t)
	settle(t)
	want, _ := fillStore(t, folder, repo, home)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r, WithHome(home), KeepIn(folder))
	for _, c := range keptCalls() {
		if got := c.run(t, g, repo); got != want[c.name] {
			t.Errorf("%s answered %q from the store, and %q live", c.name, got, want[c.name])
		}
	}
	switch started := r.verbs(); {
	case keptHere && !slices.Equal(started, []string{"version"}):
		t.Errorf("a new Git on the same store started %q for an unchanged clone; want [\"version\"]", started)
	case !keptHere && len(started) == 0:
		t.Error("a new Git started nothing on a system that keeps nothing")
	}
}

// TestKeptReadsAgain: each change the done-when names reads again in a new Git on the same store,
// for the reads it changes: a moved ref, a fetch that moved a ref, a checkout, a config change and
// an included config's change.
//
// What it costs when this fails: skein status shows a branch where it was before a commit, a fetch
// or a checkout, or reads under a configuration no longer there.
func TestKeptReadsAgain(t *testing.T) {
	if !keptHere {
		t.Skip("nothing is kept on this system (TestKeptAcrossProcesses)")
	}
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

// TestKeptMissesPerPath is the ruling's miss test per row: every path any kept entry of a read's
// print holds, rewritten, removed, touched (a folder) or made where it is not, reads again in a new
// Git on the same store, for each read whose entries hold it; and a clone where nothing moved
// starts none. The paths are the prints' own, so a path the set gains is tested with no change
// here. The git's own file, outside the clone and the home, is the one path not changed.
//
// What it costs when this fails: a file a read rests on changes, and a kept answer stands over it.
func TestKeptMissesPerPath(t *testing.T) {
	if !keptHere {
		t.Skip("nothing is kept on this system (TestKeptAcrossProcesses)")
	}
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

func verbOf(name string) Verb {
	switch name {
	case "refs":
		return Verb{Name: "refs", Args: words("for-each-ref", "--format=%(refname) %(objectname) %(symref)", "refs/heads"), Max: maxListing, Objects: true}
	case "count":
		return Verb{Name: "count", Args: words("rev-list", "--count", "HEAD"), Max: maxStdout, Objects: true}
	}
	return Verb{Name: "common", Args: words("rev-parse", "--git-common-dir"), Max: maxStdout}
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
		b, err := os.ReadFile(p) //nolint:gosec // G304: a test's own clone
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
	if !keptHere {
		t.Skip("nothing is kept on this system (TestKeptAcrossProcesses)")
	}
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

// TestKeptJunkIsAMiss: a store whose every entry is bytes gitrun never put (decodeResult,
// decodePaths and parseVersion refuse them) answers no read: each runs, with no error, and
// answers what a Git with no store does.
//
// What it costs when this fails: a torn or foreign entry in the store is read as a run's answer.
func TestKeptJunkIsAMiss(t *testing.T) {
	repo, home := keptClone(t)
	settle(t)
	folder := keepFolder(t)
	want, s := fillStore(t, folder, repo, home)
	if keptHere && len(s.put) == 0 {
		t.Fatal("the reads put nothing in the store")
	}
	for key, p := range s.put {
		if err := s.Store.Put(key, []byte("\xffjunk"), p); err != nil {
			t.Fatalf("Put(%q): %v", key, err)
		}
	}
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r, WithHome(home), KeepIn(folder))
	for _, c := range keptCalls() {
		n := len(r.list())
		if got := c.run(t, g, repo); got != want[c.name] {
			t.Errorf("%s answered %q over a junk store; want %q", c.name, got, want[c.name])
		}
		if len(read(r, n)) == 0 {
			t.Errorf("%s started nothing over a junk store", c.name)
		}
	}
}

// TestKeptConcurrentWriters: two Gits on one store, reading the same refs at once, each answer
// what git does, whichever put the entry last.
//
// What it costs when this fails: two skein processes at once leave a torn answer in the store.
func TestKeptConcurrentWriters(t *testing.T) {
	repo, home := keptClone(t)
	settle(t)
	want, _ := fillStore(t, keepFolder(t), repo, home)
	folder := keepFolder(t)
	var wg sync.WaitGroup
	for range 2 {
		g := newGit(t, gittest.GitPath(t), &runs{}, WithHome(home), KeepIn(folder))
		for range 4 {
			wg.Go(func() {
				out, err := g.Run(t.Context(), repo, verbOf("refs"), Input{})
				if err != nil || string(out) != want["refs"] {
					t.Errorf("for-each-ref answered %q, %v; want %q", out, err, want["refs"])
				}
			})
		}
	}
	wg.Wait()
}

// TestKeptShape: the caller reads Run keeps across processes, and those it runs live.
//
// What it costs when this fails: a read whose answer rests on a file the set does not hold (an
// upstream, a worktree's path, a short name looked up six ways) is answered from the store.
func TestKeptShape(t *testing.T) {
	oidHex := strings.Repeat("a", 40)
	rows := []struct {
		rest []string
		refs []string // nil for no keep
	}{
		{[]string{"for-each-ref", "--format=%(refname) %(objectname)", "refs/heads"}, []string{"refs/heads"}},
		{[]string{"for-each-ref", "--format=%(refname:lstrip=2)%00%(*objectname)%(symref:rstrip=1)%%%0a", "refs/heads", "refs/tags"}, []string{"refs/heads", "refs/tags"}},
		{[]string{"for-each-ref", "refs/remotes/origin"}, []string{"refs/remotes/origin"}},
		{[]string{"for-each-ref", "--format=%(refname:short)", "refs/heads"}, nil},
		{[]string{"for-each-ref", "--format=%(upstream)", "refs/heads"}, nil},
		{[]string{"for-each-ref", "--format=%(worktreepath)", "refs/heads"}, nil},
		{[]string{"for-each-ref", "--format=%(HEAD)", "refs/heads"}, nil},
		{[]string{"for-each-ref", "--format=%(*objectname:short)", "refs/heads"}, nil},
		{[]string{"for-each-ref", "--format=%(refname)", "--format=%(refname)", "refs/heads"}, nil},
		{[]string{"for-each-ref", "--format=%(refname", "refs/heads"}, nil},
		{[]string{"for-each-ref", "--format=%q", "refs/heads"}, nil},
		{[]string{"for-each-ref", "--format=%(refname)"}, nil},
		{[]string{"for-each-ref", "heads"}, nil},
		{[]string{"for-each-ref", "refs/heads/*"}, nil},
		{[]string{"for-each-ref", "--sort=-committerdate", "refs/heads"}, nil},
		{[]string{"rev-list", "--count", "HEAD"}, []string{"HEAD"}},
		{[]string{"rev-list", "--count", "--left-right", "refs/heads/a...refs/remotes/origin/a"}, []string{"refs/heads/a", "refs/remotes/origin/a"}},
		{[]string{"rev-list", "--count", "^" + oidHex, "HEAD"}, []string{oidHex, "HEAD"}},
		{[]string{"rev-list", "--count", "refs/heads/a..HEAD"}, []string{"refs/heads/a", "HEAD"}},
		{[]string{"rev-list", "HEAD"}, nil},
		{[]string{"rev-list", "--count"}, nil},
		{[]string{"rev-list", "--count", "main"}, nil},
		{[]string{"rev-list", "--count", "HEAD~1"}, nil},
		{[]string{"rev-list", "--count", "@{u}..HEAD"}, nil},
		{[]string{"rev-list", "--count", "--all"}, nil},
		{[]string{"rev-list", "--count", "HEAD", "--", "a"}, nil},
		{[]string{"rev-parse", "--git-common-dir"}, []string{}},
		{[]string{"rev-parse", "--show-toplevel"}, []string{}},
		{[]string{"rev-parse", "--symbolic-full-name", "HEAD"}, []string{"HEAD"}},
		{[]string{"rev-parse", "--verify", "refs/heads/a"}, []string{"refs/heads/a"}},
		{[]string{"rev-parse", "--verify", "a"}, nil},
		{[]string{"rev-parse", "--abbrev-ref", "HEAD"}, nil},
		{[]string{"rev-parse", "--git-common-dir", "--show-toplevel"}, nil},
		{[]string{"status"}, nil},
		{[]string{"log", "-1", "HEAD"}, nil},
	}
	read := Verb{Name: "read", Max: maxStdout}
	for _, row := range rows {
		refs, ok := keptShape(read, row.rest)
		if ok != (row.refs != nil) || ok && !slices.Equal(refs, row.refs) {
			t.Errorf("keptShape(%q) = %q, %v; want %q", row.rest, refs, ok, row.refs)
		}
	}
	for _, v := range []Verb{{Writes: true}, {Stdin: true}, {Index: true}, {Bare: true}, {Login: true}, {NoHome: true}} {
		if _, ok := keptShape(v, []string{"rev-parse", "--git-common-dir"}); ok {
			t.Errorf("keptShape kept a read of %+v", v)
		}
	}
}

// TestRefsByFiles: the repository formats refSet reads refs of as files, and those it keeps nothing
// for: a reftable repository, a format version gitrun does not know, and any refStorage spelling
// its reading does not take.
//
// What it costs when this fails: a reftable repository's refs, which no loose file holds, are kept
// on prints that never move.
func TestRefsByFiles(t *testing.T) {
	rows := map[string]bool{
		"[core]\n\trepositoryformatversion = 0\n":                                        true,
		"[core]\n\trepositoryformatversion = 1\n[extensions]\n\trefStorage = files\n":    true,
		"[extensions] refstorage = files\n":                                              true,
		"[core]\n\trepositoryformatversion = 1\n[extensions]\n\trefStorage = reftable\n": false,
		"[extensions]\n\tREFSTORAGE = Reftable\n":                                        false,
		"[extensions]\n\trefStorage = \"files\"\n":                                       false,
		"[extensions \"x\"]\n\trefStorage = files\n":                                     false,
		"[extensions]\n\trefStorage = fi\\\nles\n":                                       false,
		"[core]\n\trepositoryformatversion = 2\n":                                        false,
		"[core\n": false,
	}
	dir := t.TempDir()
	for text, want := range rows {
		p := filepath.Join(dir, "config")
		writeFile(t, p, text, 0o600)
		if got := refsByFiles(p); got != want {
			t.Errorf("refsByFiles(%q) = %v; want %v", text, got, want)
		}
	}
	if !refsByFiles(filepath.Join(dir, "none")) {
		t.Error("refsByFiles of no config = false; want true (format 0)")
	}
}

// TestRefFiles: the files a name rests on, and the names refFiles cannot follow.
//
// What it costs when this fails: a ref that lives in a worktree's git dir, behind a symbolic ref,
// or under a prefix's folder moves no file of the set.
func TestRefFiles(t *testing.T) {
	gitDir, common := t.TempDir(), t.TempDir()
	oidHex := strings.Repeat("b", 40)
	writeFile(t, filepath.Join(common, "refs", "heads", "a"), oidHex+"\n", 0o600)
	writeFile(t, filepath.Join(common, "refs", "heads", "x", "y"), "ref: refs/tags/t\n", 0o600)
	writeFile(t, filepath.Join(gitDir, "HEAD"), "ref: refs/heads/a\n", 0o600)
	writeFile(t, filepath.Join(gitDir, "refs", "bisect", "bad"), oidHex+"\n", 0o600)
	got, ok := refFiles(gitDir, common, "HEAD")
	want := []string{filepath.Join(gitDir, "HEAD"), filepath.Join(common, "refs", "heads", "a")}
	if !ok || !slices.Equal(got, want) {
		t.Errorf("refFiles(HEAD) = %q, %v; want %q", got, ok, want)
	}
	if got, ok := refFiles(gitDir, common, "refs/bisect/bad"); !ok || !slices.Equal(got, []string{filepath.Join(gitDir, "refs", "bisect", "bad")}) {
		t.Errorf("refFiles(refs/bisect/bad) = %q, %v; want the worktree's own", got, ok)
	}
	got, ok = refFiles(gitDir, common, "refs/heads")
	want = []string{
		filepath.Join(common, "refs", "heads"), filepath.Join(common, "refs", "heads", "a"),
		filepath.Join(common, "refs", "heads", "x"), filepath.Join(common, "refs", "heads", "x", "y"),
		filepath.Join(common, "refs", "tags", "t"),
	}
	if !ok || !slices.Equal(got, want) {
		t.Errorf("refFiles(refs/heads) = %q, %v; want %q", got, ok, want)
	}
	for i := range maxSymrefs + 1 {
		writeFile(t, filepath.Join(common, "refs", "chain", fmt.Sprint(i)), fmt.Sprintf("ref: refs/chain/%d\n", i+1), 0o600)
	}
	if _, ok := refFiles(gitDir, common, "refs/chain/1"); !ok {
		t.Errorf("refFiles followed no chain of %d symbolic refs", maxSymrefs)
	}
	if _, ok := refFiles(gitDir, common, "refs/chain/0"); ok {
		t.Errorf("refFiles followed a chain of %d symbolic refs", maxSymrefs+1)
	}
	writeFile(t, filepath.Join(common, "refs", "odd", "junk"), "not a ref\n", 0o600)
	writeFile(t, filepath.Join(common, "refs", "odd2", "far"), "ref: main\n", 0o600)
	mustLink(t, filepath.Join(common, "refs", "heads", "a"), filepath.Join(common, "refs", "link"))
	for _, name := range []string{"refs/odd/junk", "refs/odd", "refs/odd2/far", "refs/link"} {
		if got, ok := refFiles(gitDir, common, name); ok {
			t.Errorf("refFiles(%s) = %q; want no keep", name, got)
		}
	}
}

// TestKeptDecode: decodeResult and decodePaths take what encodeResult and encodePaths put and
// nothing else.
//
// What it costs when this fails: an entry of another layout, or a torn one, is read as an answer.
func TestKeptDecode(t *testing.T) {
	res := proc.Result{Code: 1, Stdout: []byte("out"), Stderr: []byte("")}
	if got, err := decodeResult(encodeResult(res)); err != nil || got.Code != 1 || string(got.Stdout) != "out" {
		t.Errorf("decodeResult(encodeResult) = %+v, %v", got, err)
	}
	b := encodeResult(res)
	for _, bad := range [][]byte{nil, b[:len(b)-1], append(bytes.Clone(b), 0), encodeResult(proc.Result{Code: 2})} {
		if _, err := decodeResult(bad); err == nil {
			t.Errorf("decodeResult(%q) took it", bad)
		}
	}
	paths := []string{"/a", "/b"}
	if got, err := decodePaths(encodePaths(paths)); err != nil || !slices.Equal(got, paths) {
		t.Errorf("decodePaths(encodePaths) = %q, %v", got, err)
	}
	for _, bad := range [][]string{{"/b", "/a"}, {"/a", "/a"}, {"a"}, {"/a/../b"}} {
		if _, err := decodePaths(encodePaths(bad)); err == nil {
			t.Errorf("decodePaths took %q", bad)
		}
	}
}

func FuzzDecodeResult(f *testing.F) {
	f.Add(encodeResult(proc.Result{Code: 0, Stdout: []byte("x\n")}))
	f.Fuzz(func(t *testing.T, b []byte) {
		res, err := decodeResult(b)
		if err != nil {
			return
		}
		if !bytes.Equal(encodeResult(res), b) {
			t.Errorf("decodeResult(%q) took bytes encodeResult does not give", b)
		}
	})
}

func FuzzDecodePaths(f *testing.F) {
	f.Add(encodePaths([]string{"/a", "/b"}))
	f.Fuzz(func(t *testing.T, b []byte) {
		paths, err := decodePaths(b)
		if err != nil {
			return
		}
		if !bytes.Equal(encodePaths(paths), b) {
			t.Errorf("decodePaths(%q) took bytes encodePaths does not give", b)
		}
	})
}

// read is the verbs r saw after its first n but git version, which Ready reads once in each Git
// and is not kept across processes: a start of it says nothing of whether a read was kept.
func read(r *runs, n int) []string {
	return slices.DeleteFunc(since(r, n), func(v string) bool { return v == "version" })
}

// TestKeepInRefuses: New refuses KeepIn of a path that is not absolute and clean, or holds a
// control character, and, where a Git keeps, a folder an entry in which could be another
// account's: one open to its group, or a link to a folder (keep.ErrNotTrusted). A missing folder is
// made, mode 0700.
//
// What it costs when this fails: skein status reads an answer another account wrote in a folder
// it could write, or keeps reads in a folder no one named.
func TestKeepInRefuses(t *testing.T) {
	for _, folder := range []string{"", "kept", t.TempDir() + string(filepath.Separator) + ".." + string(filepath.Separator) + "kept", filepath.Join(t.TempDir(), "k\nept")} {
		if _, err := New(gittest.GitPath(t), KeepIn(folder)); !errors.Is(err, errBadPath) {
			t.Errorf("New(KeepIn(%q)): %v, want errBadPath", folder, err)
		}
	}
	made := keepFolder(t)
	newGit(t, gittest.GitPath(t), &runs{}, KeepIn(made))
	if !keptHere {
		return
	}
	if fi, err := os.Lstat(made); err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Errorf("KeepIn made %s as %v, %v; want a folder of mode 0700", made, fi, err)
	}
	open := t.TempDir()
	if err := os.Chmod(open, 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(made, link); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{open, link} {
		if _, err := New(gittest.GitPath(t), KeepIn(folder)); !errors.Is(err, keep.ErrNotTrusted) {
			t.Errorf("New(KeepIn(%q)): %v, want keep.ErrNotTrusted", folder, err)
		}
	}
}
