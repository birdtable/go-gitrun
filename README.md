# go-gitrun

Run git from Go with a closed environment: no repository configuration starts a program or reaches
a remote unless the verb says so.

[![Latest Release](https://img.shields.io/github/v/release/birdtable/go-gitrun)](https://github.com/birdtable/go-gitrun/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/birdtable/go-gitrun.svg)](https://pkg.go.dev/github.com/birdtable/go-gitrun)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

go-gitrun runs the git binary for a program that reads a repository it does not trust. Every verb
is fixed words and typed slots, a value of yours enters the argv only as a value of the slot's
kind, and each run goes through go-proc's [`proc`](https://pkg.go.dev/github.com/birdtable/go-proc/proc)
in a process tree of its own, with a deadline and a cap on its output.

## Install

```sh
go get github.com/birdtable/go-gitrun
```

go-gitrun needs Go 1.27 or later, and runs a git you give it by path.

## Quick start

Resolve `main` in a repository, with git at a path you give:

```go
g, err := gitrun.New("/usr/bin/git")
if err != nil {
	return err
}
rev, err := gitrun.Rev().Value("main")
if err != nil {
	return err
}
verb := gitrun.Verb{
	Name: "rev-parse",
	Args: []gitrun.Arg{gitrun.Word("rev-parse"), gitrun.Word("--verify"), gitrun.Slot(gitrun.Rev())},
	Max:  4096,
}
out, err := g.Run(ctx, repo, verb, gitrun.Input{}, rev)
```

`New` never looks git up in `PATH`, and `Run` refuses a verb that breaks a rule before anything
starts. The read API (`Resolve`, `Commits`, `Entries`, `Blob`, `Tags` and the rest) is built on
the same verbs and the same checks.

## What's inside

- [`gitenv`](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitenv): an environment and arguments
  that point git at one folder, and nowhere else.
- [`gitenv/gittest`](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitenv/gittest): the git a
  test runs, for tests only.
- [`gitrun`](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitrun): git run at a path you give,
  every verb fixed words and typed slots held to the same rules, through go-proc's `proc`.

Each package has a README with a short tour, and [docs/gitrun.md](docs/gitrun.md) and
[docs/gitenv.md](docs/gitenv.md) have the rules, every refusal and the test that holds each.

### Built on

go-gitrun's direct dependencies, as `go.mod` requires them:

- [go-proc](https://github.com/birdtable/go-proc): its `proc` package, which runs git in a tree
  killed whole when the run ends.
- [go-files](https://github.com/birdtable/go-files): `gitrun`'s reads of a repository's files
  through no link, by its `confine` package.
- [go-testkit](https://github.com/birdtable/go-testkit): helpers for go-gitrun's own tests and
  `gitenv/gittest`. A program that imports neither links none of it.

## Systems

| System | In CI |
|---|---|
| linux/amd64 | tested (ubuntu-latest) |
| darwin/arm64 | tested (macos-latest) |
| windows/amd64 | tested (windows-latest) |
| linux/arm64 | built and vetted, not tested |
| darwin/amd64 | built and vetted, not tested |
| windows/arm64 | built and vetted, not tested |

`gitenv` and `gitrun` refuse nothing by system; what `proc` refuses on each system, its docs say.

## Stability

v0: the API may change between minor versions. [`api/contract.txt`](api/contract.txt) lists what a
program may rely on, one promise a line, each held by a test.

## Contributing

Issues and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) says how to run the tests.

## Reporting issues

Report a bug or ask for a feature through the [issue forms](https://github.com/birdtable/go-gitrun/issues/new/choose).
They are read as time allows, and no answer time is promised. A security problem is never an
issue: report it privately, as [SECURITY.md](SECURITY.md) says.

## Security

Please don't report a vulnerability in a public issue. [SECURITY.md](SECURITY.md) says how to
report one privately.

## License

[Apache-2.0](LICENSE). See also [NOTICE](NOTICE).
