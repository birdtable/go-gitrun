# gitrun

git run at a path you give, with every verb held to the same rules.

[![Go Reference](https://pkg.go.dev/badge/github.com/birdtable/go-gitrun/gitrun.svg)](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitrun)

A program that runs git on a repository it does not own has to stop git from reading replace refs,
the commit-graph, hooks, a file system monitor, the person's `.netrc`, a lazy fetch from a
promisor remote, a man viewer, an editor, a signature program, an alternate-refs command or auto
maintenance the repository names, and a bare
repository found in a folder, and from waiting on a lock or printing without end. `gitrun` does that once, for
every verb: a `Verb` is fixed words and typed slots, a value of yours enters the argv only as a
`Value` of the slot's `Kind`, and each run goes through go-proc's [`proc`](https://pkg.go.dev/github.com/birdtable/go-proc/proc) in a tree of its own,
with a deadline and a cap. It builds on [`gitenv`](../gitenv) for the environment.

```
go get github.com/birdtable/go-gitrun/gitrun
```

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

## What's inside

- `New(path, opts...)`: a `Git` at one path, with `WithCheck`, `WithHome`, `WithDeadline` and
  `WithOnRun`.
- `Find()`: the path of the git on `PATH`, or else at this system's usual places, held to `New`'s
  rules and taken only where go-files' `trust.Path` passes it as a program. It answers the path as
  found, and with none, an error naming every place it looked and why each gave none.
- `Verb`, `Word`, `Slot` and `Joined`: what one run does, and the rules `Run` refuses a verb by.
  A `Bare` verb is you saying the folder is a bare repository, which git then reads as one under
  `safe.bareRepository=explicit`.
- `Rev`, `OID`, `Path`, `TagName` and `NewKind`: the kinds of a slot, and the `Value` each makes.
- `Run(ctx, dir, verb, in, vals...)`: one run, refused before it starts when anything breaks a rule.
- `Ready(ctx, root)`: whether this git reads objects in `root` without a lazy fetch, as `NotReady`
  with a `Fix` when it does not.
- `Entry`, `Tag`, `Message` and `Identity`: what the readers answer for a tree or the index, a
  tag, a commit's message and the person's identity, each read only as git prints it, and
  `ErrHidden` for a message that cannot be read whole.
- `LogEntry` and `Person`: a commit as `Log` answers it, its author and committer as stored.
- `Resolve`, `Base`, `Commits`, `Names`, `Messages`, `Log`, `Entries`, `Files`, `Blob`, `Blobs`, `HasFolder`, `Tags`,
  `Who`, `FormatPretty`, `Merging` and `WorkObjects`: a repository read through gitrun's own verbs, each answering all it
  read or an error and nothing, with `Missing`, `NoBase` and `NotReady` for what it cannot answer.
- `Snapshot`: a commit of the tracked work tree and index, as git stash create makes one, by
  gitrun <gitrun@invalid> and unsigned, moving no ref; `NotReady` where a filter of the
  repository's own or a checked-out submodule would run.
- `Excluded`: the tracked files an ignore file's text leaves out, for each of a list of texts, matched
  by git by exact case or with ASCII letters of either case alike, whatever core.ignoreCase says;
  `NotTaken` where git takes a path into no index.
- `WorkDiffers`: whether the work tree differs from a commit at any of a list of paths, each a
  path of a tree and never a pathspec; `NotReady` where a filter of the repository's own would run.
- `PatchPaths`: `Patch`'s patch of a range held to `Paths`: the files at `Include`, or the whole
  range's when it is empty, less those at `Exclude`. Each is a path of a tree that git reads as a
  name alone, never a pathspec's magic or wildcard. The 4 MiB cap holds per read, so read a range
  past it in batches of its paths (`Names`), or leave a file past it out with `Exclude`; a single
  `Include` path past it is `ErrPastCap` naming that path.
- `Archive`: a commit's tree as a tar on your writer, git's built-in tar under a cap you pass,
  of any size; `NotReady` where a smudge or process filter of any scope git reads would run. No copy
  is kept: a slow writer slows git, up to the run's 120 seconds, and one that fails ends it.
- `BlobTo`: one blob by its full object name, on your writer under a cap you pass, streamed as
  `Archive`'s tar is. Its header is
  read first, so a missing object is `Missing`, another type is `ErrValue`, and a blob past the cap
  is `ErrPastCap` with nothing written; a revision or a short name is refused before git starts.
- `Untracked`: the untracked files under root, relative to it, ignored ones left out, each file of
  a new folder by its own path and a nested repository as one `dir/` entry; no filter, fsmonitor
  or untracked cache takes part, so a filter of any scope refuses nothing.
- `TopLevel`: the top folder of the work tree a folder is in, in this system's form, so it is a root
  every other read takes; a folder in no repository is a `*NotReady`, never an empty answer.
- `ProgramFolders`: on Windows, the two folders git's own programs are in, `sh` among them, from the
  git you handed `New`; none on every other system. Who may write to them is not checked.
- `Interpreter`: what to look for as the interpreter of a hook's `#!` line, and whether git brings it. On
  Windows that is its `.exe` (`node.exe` for `/usr/local/bin/node`), and whether one of those two folders
  holds it; on every other system the path as written, and false. False does not say the interpreter is
  missing: on Windows git looks along the caller's PATH too, so look there before you call the hook broken.
- `WorkIn`: a Git that is yours, but makes the folders its runs need in a folder you give, not below
  `os.TempDir()`, so a sweep of that folder finds what a killed run left. It removes what it made and
  never the folder. The folder must be there, absolute and no link, and who can write to it is yours
  to answer for.
- `WriteTree` and `CommitTree`: a tree of an index, the repository's own or one of yours in its
  git dir or a folder of `os.MkdirTemp`'s, and a commit of a tree with no parent or one, its author
  and committer gitrun <gitrun@invalid>, unsigned, moving no ref.

## Know the limits

A verb of yours runs only git's own commands from a fixed list. Without `Writes` it runs only
those that write nothing and run no hook, a closed list of reads; every other needs `Writes`,
which points `core.hooksPath` at an empty folder of yours and turns off every hook event, so no
hook in the repository's hooks folder runs. git 2.54 and later also run a hook a configuration
names, and no setting takes one back, so a `Writes` verb first reads the configuration as its
run would, and on such a git one that names any `hook.<name>.command` or `hook.<name>.event` is
`NotReady`, `HookConfig`, and starts nothing. Six verbs whose git fires no hook event run without
that read: `WorkObjects` (hash-object without -w), `SetHooksPath` (config), `RemoteRefs`
(ls-remote, in each of its four forms: `AllRefs`, `HeadSymref`, `TagRef` and `Ref`), `MergeTree`
(merge-tree --write-tree), `Archive` (archive) and `CommitTree` (commit-tree). Each still runs with
the empty hooks folder and every hook event turned off.
`Run` refuses an option that moves the repository, `--help` and its kin, and a `-c` on any key off
a short list, which takes none of the keys gitrun pins, `gc.auto` and `maintenance.auto` among them.
cat-file's `--textconv` and tag's `--trailer`, which run a program the repository names, are
refused with `Writes` or without. No run reaches a remote but one with `Writes` that names its transports. A `Writes`
verb still runs the clean and smudge filters the repository's attributes name where git runs them
(ls-files -m, update-index, read-tree -u), and a verb with `Transports` the transport's program;
read a repository you do not own through a clone you made. `WorkObjects` hashes a file of the
work tree as its bytes are, with no filter, so it answers what `git add` would store only where no
filter applies.
[docs/gitrun.md](../docs/gitrun.md) has the rules, the bands of git versions and every refusal
with its test.

## Systems

Linux, macOS and Windows, wherever `proc` runs a program.

## Reference

Every exported name is documented at
[pkg.go.dev/github.com/birdtable/go-gitrun/gitrun](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitrun).
