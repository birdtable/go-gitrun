package gitrun

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
)

// workCalls is what each call that makes a folder of its own reads, one place for them all.
type workCalls struct {
	repo   string // excludedRepo's, with a remote named origin
	folder string // TreeOf's
	config string // HookKeys' file
	url    string // RemoteRefsOf's
}

// newWorkCalls plants them. It takes no folder of the system's from then on.
func newWorkCalls(t *testing.T) workCalls {
	t.Helper()
	url, _, _, _ := refsURL(t)
	c := workCalls{repo: excludedRepo(t).dir, folder: t.TempDir(), config: filepath.Join(t.TempDir(), "config"), url: url}
	gittest.AddRemote(t, c.repo, "origin", url)
	gittest.Write(t, c.folder, map[string]string{"a.txt": "a\n", "d/b.txt": "b\n"})
	writeFile(t, c.config, "[hook \"x\"]\n\tcommand = /bin/a\n", 0o600)
	return c
}

// answers is what each call answers on g, by its name, and fails the test on an error.
func (c workCalls) answers(t *testing.T, g *Git) map[string]any {
	t.Helper()
	got := map[string]any{}
	keep := func(name string, v any, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		got[name] = v
	}
	tree, err := g.TreeOf(t.Context(), c.repo, c.folder)
	keep("TreeOf", tree, err)
	left, err := g.Excluded(t.Context(), c.repo, "", [][]byte{[]byte("*.txt\n"), []byte("/rules\n")}, true)
	keep("Excluded", left, err)
	keys, err := g.HookKeys(t.Context(), c.config)
	keep("HookKeys", keys, err)
	of, err := g.RemoteRefsOf(t.Context(), c.url, Transport{Transports: []string{"file"}}, AllRefs())
	keep("RemoteRefsOf", of, err)
	refs, err := g.RemoteRefs(t.Context(), c.repo, "origin", AllRefs())
	keep("RemoteRefs", refs, err)
	var tar bytes.Buffer
	err = g.Archive(t.Context(), c.repo, "HEAD", &tar, maxStream)
	keep("Archive", tar.String(), err)
	return got
}

// sameAnswers fails the test for each call whose answer on a Git of WorkIn is not g's.
func sameAnswers(t *testing.T, got, want map[string]any) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if !reflect.DeepEqual(got[name], want[name]) {
			t.Errorf("%s with WorkIn answers %.300q, and %.300q without", name, got[name], want[name])
		}
	}
}

// workIn is g.WorkIn(folder), which the test knows is taken.
func workIn(t *testing.T, g *Git, folder string) *Git {
	t.Helper()
	w, err := g.WorkIn(folder)
	if err != nil {
		t.Fatalf("WorkIn(%q): %v", folder, err)
	}
	return w
}

// names is the names in folder.
func names(t *testing.T, folder string) []string {
	t.Helper()
	in, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(in))
	for i, e := range in {
		out[i] = e.Name()
	}
	return out
}

