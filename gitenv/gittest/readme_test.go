package gittest_test

import (
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-gitrun/gitrun"
)

// TestReadme is the README's gittest quick start, as it is there.
func TestReadme(t *testing.T) {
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
