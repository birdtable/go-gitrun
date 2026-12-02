# gittest

The git a test runs: a clean environment, the host's git, a repository of its own, a remote and its
clone, and a URL rewrite the product's git reads.

[![Go Reference](https://pkg.go.dev/badge/github.com/birdtable/go-gitrun/gitenv/gittest.svg)](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitenv/gittest)

`gittest` is for tests only. Built on `gitenv` and go-testkit's `Clean`, it gives a git child no
`GIT_` name but its own, no home of the person's, no prompt and an identity to commit under, so a
test never reads your configuration or your keys. You give it the folder and the files to commit.

```
go get github.com/birdtable/go-gitrun/gitenv/gittest
```

```go
func TestStatus(t *testing.T) {
	dir := gittest.Repo(t, map[string]string{"a.txt": "hello\n"}, nil)
	cmd := exec.Command(gittest.GitPath(t), "-C", dir, "status", "--porcelain")
	cmd.Env = gittest.Git(t.TempDir())
	if out, err := cmd.Output(); err != nil || len(out) != 0 {
		t.Fatalf("out %q, err %v", out, err)
	}
}
```

## What's inside

- `Git(dir)`: the environment of a git child, with `dir` as its home and its global configuration.
- `GitPath(t)`: the absolute path of the host's git. A host with none fails the test.
- `Repo(t, files, links)`: a repository in a temp folder of the test's own, with the files and
  symbolic links committed once on git's default branch.
- `Pair(t)`: a bare remote and its clone, each in a temp folder of the test's own, with one empty
  commit pushed and set as upstream. The first `Pair` of a process makes the pair with git; each
  copies it, running no git, and points the copy's clone at the copy's remote.
- `Rewrite(t, home, base, insteadOf)`: a `url.<base>.insteadOf` in `<home>/.gitconfig`, the file a
  git reads under `gitenv.Home(home)`, so a URL the product's git runs goes to a folder of the test's.
- The setup helpers, `Init`, `InitBare`, `Write`, `Commit`, `Remove`, `SetExec`, `Branch`,
  `Checkout`, `Detach`, `Tag`, `Merge`, `SetConfig`, `AddRemote`, `Push`, `Clone` and
  `AddWorktree`: a repository built step by step with the host's git, which runs no hook, editor,
  signing program, file system monitor, diff program or remote's program the repositories name.
  `Init`, `InitBare` and `Clone` turn hooks off in the new repository's own configuration, so a
  remote's side of a push holds too. A name, key, rev, path, url or refspec that starts with `-`
  or holds a NUL or a line break fails the test before git starts.

## Systems

Linux, macOS and Windows. `Git` also sets a Kerberos ticket cache that holds nothing, so a test
never authenticates as the person.

## Reference

Every exported name is documented at
[pkg.go.dev/github.com/birdtable/go-gitrun/gitenv/gittest](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitenv/gittest).