// TestWorkInRefusesAFolderItCannotUse: WorkIn of an empty path, a relative one and one that is not
// clean is an ErrBadPath, and of a missing folder, a file, a link to a folder and a folder whose
// name holds the character that parts a list of paths an ErrValue; a missing one matches
// fs.ErrNotExist too. Each answers no Git, and starts no git.
//
// What it costs when this fails: a caller's work folder, swapped for a link, has gitrun copy a tree
// where another account reads it, or a run at a folder git was told no ceiling for reads the
// configuration of a repository above it.
func TestWorkInRefusesAFolderItCannotUse(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	parted := at("a" + string(filepath.ListSeparator) + "b")
	for _, p := range []string{at("folder"), parted} {
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, at("file"), "x\n", 0o600)
	rows := []struct {
		name, folder string
		want         error
	}{
		{"an empty path", "", ErrBadPath},
		{"a relative path", "folder", ErrBadPath},
		{"a path not clean", dir + string(filepath.Separator) + "." + string(filepath.Separator) + "folder", ErrBadPath},
		{"a missing folder", at("missing"), ErrValue},
		{"a missing folder, by its cause", at("missing"), fs.ErrNotExist},
		{"a file", at("file"), ErrValue},
		{"a name that parts a list of paths", parted, ErrValue},
	}
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r)
	t.Cleanup(func() {
		if ran := r.verbs(); ran != nil {
			t.Errorf("the refused folders started %q, want no git", ran)
		}
	})
	for _, c := range rows {
		if w, err := g.WorkIn(c.folder); w != nil || !errors.Is(err, c.want) {
			t.Errorf("WorkIn of %s: %v, %v, want no Git and %v", c.name, w, err, c.want)
		}
	}
	t.Run("a link", func(t *testing.T) {
		t.Parallel()
		testenv.Link(t, at("folder"), at("link"))
		if w, err := g.WorkIn(at("link")); w != nil || !errors.Is(err, ErrValue) {
			t.Errorf("WorkIn of a link to a folder: %v, %v, want no Git and an ErrValue", w, err)
		}
	})
}

// TestWorkInTakesAFolderBehindALinkedParent: WorkIn takes a folder reached through a link above it,
// and each call answers there as without WorkIn, though the folder's real place is in a repository
// whose configuration no git can read: the ceiling, named through the link, still holds.
// On macOS each folder this package's tests give WorkIn is behind the system's own link, /var, too.
//
// What it costs when this fails: on macOS, whose temporary folder is behind a link, no caller can
// give a folder in it; or a run there reads the repository above.
func TestWorkInTakesAFolderBehindALinkedParent(t *testing.T) {
	t.Parallel()
	c := newWorkCalls(t)
	outer := outerRepo(t, "[broken\n")
	if err := os.Mkdir(filepath.Join(outer, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	via := filepath.Join(t.TempDir(), "via")
	testenv.Link(t, outer, via)
	g := newGit(t, gittest.GitPath(t), &runs{}, WithHome(t.TempDir()))
	work := filepath.Join(via, "work")
	sameAnswers(t, c.answers(t, workIn(t, g, work)), c.answers(t, g))
	if left := names(t, work); len(left) != 0 {
		t.Errorf("the calls left %q in the work folder", left)
	}
}

// outerRepo is a repository whose .gitignore leaves out everything but itself and whose configuration
// ends in config.
func outerRepo(t *testing.T, config string) string {
	t.Helper()
	dir := gittest.Repo(t, map[string]string{".gitignore": "*\n!.gitignore\n"}, nil)
	appendConfig(t, dir, config)
	return dir
}

// TestWorkInInARepositoryAnswersTheSame: with a work folder inside a repository that ignores every
// file there, and whose configuration no git can read, or names a hook and a clean and a smudge filter,
// each call answers as without WorkIn; and each run at a folder of gitrun's own there has the parent
// of that folder as its GIT_CEILING_DIRECTORIES, but git version, which looks for no repository.
//
// What it costs when this fails: a caller whose work folder is in a checkout gets another answer, or
// none, by what that checkout's configuration says, or runs a program it names.
func TestWorkInInARepositoryAnswersTheSame(t *testing.T) {
	t.Parallel()
	for name, config := range map[string]string{
		"unreadable": "[broken\n",
		"a hook and filters": "[hook \"x\"]\n\tcommand = exit 1\n\tevent = post-index-change\n\tevent = reference-transaction\n" +
			"[filter \"x\"]\n\tclean = exit 1\n\tsmudge = exit 1\n\trequired = true\n[core]\n\tignoreCase = true\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newWorkCalls(t)
			work := filepath.Join(outerRepo(t, config), "work")
			if err := os.Mkdir(work, 0o700); err != nil {
				t.Fatal(err)
			}
			r := &runs{}
			g := newGit(t, gittest.GitPath(t), r, WithHome(t.TempDir()))
			want := c.answers(t, g)
			n := len(r.list())
			sameAnswers(t, c.answers(t, workIn(t, g, work)), want)
			var below int
			for _, x := range r.list()[n:] {
				if !strings.HasPrefix(x.Dir, work+string(filepath.Separator)) || x.Verb == "version" {
					continue
				}
				below++
				if ceiling := "GIT_CEILING_DIRECTORIES=" + filepath.Dir(x.Dir); !slices.Contains(x.Env, ceiling) {
					t.Errorf("%s ran at %s without %s", x.Verb, x.Dir, ceiling)
				}
			}
			if below == 0 {
				t.Error("no run was at a folder in the work folder")
			}
			if left := names(t, work); len(left) != 0 {
				t.Errorf("the calls left %q in the work folder", left)
			}
		})
	}
}

