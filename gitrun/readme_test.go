package gitrun_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-gitrun/gitrun"
)

// TestQuickStart runs the README's gitrun quick start, from gitrun.New to its last print, and holds
// what it prints to the README's text. Two things differ from the README, as a test of this module's
// must: git comes from gittest, where a program finds it with exec.LookPath, and each print goes to
// w, where a program prints to stdout.
func TestQuickStart(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"README.md": "hello\n", "main.go": "package main\n"}, nil)
	var out bytes.Buffer
	if err := quickStart(t.Context(), &out, gittest.GitPath(t), repo); err != nil {
		t.Fatal(err)
	}
	want := "README.md 6\nmain.go 13\nhello\ngitrun: not a revision gitrun runs: \"--output=/tmp/x\" starts with '-'\n"
	if got := out.String(); got != want {
		t.Errorf("the quick start printed\n%s\nwant\n%s", got, want)
	}
}

func quickStart(ctx context.Context, w io.Writer, git, repo string) error {
	g, err := gitrun.New(git)
	if err != nil {
		return fmt.Errorf("gitrun.New: %w", err)
	}

	files, err := g.Files(ctx, repo, "HEAD") // Files leaves out submodules; Entries keeps them
	if err != nil {
		return fmt.Errorf("files: %w", err)
	}
	for _, f := range files {
		fmt.Fprintln(w, f.Path, f.Size)
	}

	readme, err := g.Blob(ctx, repo, "HEAD", "README.md")
	if err != nil {
		return fmt.Errorf("blob: %w", err)
	}
	fmt.Fprintf(w, "%s", readme)

	_, err = g.Resolve(ctx, repo, "--output=/tmp/x")
	fmt.Fprintln(w, err)
	return nil
}

// TestReadme is the README's gittest quick start, as it is there. It is gitrun's test, since it
// reads its repository with gitrun, which gittest's own tests do not import.
func TestReadme(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"README.md": "hello\n"}, nil)
	g, err := gitrun.New(gittest.GitPath(t))
	if err != nil {
		t.Fatal(err)
	}
	got, err := g.Blob(t.Context(), repo, "HEAD", "README.md")
	if err != nil || string(got) != "hello\n" {
		t.Fatalf("got %q, err %v", got, err)
	}
}
