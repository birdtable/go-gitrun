<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/mark/go-gitrun-banner-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/mark/go-gitrun-banner-light.svg">
    <img src="docs/mark/go-gitrun-banner-light.svg" width="298" alt="go-gitrun">
  </picture>
</p>

# go-gitrun

Run git from Go on repositories you don't trust, without letting them run code on your machine.

[![Latest Release](https://img.shields.io/github/v/release/birdtable/go-gitrun)](https://github.com/birdtable/go-gitrun/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/birdtable/go-gitrun.svg)](https://pkg.go.dev/github.com/birdtable/go-gitrun)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

## Features

- Read a repository someone else made, such as a pull request or an upload, and its config can't start a program: no hooks, file system monitor, filters, editor or signing program, and no fetch from a remote it names.
- What you pass in stays a value. A branch name like `--output=/etc/passwd` is refused before git starts, never read as an option.
- Every run has a deadline and a cap on its output, and runs in its own process tree, killed whole when it ends.
- git is the program at the path you give. `gitrun.Find` looks one up when you ask, on `PATH` and then in this system's usual places, and takes only a git that no other account can change.
- Ready-made reads: `Resolve`, `Log`, `Files`, `Blob`, `BlobTo`, `Tags`, `TagsOf`, `TagMessage`, `Names`, `Patch`, `PatchPaths`, `Blame`, `Untracked`, `TopLevel` and more. Each gives you everything it read or an error, never half.
- `RemoteRefsOf` reads the refs at a URL over your own transport alone: your credential helper, ssh command and, where you name its socket, ssh agent, never the account's config or a repository's.
- `gitenv` cleans the environment for your own `os/exec` calls. It uses the standard library only.
- `gittest` gives your tests real repositories, and a remote with its clone, that never read your own git config or keys.

## Install

```sh
go get github.com/birdtable/go-gitrun
```

You need Go 1.27.4 or later, and git 2.38 or later where your program runs (2.44 or later to read partial clones).

## Quick start

Read a repository with `gitrun`:

```go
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
```

It prints:

```text
README.md 6
main.go 13
hello
gitrun: not a revision gitrun runs: "--output=/tmp/x" starts with '-'
```

Clean the environment of a git you start yourself, with `gitenv`:

```go
// A hook left GIT_DIR behind. Without gitenv, git would read that repository instead.
environ := append(os.Environ(), "GIT_DIR=/somewhere/else")

cmd := exec.CommandContext(ctx, git, gitenv.ReadArgs(repo, "log", "-1", "--format=%s")...)
// Env filters the list you give it; it never reads the process's own environment.
cmd.Env = gitenv.Env(environ, gitenv.NoGlobalConfig()...)
out, err := cmd.Output()
```

`out` is `first commit`.

Give a test a repository of its own, with `gittest`:

```go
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
```

`gittest.Pair(t)` gives you a bare remote and a clone that tracks it, for tests that push or fetch.

## Packages

| Package | What it does |
|---|---|
| [`gitrun`](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitrun) | Runs git and reads a repository. Write your own command as a `Verb`, fixed words and typed slots, and `Run` holds it to the same rules. |
| [`gitenv`](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitenv) | The environment and arguments that point git at one folder and nowhere else. Standard library only, and it starts nothing. |
| [`gitenv/gittest`](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitenv/gittest) | Repositories, remotes and a clean git environment for tests. Import it from test files only. |

A few names say less than they do:

- `gitenv.Repo` isn't a repository. It's the environment for a git child that writes, with the variables that name a repository taken out. `gittest.Repo` is the one that makes a repository.
- `gittest.Git(dir)` is an environment for a test's git, with `dir` as its home, not a git.
- `Ready` tells you whether reading objects is safe here (no lazy fetch), not whether the repository is healthy.
- `Snapshot` makes a commit of your work tree, as `git stash create` does, and moves no ref.
- `TreeOf` writes the tree of any folder, not only a work tree, into a repository's objects, each file as its bytes are, and changes no index or ref there.
- `Excluded` answers which tracked files a text would leave out if it were an ignore file. It doesn't read the repository's own `.gitignore`.
- `WorkIn` says where a `Git` makes the folders its own runs need, not which repository it works in. It never sweeps the folder you give: what a killed run leaves there is yours to remove.

`gitrun` runs git through [go-proc](https://github.com/birdtable/go-proc) and reads files through
[go-files](https://github.com/birdtable/go-files). The test helpers use [go-testkit](https://github.com/birdtable/go-testkit).
A program that doesn't import `gittest` links none of it.

## Platforms

go-gitrun is tested on Linux, macOS and Windows. Give `New` the full path, such as
`C:\Program Files\Git\cmd\git.exe` on Windows, or the one `Find` answers.

- When a command you gave its own `Deadline` runs out of time, git gets 5 seconds on Linux and macOS
  to remove its locks before it's killed. On Windows it's killed at once.
- On Linux and macOS a `Git` keeps the output of its own config reads until a file they read
  changes, so a second `Status` starts one git, not six. On Windows, where a file's stat has no
  change time, it reads them every time. See [docs/gitrun.md](docs/gitrun.md#the-kept-configuration-reads).
- On Linux and macOS a `Git` made with `KeepIn(folder)` also keeps those reads, and your
  `for-each-ref`, `rev-list --count`, `rev-parse` and `HasFolder` reads of refs, on disk, so a new
  process starts one git (`git version`) for them, not one each. On Windows it keeps nothing there.
  The folder holds kept git answers and ref names, never Programs' listing, which each process
  reads again: keep it per account, and never share it, cache it in CI or upload it. See [docs/gitrun.md](docs/gitrun.md#the-kept-reads-across-processes).
- The ARM builds for Linux and Windows, and Intel macOS, are built and vetted in CI but not tested.

## Compared with

- **`os/exec`**: fine for repositories you made yourself. In one you didn't, its config can start
  programs when git runs. Use at least `gitenv`.
- [**`go-git`**](https://github.com/go-git/go-git): git written in Go, so there's no binary to
  install and nothing of the repository's to run. Pick it when you can't count on git being there.
  Pick go-gitrun when you want git's own answers.
- [**`git2go`**](https://github.com/libgit2/git2go): bindings to libgit2. Fast and in-process, but
  it needs cgo and the C library.

## Status

go-gitrun is v0, so the API may still change between minor versions. Every change is listed in the
[CHANGELOG](CHANGELOG.md) and on the [releases page](https://github.com/birdtable/go-gitrun/releases).

## Docs

- [API reference](https://pkg.go.dev/github.com/birdtable/go-gitrun)
- [docs/gitrun.md](docs/gitrun.md) and [docs/gitenv.md](docs/gitenv.md): every rule, and the test that holds it
- [Contributing](CONTRIBUTING.md)
- [Reporting a security problem](SECURITY.md): please don't open a public issue.

## License

[Apache-2.0](LICENSE). See also [NOTICE](NOTICE).