// copied is what the process TestWorkInHoldsWhatAKilledProcessLeaves kills prints once TreeOf made
// its copies.
const copied = "TreeOf made its copies"

// killAt ends a run, by its context, at the first output that holds copied.
type killAt struct {
	end context.CancelFunc
	got bytes.Buffer
}

func (k *killAt) Write(p []byte) (int, error) {
	k.got.Write(p)
	if bytes.Contains(k.got.Bytes(), []byte(copied)) {
		k.end()
	}
	return len(p), nil
}

// TestWorkInHoldsWhatAKilledProcessLeaves: a process killed inside TreeOf, once its copies are made,
// leaves one folder, TreeOf's with the copies in it, in the folder WorkIn was given, and none of
// gitrun's in its temporary folder. The process is this test in a run of its own at that folder,
// which says when it is there and waits; go-proc kills it, by the end of the run's context.
//
// What it costs when this fails: a killed run leaves a copy of a person's work tree where the
// caller's sweep of its own work folder never looks.
func TestWorkInHoldsWhatAKilledProcessLeaves(t *testing.T) {
	t.Parallel()
	const name, killed = "TestWorkInHoldsWhatAKilledProcessLeaves", "killed-in-treeof"
	at, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(at) == killed {
		repo := gittest.Repo(t, map[string]string{"r.txt": "r\n"}, nil)
		folder, _ := treeFolder(t, map[string]string{"a.txt": "a\n"}, nil)
		wait := WithCheck(func(ctx context.Context, _ string) (string, error) {
			t.Log(copied)
			ctx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			<-ctx.Done()
			return "", ctx.Err()
		})
		_, err := workIn(t, newGit(t, gittest.GitPath(t), &runs{}, wait), at).TreeOf(t.Context(), repo, folder)
		t.Fatalf("no one killed the process, and TreeOf came back: %v", err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	work, tmp := filepath.Join(t.TempDir(), killed), t.TempDir()
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	out := &killAt{end: cancel}
	env := append(proc.Bare("GOCACHE", "GOMODCACHE", "GOPATH"), "TMPDIR="+tmp, "TMP="+tmp, "TEMP="+tmp)
	c := proc.Cmd{Path: self, Args: []string{"-test.run=^" + name + "$", "-test.count=1", "-test.v"}, Dir: work, Env: env, Stdout: out, Timeout: 2 * time.Minute, MaxOutput: 1 << 20, Drain: drain}
	res, err := proc.Run(ctx, c)
	if !errors.Is(err, context.Canceled) || !bytes.Contains(res.Stdout, []byte(copied)) || bytes.Contains(res.Stdout, []byte("--- ")) {
		t.Fatalf("the process to kill in TreeOf: exit %d, %v, want it killed once it says %q\n%s\n%s", res.Code, err, copied, res.Stdout, res.Stderr)
	}
	left := names(t, work)
	if len(left) != 1 || !strings.HasPrefix(left[0], "gitrun-tree-") {
		t.Fatalf("the killed process left %q in its work folder, want TreeOf's folder alone", left)
	}
	if len(names(t, filepath.Join(work, left[0]))) == 0 {
		t.Error("TreeOf's folder holds no copy: the process was killed before it made one")
	}
	if err := filepath.WalkDir(tmp, func(p string, _ fs.DirEntry, err error) error {
		if strings.HasPrefix(filepath.Base(p), "gitrun-") {
			t.Errorf("the killed process left %s in its temporary folder", p)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// TestWorkInRunsBesideItsGit: a Git and its WorkIn run every call side by side, under the race
// detector, with the same answers; and what one of them read the other does not read again: git's
// version, and the listing of a commit.
//
// What it costs when this fails: a caller that keeps both answers wrong or dies on a data race, or
// pays each kept read twice.
func TestWorkInRunsBesideItsGit(t *testing.T) {
	t.Parallel()
	c, git, home := newWorkCalls(t), gittest.GitPath(t), t.TempDir()
	r := &runs{}
	g := newGit(t, git, r, WithHome(home))
	w := workIn(t, g, t.TempDir())
	// A Git of its own writes TreeOf's objects first: on Windows one git can be refused an object file
	// that another puts in place at the same moment. g and w have still run nothing.
	c.answers(t, newGit(t, git, &runs{}, WithHome(home)))
	var wg sync.WaitGroup
	got := make([]map[string]any, 4)
	for i := range got {
		wg.Go(func() { got[i] = c.answers(t, []*Git{g, w}[i%2]) })
	}
	wg.Wait()
	for _, one := range got[1:] {
		sameAnswers(t, one, got[0])
	}

	// A pair that has run nothing yet, so that what the second does not run is what the first read.
	g = newGit(t, git, r, WithHome(home))
	w = workIn(t, g, t.TempDir())
	list := func(g *Git) []string {
		t.Helper()
		n := len(r.list())
		if _, err := g.Files(t.Context(), c.repo, "HEAD"); err != nil {
			t.Fatal(err)
		}
		return since(r, n)
	}
	first, second := list(g), list(w)
	for _, verb := range []string{"version", "tree-files"} {
		if !slices.Contains(first, verb) || slices.Contains(second, verb) {
			t.Errorf("a new Git ran %q and its WorkIn then %q, want %s in the first alone", first, second, verb)
		}
	}
}

// TestWorkInKeepsTheStoreOpen: once the Git KeepIn was given to is collected, and the one WorkIn
// made of it is all that is held, what that one reads is still kept in the store: a new Git on the
// same folder starts git version alone. On Windows, which keeps nothing, it answers all the same.
//
// What it costs when this fails: a caller that holds only the Git WorkIn answered keeps nothing from
// the first collection on, and each of its processes starts every read again.
func TestWorkInKeepsTheStoreOpen(t *testing.T) {
	t.Parallel()
	repo, home := keptClone(t)
	folder, work, git := keepFolder(t), t.TempDir(), gittest.GitPath(t)
	settle(t)
	gone := make(chan struct{})
	w := func() *Git {
		g := newGit(t, git, &runs{}, WithHome(home), KeepIn(folder))
		runtime.AddCleanup(g, func(c chan struct{}) { close(c) }, gone)
		return workIn(t, g, work)
	}()
	collected := false
	for i := 0; i < 1000 && !collected; i++ {
		runtime.GC()
		select {
		case <-gone:
			collected = true
		default:
			runtime.Gosched()
		}
	}
	if !collected {
		t.Fatal("the Git KeepIn was given to is still held: WorkIn's Git holds it, or the test does")
	}
	runtime.GC()
	want := map[string]string{}
	for _, c := range keptCalls() {
		want[c.name] = c.run(t, w, repo)
	}
	r := &runs{}
	g := newGit(t, git, r, WithHome(home), KeepIn(folder))
	for _, c := range keptCalls() {
		if got := c.run(t, g, repo); got != want[c.name] {
			t.Errorf("%s answered %q from the store, and %q from WorkIn's Git", c.name, got, want[c.name])
		}
	}
	if started := r.verbs(); keptHere && !slices.Equal(started, []string{"version"}) {
		t.Errorf("a new Git on the store started %q, want [\"version\"]: WorkIn's Git kept nothing", started)
	}
	runtime.KeepAlive(w)
}
