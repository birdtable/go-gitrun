package gitenv_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/birdtable/go-gitrun/gitenv"
)

// The README's gitenv quick start is this example's body, from environ to cmd.Output.
func Example() {
	ctx := context.Background()
	git, err := exec.LookPath("git")
	if err != nil {
		fmt.Println(err)
		return
	}
	repo, cleanup, err := exampleRepo(ctx, git)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer cleanup()

	// A hook left GIT_DIR behind. Without gitenv, git would read that repository instead.
	environ := append(os.Environ(), "GIT_DIR=/somewhere/else")

	cmd := exec.CommandContext(ctx, git, gitenv.ReadArgs(repo, "log", "-1", "--format=%s")...) //nolint:gosec // the git LookPath found, with the example's own arguments
	// Env filters the list you give it; it never reads the process's own environment.
	cmd.Env = gitenv.Env(environ, gitenv.NoGlobalConfig()...)
	out, err := cmd.Output()

	fmt.Printf("%s", out)
	fmt.Println(err)
	// Output:
	// first commit
	// <nil>
}

// exampleRepo is a repository with one commit, "first commit", in a temp folder that cleanup
// removes.
func exampleRepo(ctx context.Context, git string) (repo string, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "gitenv-example-")
	if err != nil {
		return "", nil, fmt.Errorf("temp folder: %w", err)
	}
	cleanup = func() { os.RemoveAll(dir) }
	repo, err = filepath.EvalSymlinks(dir)
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("temp folder: %w", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("a.txt: %w", err)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "."},
		{"-c", "user.name=example", "-c", "user.email=example@example.com", "commit", "-q", "-m", "first commit"},
	} {
		cmd := exec.CommandContext(ctx, git, gitenv.ReadArgs(repo, args...)...) //nolint:gosec // the git LookPath found, with the example's own arguments
		cmd.Env = gitenv.Env(os.Environ(), gitenv.NoGlobalConfig()...)
		if out, err := cmd.CombinedOutput(); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("git %v: %w: %s", args, err, out)
		}
	}
	return repo, cleanup, nil
}
