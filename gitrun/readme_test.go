package gitrun_test

import (
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-gitrun/gitrun"
)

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
