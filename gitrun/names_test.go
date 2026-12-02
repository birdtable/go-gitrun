package gitrun

import (
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// emptyTree is the name of the tree that holds nothing.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// TestNamesAnswersThePathsTwoTreesDiffer: in a repository whose attributes give every path the
// diff driver x, with diff.x.textconv, diff.x.command and diff.external naming a program and
// diff.renames set, Names between a base commit (a.txt, d.txt, k.txt) and a head commit that
// renames a.txt to r.txt, deletes d.txt, changes k.txt and adds n/new.txt and "s p.txt" answers,
// in git's order: under NoRenames each path the two trees differ by, the rename as both its
// paths; under NewPaths each path the head holds that differs, the rename by its new path and no
// deleted path; from the empty tree, each path of the head; between the two trees, as between
// their commits; between a commit and its own tree, an empty list. Under a refs/replace/ entry
// over the head commit and one over a.txt's blob, it answers the stored objects. A tree holding a
// path with a newline is a *Failed, never that path as two. A dash, a Renames off the list, a
// revision naming nothing and a blob each start nothing or answer a *Missing. No answer leaves a
// mark.
//
// What it costs when this fails: a leak scan between two pushes reads a deleted path as one to
// scan, or misses the path a rename took; a replace ref hides a path from it; a path with a
// newline is read as two; or listing a pushed branch runs a program its repository names.
func TestNamesAnswersThePathsTwoTreesDiffer(t *testing.T) {
	t.Parallel()
	dir, prog, mark := planted(t)
	ran := &runs{}
	r := &repo{t: t, g: newGit(t, gittest.GitPath(t), ran), ran: ran, dir: dir, hooks: value(t, Path(), t.TempDir())}
	writeFile(t, filepath.Join(dir, ".git", "info", "attributes"), "* diff=x\n", 0o600)
	appendConfig(t, dir, fmt.Sprintf("[diff \"x\"]\n\ttextconv = %[1]s\n\tcommand = %[1]s\n[diff]\n\texternal = %[1]s\n\trenames = true\n", slash(prog)))
	moved := "one\ntwo\nthree\nfour\n"
	tb := r.files(map[string]string{"a.txt": moved, "d.txt": "gone\n", "k.txt": "keep\n"})
	head := map[string]string{"r.txt": moved, "k.txt": "kept\n", "n/new.txt": "new\n", "s p.txt": "space\n"}
	th := r.files(head)
	cb := r.commit(tb, "base\n")
	ch := r.commit(th, "head\n", cb)
	if got := r.tree(nil); got != emptyTree {
		t.Fatalf("the empty tree is %s, want %s", got, emptyTree)
	}
	both := []string{"a.txt", "d.txt", "k.txt", "n/new.txt", "r.txt", "s p.txt"}
	ofHead := []string{"k.txt", "n/new.txt", "r.txt", "s p.txt"}
	rows := []struct {
		name, base, head string
		r                Renames
		want             []string
	}{
		{"NoRenames, a rename as both its paths and a deletion", cb, ch, NoRenames, both},
		{"NewPaths, a rename by its new path and no deletion", cb, ch, NewPaths, ofHead},
		{"the empty tree as base", emptyTree, ch, NoRenames, ofHead},
		{"two trees", tb, th, NoRenames, both},
		{"a commit and its own tree", ch, th, NewPaths, []string{}},
	}
	for _, row := range rows {
		got, err := r.g.Names(t.Context(), dir, row.base, row.head, row.r)
		noMark(t, "Names, "+row.name, mark, err)
		if err != nil || got == nil || !slices.Equal(got, row.want) {
			t.Errorf("Names, %s (%v) = %q, %v, want %q", row.name, row.r, got, err, row.want)
		}
	}

	head["z.txt"] = "replaced\n"
	r.ref("refs/replace/"+ch, r.commit(r.files(head), "replaced\n", cb))
	r.ref("refs/replace/"+r.blob(moved), r.blob("other\n"))
	for _, row := range rows[:2] {
		got, err := r.g.Names(t.Context(), dir, row.base, row.head, row.r)
		noMark(t, "Names under replace refs, "+row.name, mark, err)
		if err != nil || !slices.Equal(got, row.want) {
			t.Errorf("Names under replace refs, %s = %q, %v, want %q as stored", row.name, got, err, row.want)
		}
	}

	blob, err := hex.DecodeString(r.blob("x\n"))
	if err != nil {
		t.Fatal(err)
	}
	newline := r.object("tree", "100644 a\nb\x00"+string(blob))
	got, err := r.g.Names(t.Context(), dir, emptyTree, newline, NoRenames)
	if _, ok := errors.AsType[*Failed](err); !ok || got != nil {
		t.Errorf("Names of a path with a newline = %q, %v, want a *Failed", got, err)
	}

	for name, rev := range map[string]string{"a revision naming nothing": "nosuch", "a blob": r.blob(moved)} {
		got, err := r.g.Names(t.Context(), dir, cb, rev, NewPaths)
		if _, ok := errors.AsType[*Missing](err); !ok || got != nil {
			t.Errorf("Names of %s = %q, %v, want a *Missing", name, got, err)
		}
	}

	logPath, log := logged(t)
	none := &runs{}
	g := newGit(t, logPath, none)
	for name, call := range map[string]func() error{
		"-x HEAD":             func() error { _, err := g.Names(t.Context(), dir, "-x", "HEAD", NoRenames); return err },
		"HEAD --output=/x":    func() error { _, err := g.Names(t.Context(), dir, "HEAD", "--output=/x", NewPaths); return err },
		"the zero Renames":    func() error { _, err := g.Names(t.Context(), dir, cb, ch, 0); return err },
		"a Renames past both": func() error { _, err := g.Names(t.Context(), dir, cb, ch, NewPaths+1); return err },
	} {
		if err := call(); !errors.Is(err, ErrValue) {
			t.Errorf("Names, %s: %v, want ErrValue", name, err)
		}
	}
	startedNothing(t, "Names handed a dash or no form", log, none)
}
