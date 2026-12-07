package gitrun_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-gitrun/gitrun"
)

// The README's quick start is this example's body, from exec.LookPath to the last Println.
func Example() {
	repo, cleanup, err := exampleRepo()
	if err != nil {
		fmt.Println(err)
		return
	}
	defer cleanup()
	if err := quickStart(repo); err != nil {
		fmt.Println(err)
	}
	// Output:
	// README.md 6
	// main.go 13
	// hello
	// gitrun: not a revision gitrun runs: "--output=/tmp/x" starts with '-'
}

func quickStart(repo string) error {
	git, err := exec.LookPath("git") // you choose the git; gitrun never looks it up
	if err != nil {
		return err
	}
	g, err := gitrun.New(git)
	if err != nil {
		return err
	}
	ctx := context.Background()

	files, err := g.Files(ctx, repo, "HEAD") // Files leaves out submodules; Entries keeps them
	if err != nil {
		return err
	}
	for _, f := range files {
		fmt.Println(f.Path, f.Size)
	}

	readme, err := g.Blob(ctx, repo, "HEAD", "README.md")
	if err != nil {
		return err
	}
	fmt.Printf("%s", readme)

	_, err = g.Resolve(ctx, repo, "--output=/tmp/x")
	fmt.Println(err)
	return nil
}

// exampleRepo is a repository with README.md and main.go committed once, in a temp folder that
// cleanup removes.
func exampleRepo() (repo string, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "gitrun-example-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { os.RemoveAll(dir) }
	repo, err = filepath.EvalSymlinks(dir)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	files := map[string]string{"README.md": "hello\n", "main.go": "package main\n"}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o644); err != nil {
			cleanup()
			return "", nil, err
		}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		cleanup()
		return "", nil, err
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "."},
		{"-c", "user.name=example", "-c", "user.email=example@example.com", "commit", "-q", "-m", "first commit"},
	} {
		cmd := exec.Command(git, gitenv.ReadArgs(repo, args...)...)
		cmd.Env = gitenv.Env(os.Environ(), gitenv.NoGlobalConfig()...)
		if out, err := cmd.CombinedOutput(); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("git %v: %v: %s", args, err, out)
		}
	}
	return repo, cleanup, nil
}
