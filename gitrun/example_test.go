package gitrun_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/birdtable/go-proc/proc"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-gitrun/gitrun"
)

// The README's gitrun quick start is this example's body, from gitrun.Find to the last print.
func Example() {
	repo, cleanup, err := exampleRepo()
	if err != nil {
		fmt.Println(err)
		return
	}
	defer cleanup()

	git, err := gitrun.Find() // or the path of the git you choose
	if err != nil {
		fmt.Println(err)
		return
	}
	g, err := gitrun.New(git)
	if err != nil {
		fmt.Println(err)
		return
	}
	ctx := context.Background()

	files, err := g.Files(ctx, repo, "HEAD") // Files leaves out submodules; Entries keeps them
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, f := range files {
		fmt.Println(f.Path, f.Size)
	}

	readme, err := g.Blob(ctx, repo, "HEAD", "README.md")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%s", readme)

	_, err = g.Resolve(ctx, repo, "--output=/tmp/x")
	fmt.Println(err)
	// Output:
	// README.md 6
	// main.go 13
	// hello
	// gitrun: not a revision gitrun runs: "--output=/tmp/x" starts with '-'
}

// exampleRepo is a repository with README.md and main.go committed once, by the git gitrun.Find
// finds, in a temp folder that cleanup removes. Its git runs through proc, as gitrun's do, with
// gittest's environment of a home of its own, so it reads none of the account's configuration.
func exampleRepo() (repo string, cleanup func(), err error) {
	git, err := gitrun.Find()
	if err != nil {
		return "", nil, fmt.Errorf("gitrun.Find: %w", err)
	}
	dir, err := os.MkdirTemp("", "gitrun-example-")
	if err != nil {
		return "", nil, fmt.Errorf("temp folder: %w", err)
	}
	cleanup = func() { os.RemoveAll(dir) }
	top, err := filepath.EvalSymlinks(dir)
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("temp folder: %w", err)
	}
	repo, home := filepath.Join(top, "repo"), filepath.Join(top, "home")
	files := map[string]string{"README.md": "hello\n", "main.go": "package main\n"}
	for _, d := range []string{repo, home} {
		if err := os.Mkdir(d, 0o700); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("temp folder: %w", err)
		}
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o600); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-q", "-m", "first commit"}} {
		c := proc.Cmd{Path: git, Args: args, Dir: repo, Env: gittest.Git(home), Timeout: time.Minute, MaxOutput: 1 << 20, Drain: 10 * time.Second}
		if res, err := proc.Run(context.Background(), c); err != nil || res.Code != 0 {
			cleanup()
			return "", nil, fmt.Errorf("git %q: %w, exit %d: %s", args, err, res.Code, res.Stderr)
		}
	}
	return repo, cleanup, nil
}
