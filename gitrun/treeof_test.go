package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// treeFolder writes files under a new folder, and links where the system makes them, and answers
// the folder and the links it made.
func treeFolder(t *testing.T, files, links map[string]string) (string, map[string]string) {
	t.Helper()
	dir := t.TempDir()
	gittest.Write(t, dir, files)
	made := map[string]string{}
	for name, target := range links {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, p); err != nil {
			if linksMayFail {
				t.Logf("no link %s on this system: %v", name, err)
				continue
			}
			t.Fatal(err)
		}
		made[name] = target
	}
	return dir, made
}

// TestTreeOfIsTheTreeGitCommits: a real git's TreeOf of a folder of files below folders, a file its
// owner may run, a link and an empty folder answers the tree a repository that commits the same
// files has, written into root, and leaves root's index and HEAD as they were. On Windows the file
// its owner may run is 100644, as the doc says.
//
// What it costs when this fails: a hatch check's tree of a folder is not the tree git would commit
// of it, so a release's tree id names other bytes, or root's index moves under its caller.
func TestTreeOfIsTheTreeGitCommits(t *testing.T) {
	t.Parallel()
	files := map[string]string{"a.txt": "a\n", "sub/b.txt": "b\r\n", "sub/deep/c.bin": "\x00\x01", "run.sh": "#!/bin/sh\n"}
	folder, links := treeFolder(t, files, map[string]string{"sub/to-a": "../a.txt"})
	if err := os.MkdirAll(filepath.Join(folder, "empty", "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(folder, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := gittest.Repo(t, files, links)
	if ownerRuns {
		hostGit(t, want, "update-index", "--chmod=+x", "run.sh")
	}
	wantTree := strings.TrimSpace(hostGit(t, want, "write-tree"))

	r := newRepo(t, map[string]string{"x.txt": "x\n"})
	head := r.head()
	index, err := os.ReadFile(filepath.Join(r.dir, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.g.TreeOf(t.Context(), r.dir, folder)
	if err != nil {
		t.Fatalf("TreeOf: %v", err)
	}
	if got != wantTree {
		t.Errorf("TreeOf: %s, want %s:\n%s", got, wantTree, hostGit(t, want, "ls-tree", "-r", wantTree))
	}
	if typ := strings.TrimSpace(hostGit(t, r.dir, "cat-file", "-t", got)); typ != "tree" {
		t.Errorf("TreeOf's %s in root is a %q, want a tree written there", got, typ)
	}
	if after := r.head(); after != head {
		t.Errorf("HEAD after TreeOf: %s, want %s", after, head)
	}
	if after, err := os.ReadFile(filepath.Join(r.dir, ".git", "index")); err != nil || !slices.Equal(after, index) {
		t.Errorf("root's index after TreeOf changed (%v)", err)
	}
	if st := hostGit(t, r.dir, "status", "--porcelain"); st != "" {
		t.Errorf("status after TreeOf: %q, want clean", st)
	}
}

// TestTreeOfHoldsEveryFileAsItsBytesAre: TreeOf of a folder whose .gitignore ignores everything and
// whose .gitattributes asks for CRLF line ends and a filter, written into a root whose own
// .gitattributes asks for LF, answers a tree with every file in it, each blob the file's bytes as
// they are.
//
// What it costs when this fails: a tree of a folder leaves out what an ignore rule names, or holds
// what a filter or an end-of-line rule made of a file, not the file.
func TestTreeOfHoldsEveryFileAsItsBytesAre(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		".gitignore": "*\n", ".gitattributes": "* text eol=crlf filter=x\n", "a.txt": "one\r\ntwo\r\n", "logs/b.log": "b\n",
	}
	folder, _ := treeFolder(t, files, nil)
	r := newRepo(t, map[string]string{"x.txt": "x\n", ".gitattributes": "* text eol=lf\n"})
	got, err := r.g.TreeOf(t.Context(), r.dir, folder)
	if err != nil {
		t.Fatalf("TreeOf: %v", err)
	}
	listed := strings.Fields(hostGit(t, r.dir, "ls-tree", "-r", "--format=%(path)=%(objectname)", got))
	var want []string
	for name := range files {
		blob := strings.TrimSpace(hostGit(t, r.dir, "hash-object", "--no-filters", filepath.Join(folder, filepath.FromSlash(name))))
		want = append(want, name+"="+blob)
	}
	if !sameSet(listed, want) {
		t.Errorf("TreeOf's tree: %q, want %q", listed, want)
	}
}

// TestTreeOfRefusesWhatGitReadsAsDotGit: TreeOf of a folder holding .git, or .GIT, as a folder or a
// file at any depth, or a link named .gitmodules, is ErrGitPath and runs nothing; one holding
// .gitmodules as a regular file, or .gitx, answers a tree. A folder that is no absolute folder is
// an ErrValue, with nothing run.
//
// What it costs when this fails: a hatch check's tree holds a nested repository, which a checkout
// of it reads as the repository's own git dir.
func TestTreeOfRefusesWhatGitReadsAsDotGit(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"x.txt": "x\n"})
	fresh := func() (*Git, *runs) {
		ran := &runs{}
		return newGit(t, gittest.GitPath(t), ran), ran
	}
	for _, files := range []map[string]string{
		{".git/config": "x\n"}, {"sub/.git": "gitdir: /x\n"}, {"sub/deep/.GIT/HEAD": "x\n"},
	} {
		folder, _ := treeFolder(t, files, nil)
		g, ran := fresh()
		if _, err := g.TreeOf(t.Context(), r.dir, folder); !errors.Is(err, ErrGitPath) || len(ran.verbs()) > 0 {
			t.Errorf("TreeOf of %v: %v, ran %q, want ErrGitPath with nothing run", files, err, ran.verbs())
		}
	}
	if !linksMayFail {
		folder, _ := treeFolder(t, map[string]string{"a.txt": "a\n"}, map[string]string{"sub/.gitmodules": "../a.txt"})
		if _, err := r.g.TreeOf(t.Context(), r.dir, folder); !errors.Is(err, ErrGitPath) {
			t.Errorf("TreeOf with a link named .gitmodules: %v, want ErrGitPath", err)
		}
	}
	folder, _ := treeFolder(t, map[string]string{".gitmodules": "", ".gitx/a": "a\n"}, nil)
	if _, err := r.g.TreeOf(t.Context(), r.dir, folder); err != nil {
		t.Errorf("TreeOf with .gitmodules a file and .gitx: %v, want a tree", err)
	}
	file := filepath.Join(folder, ".gitmodules")
	for _, bad := range []string{"rel", file, folder + string(filepath.Separator) + "..", filepath.Join(folder, "none")} {
		g, ran := fresh()
		if _, err := g.TreeOf(t.Context(), r.dir, bad); !errors.Is(err, ErrValue) || len(ran.verbs()) > 0 {
			t.Errorf("TreeOf of %q: %v, ran %q, want ErrValue with nothing run", bad, err, ran.verbs())
		}
	}
}

// TestDotGitReadsEverySpellingGitDoes: each name git's NTFS or HFS+ rules read as .git is dotGit's,
// and each a link may not have, as git reads .gitmodules, .gitattributes or .gitignore, is
// dotGitLink's, on every system; the names next to them are neither.
//
// What it costs when this fails: a tree TreeOf builds on Linux holds .g<U+200C>it/ or git~1/,
// which a checkout on a Mac or on Windows reads as its own git dir.
func TestDotGitReadsEverySpellingGitDoes(t *testing.T) {
	t.Parallel()
	for _, name := range []string{
		".git", ".GIT", ".Git", "git~1", "GIT~1", ".git.", ".git ", ".git. ", ".git . .", ".git:stream", "git~1 .", ".git\\x",
		".g\u200cit", "\u200d.git", ".gi\u200et", ".git\u200f", ".git\xff", ".\u202ag\u202bi\u202ct\u202d\u202e", ".g\u206ait\u206f", ".\ufeffgit", ".G\u200cIT",
	} {
		if !dotGit(name) {
			t.Errorf("dotGit(%q) = false, want true", name)
		}
	}
	for _, name := range []string{".gitx", "git", ".gi", "git~2", "git~10", "x.git", ".git-x", "..git", ".g\u00a0it", ".gitmodules", "g\u200cit~1"} {
		if dotGit(name) {
			t.Errorf("dotGit(%q) = true, want false", name)
		}
	}
	for _, name := range []string{
		".gitmodules", ".GITMODULES", ".gitmodules ", ".gitmodules.", ".gitmodules:x", "gitmod~1", "GITMOD~4", "gi7eba~1", "gi7eba~9", ".g\u200citmodules",
		".gitattributes", "gitatt~1", "gi7d29~1", ".gitattributes\ufeff", ".gitignore", "gitign~2", "gi250a~3", ".Git\u200dIgnore",
	} {
		if !dotGitLink(name) {
			t.Errorf("dotGitLink(%q) = false, want true", name)
		}
	}
	for _, name := range []string{".gitmodulesx", "gitmod~5", "gitmod~0", "gi7eba~", "gi7ebax1", ".gitmailmap", ".mailmap", "gitmodules", ".git"} {
		if dotGitLink(name) {
			t.Errorf("dotGitLink(%q) = true, want false", name)
		}
	}
	for _, name := range []string{`a\.git`, `a\b\GIT~1`, `a\.g` + "\u200c" + `it\b`, `\.git`} {
		if !anyPiece(name, dotGit) {
			t.Errorf("anyPiece(%q, dotGit) = false, want true", name)
		}
	}
	for _, name := range []string{`a\.gitmodules`, `a\b\gitmod~1`, `a\.gitignore\b`, `x\.GITATTRIBUTES `} {
		if !anyPiece(name, dotGitLink) {
			t.Errorf("anyPiece(%q, dotGitLink) = false, want true", name)
		}
	}
	for _, name := range []string{`a\b`, `a\.gitx`, `a\x.git`, `\`} {
		if anyPiece(name, dotGit) || anyPiece(name, dotGitLink) {
			t.Errorf("anyPiece(%q) = true, want false for both", name)
		}
	}
}

// withWalked has TreeOf run f on its folder between its walk and its reads of the files.
func withWalked(f func(folder string)) Option {
	return func(o *options) { o.testWalked = f }
}

// TestTreeOfRefusesAFileSwappedDuringTheWalk: TreeOf of a folder whose a.txt, a regular file when
// it is walked, is by the time it is read a link to a file outside the folder, or another regular
// file renamed over it from outside, or whose sub, a folder when walked, is then a link to a folder
// outside holding the same b.txt, is an ErrValue naming the file, and runs nothing; a folder nobody
// changes is a tree. Where the system refuses the test a link (Windows without the right), the two
// link cases are logged and left out, and the rename case still runs.
//
// What it costs when this fails: a writer to the folder has TreeOf store the bytes of a file it
// may not read, a key outside the folder, as a 100644 blob of a tree that is then published.
func TestTreeOfRefusesAFileSwappedDuringTheWalk(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"x.txt": "x\n"})
	outside := t.TempDir()
	gittest.Write(t, outside, map[string]string{"secret": "key\n", "sub/b.txt": "key\n"})
	link := func(name, target string, made *bool) func(string) {
		return func(folder string) {
			p := filepath.Join(folder, filepath.FromSlash(name))
			if err := os.RemoveAll(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, p); err != nil {
				if !linksMayFail {
					t.Fatal(err)
				}
				t.Logf("no link %s on this system: %v", name, err)
				return
			}
			*made = true
		}
	}
	renamed := func(folder string) {
		dir := t.TempDir()
		gittest.Write(t, dir, map[string]string{"other": "key\n"})
		if err := os.Rename(filepath.Join(dir, "other"), filepath.Join(folder, "a.txt")); err != nil {
			t.Fatal(err)
		}
	}
	var linkA, linkSub bool
	always := true
	for _, c := range []struct {
		name, how string
		swap      func(string)
		made      *bool
	}{
		{"a.txt", "a link to a file outside", link("a.txt", filepath.Join(outside, "secret"), &linkA), &linkA},
		{"a.txt", "another regular file renamed over it", renamed, &always},
		{"sub/b.txt", "its folder a link to a folder outside", link("sub", filepath.Join(outside, "sub"), &linkSub), &linkSub},
	} {
		folder, _ := treeFolder(t, map[string]string{"a.txt": "a\n", "sub/b.txt": "b\n"}, nil)
		ran := &runs{}
		g := newGit(t, gittest.GitPath(t), ran, withWalked(c.swap))
		_, err := g.TreeOf(t.Context(), r.dir, folder)
		if !*c.made {
			continue
		}
		if !errors.Is(err, ErrValue) || !strings.Contains(err.Error(), c.name) || len(ran.verbs()) > 0 {
			t.Errorf("TreeOf with %s, after the walk, %s: %v, ran %q, want ErrValue naming it with nothing run", c.name, c.how, err, ran.verbs())
		}
	}
	folder, _ := treeFolder(t, map[string]string{"a.txt": "a\n", "sub/b.txt": "b\n"}, nil)
	g := newGit(t, gittest.GitPath(t), &runs{}, withWalked(func(string) {}))
	if _, err := g.TreeOf(t.Context(), r.dir, folder); err != nil {
		t.Errorf("TreeOf of a folder nobody changed: %v, want a tree", err)
	}
}
