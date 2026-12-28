# gitrun: the rules every verb is held to, and what each refuses

The reference for [`gitrun`](../gitrun). The package doc on
[pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-gitrun/gitrun) has the API.

## One set of rules

Every verb is held to the same rules: a caller's Verb, and gitrun's own (the version read, the
promisor read Ready makes, and each verb of the read API), go through the same checks before
anything starts and run the same way once they pass. There is no second path to git inside the package.

A Verb without Writes runs only a subcommand that, with the options the table names refused,
writes nothing and runs no hook. This is a list of what is allowed, not of what is refused: every
other subcommand on gitrun's list (init, fetch, clone, ls-remote, config, hash-object, read-tree,
update-index, write-tree, commit-tree, update-ref, tag, status, worktree, merge) needs Writes,
diff-tree and blame run only as gitrun's own closed verbs, merge-tree, stash, diff, archive and mktag only as gitrun's own
Writes verbs, MergeTree's, Snapshot's, WorkDiffers', Archive's and MakeTag's, and worktree remove `--force` only as RemoveWorktree's, so one gitrun's list gains is held to
Writes until it is shown to read ([How a subcommand joins the list](#how-a-subcommand-joins-the-list)).

| Subcommand | Why it writes nothing without Writes |
|---|---|
| version | prints git's version and build options, and reads no repository |
| rev-parse | prints names, object ids and paths it works out; no option of it writes |
| rev-list | prints commits and objects; `--output`, which writes a file, and `--show-signature`, which runs the repository's gpg program, are refused, and so is a `--pretty` or `--format` that checks a signature or names a format the configuration may define |
| merge-base | prints common ancestors; `--fork-point` reads the reflog, never writes it |
| ls-tree | prints a tree's entries; no option of it writes |
| ls-files | prints the index's entries; under `--no-optional-locks`, in every run's prefix, it writes no refreshed index back; `-m` and `--modified`, which run the clean filter the repository's attributes name, are refused |
| cat-file | prints objects; `--filters`, which runs the filters the repository's attributes name, is refused, and `--textconv` is refused on every verb (below) |
| for-each-ref | prints refs as its `--format` says; no option of it writes, and a `--format` or `--sort` that checks a signature is refused |

One verb has no subcommand: ProgramFolders' own, which is the one word `--exec-path`. git prints a
path for it and reads no repository. The rules take that word alone, with no second one, and only
under a private field of the Verb that ProgramFolders sets, so a caller's `--exec-path` is refused as
every other option before the subcommand is.

Interpreter's true is not which program runs. git for Windows, read at v2.55.0.windows.3
(`compat/mingw.c`, `exec-cmd.c`) and not run, looks for a hook's interpreter in its exec path, the bin
folder of the account's home, ProgramFolders' two, and then along the caller's PATH, in that order. Where
the caller sets MSYSTEM, as Git Bash does, git adds neither of the two nor the home's, so the caller's
PATH decides. Nor does its false say that the hook can't run: git may find the program in one of the other
folders, so on Windows too a caller that reads false looks along its own PATH for what Interpreter gives
to look for. That is the one file git tries: `<name>.exe`, or the name as it is where it ends in `.exe`
already. go-proc's `OnPath` adds the `.exe` itself, so it is handed the name without it.

git's long options may be cut short (`--out` is `--output`, `--fil` is `--filters`), so a
refused option is refused whole, cut short to more than `--`, or with `=`, and a slot whose fixed
text a value could complete to one is refused too. ls-files's `-m` is refused alone or in a cluster
(`-dm`), and so is a slot whose fixed text is one leading `-` a value could add `m` to. A format
that checks a signature, `%G` in rev-list's or `%(signature` or `%(*signature` in for-each-ref's, is refused in a word
or a slot's fixed text, and a value that writes one with its slot's fixed text is ErrValue. Two more forms are
held the same way:

- **for-each-ref's `--sort`** by `signature`, in one word or two, with whatever git takes before the
  name (`-`, `version:` or `v:`, `*`) and after it (`:grade`): git checks each ref's signature to sort them.
- **rev-list's `--pretty` and `--format`** with `%+G`, `%-G` or `% G`, which git reads as `%G`, or with a
  name that is not one of git's own, whole and in lower case: `raw`, `medium`, `short`, `email`, `mboxrd`,
  `fuller`, `full`, `oneline` and `reference`. Any other name may be a `pretty.<name>` the configuration
  defines, as a format that checks a signature, and so may git's own cut short (`mediu`) or, before git
  2.56, in another case (`RAW`). An empty value, `format:`, `tformat:` and any value with a `%` are format
  text, which git looks up nowhere.

config is not on the list: git takes its action
anywhere among its arguments, so `config -z a.b c --get` sets `a.b`, and no check of where its
options stand tells a read from a write. A caller's config needs Writes; gitrun's own
config reads, the promisor read, Who's identity read, Programs' read of the program keys,
RemoteURL's read of the remotes' urls, HookKeys' read of a file's hook and include keys,
HooksPaths' read, ScopeHookKeys' and ScopeValues' reads for each scope a file holds and each
key, and FormatPretty's `config -z --get-all format.pretty`, run without it as closed config verbs, each matched word
for word, as do Worktrees' `worktree list --porcelain -z`, the diff-tree of Changed, Names, Patch,
PatchPaths, CommitPatch and Changes, and Blame's blame
(the readers, below). A caller's own Run of one of
them is no boundary: `config --list --show-scope -z` run by a caller answers every key and value,
an extraHeader's token among them, as the caller could read the same files itself; what Programs
takes out, it takes out of what it hands on.

On every verb, with or without Writes:

- a caller's `-c` takes only a key on a short list (user.name, user.email, commit.gpgSign,
  tag.gpgSign, tag.forceSignAnnotated, transfer.fsckObjects, fetch.fsckObjects), and a transport's
  keys (core.sshCommand, ssh.variant, credential.helper and the http keys Verb's doc names) only on
  a Transports verb; include.path, includeIf and every key gitrun pins, gc.auto and
  maintenance.auto among them, are off it;
- cat-file's `--textconv`, tag's `--trailer`, and init's `--template` and `--no-template` (which
  sets the template back to none, so init copies the folder init.templateDir or git's own names)
  are refused, whole, cut short, with `=` or at a slot a value could complete to one: the first two run a program the
  repository's configuration names under a name of its own choosing (`diff.<driver>.textconv`,
  `trailer.<key>.cmd`), which no pin can stand over, so not even Writes takes them; a
  `--template` folder's config, hooks among it, becomes the new repository's, and git takes the
  last `--template`, so a caller's would win over gitrun's empty one;
- `--help`, `-h`, `help`, `--man`, `--web` and `--info` after the subcommand are refused, whole,
  cut short or at a slot a value could complete to one, since git turns `--help` into
  `git help`, which starts the man viewer the repository's configuration names;
- a Verb takes a transport only when it is a fetch, a clone or an ls-remote with Writes and names
  it in Transports (a lower-case letter, then letters, digits, `+`, `.` or `-`, at most 32, and
  never `ext`); no other run reaches a remote;
- the new subcommands run only in their forms, and without the options refused for each, whole,
  cut short, negated, with `=`, at a slot a value could complete to one, and, for a short option,
  alone, in a cluster of one `-` or at a slot whose fixed text is one leading `-`:
  - clone ends in its only `--`, the repository and a Path slot, the folder it makes; its
    `--upload-pack` (`-u`), `--config` (`-c`), `--recurse-submodules`, `--recursive`,
    `--template`, `--separate-git-dir` and `--bundle-uri` are refused: the first runs a program
    of the caller's verb's choosing for the remote's end, the second sets a hook or a filter in
    the new repository before its checkout, the next two clone and check out what a remote's
    `.gitmodules` names, and the last three put a folder's config or a remote's bundle in. gitrun
    adds `--template=` after clone, as after init. `--reference-if-able` is allowed;
  - fetch's `--recurse-submodules` and `--recurse-submodules-default`, and read-tree's
    `--recurse-submodules`, are refused: each runs git in a submodule, which reads the
    submodule's own configuration, where a hook no read before the verb sees can be named;
  - status's `--ignore-submodules` is refused, with no value too, but as `--ignore-submodules=all`:
    gitrun adds `--ignore-submodules=all` after status, over submodule.<name>.ignore and
    diff.ignoreSubmodules, and git takes the last value, so any other runs git status in each
    populated submodule, which reads the submodule's own configuration and attributes, and runs
    the clean filter they name on a stat-dirty file there;
  - ls-remote's `--upload-pack` and `--exec`, its other name, are refused;
  - a worktree's next word is `add`, `move` or `remove`, and it ends in its only `--`, then a
    Path slot and at most one more argument for add, two Path slots for move, or the one Path slot
    alone for remove, which is `worktree remove -- <Path>` and no other word, never `--force` or
    `-f`, and runs on no Input.Index: no `prune`, `repair` or `lock` runs, a caller's `list`
    neither (Worktrees reads it), and `remove --force` only as RemoveWorktree's own Writes verb,
    word for word, marked as gitrun's own;
  - a merge's next word is `--ff-only`, so no option before it takes it as its value, and its
    `--ff` (and so `--no-ff`), `--strategy` (`-s`), `--strategy-option` (`-X`), `--autostash`,
    `--abort`, `--quit` and `--continue` are refused; gitrun adds `--no-autostash` after merge, over
    `merge.autoStash`, so no stash is applied back through the repository's merge driver;
  - diff-tree and blame run only as gitrun's own closed verbs, Changed's, Names', Patch's, PatchPaths',
    CommitPatch's, Changes' and Blame's, word for word and slot kind for slot kind, with Writes or
    without; PatchPaths' takes one path slot or more after its `--`, each after `:(literal)`, then
    each after `:(exclude,literal)`, and runs only marked as gitrun's own, which no caller's Verb
    can be;
  - merge-tree runs only as MergeTree's own Writes verb, word for word, marked as gitrun's own,
    which no caller's Verb can be: a caller's merge-tree, with Writes or without and in MergeTree's
    words among them, is refused;
  - stash runs only as Snapshot's own Writes verb, `stash create` word for word, the same way: a
    caller's stash, in Snapshot's words among them, is refused;
  - diff runs only as WorkDiffers' own Writes verb, word for word, the same way: a caller's diff,
    in WorkDiffers' words among them, is refused;
  - archive runs only as Archive's own Writes verb, word for word, the same way: a caller's
    archive, in Archive's words among them, is refused.

A checkout, worktree add's, merge --ff-only's and clone's, writes the work tree through the filters
the repository's attributes and configuration name (`filter.<driver>.clean`, `.smudge` and
`.process`). worktree add and merge --ff-only write an index, so a filter the repository's own
configuration defines refuses them (An index write, below); one of the account's, under WithHome,
runs, no run reads the system's, and clone's new repository has no configuration of its own
before it runs. worktree add's checkout reads the configuration under the new work tree's git dir
and branch, where an includeIf `gitdir:` or `onbranch:` condition can hold that does not at the
folder, so an include.path or includeIf.<condition>.path of the repository's own refuses it too:
neither its read nor Programs at the folder sees what such an include brings in. A caller that
runs worktree add or merge --ff-only in a clone whose configuration another program can write
still reads its program keys with Programs first, and refuses the verb on any key of Use
UseCheckout.

A Transports verb runs none of the programs the repository's configuration could name for its
transport that gitrun can pin:

- `--upload-pack=git-upload-pack` after the subcommand, `fetch`, `clone` or `ls-remote`, over
  `remote.<name>.uploadpack` and `remote.<url>.uploadpack` alike: a `-c` of the key would not win,
  since git takes the first uploadpack it is given, the repository's, so the pin is the
  subcommand's own option, and a caller's `-c` of a `remote.` key is refused;
- `-c credential.helper=`, which empties git's list of helpers, `-c core.sshCommand=ssh` and
  `-c core.askPass=`, before the verb's own `-c` pairs, so a caller that needs a
  helper or an ssh command names it with its own `-c`, after the reset;
- with an AgentSocket (Input.Access, or a Transport's Access), `-c "core.sshCommand=ssh -o
  ForwardAgent=no"` after those three and before the verb's own pairs, so a ForwardAgent in the
  account's `~/.ssh/config` lends the agent to no remote's host. A caller's own core.sshCommand
  stands over it as it is written, and has to hold that option itself;
- with a Helper (the same two places), `-c credential.helper=<its line>` there instead, so it is the
  run's only helper: the empty one before it drops each `credential.helper` and
  `credential.<url>.helper` git has read, and one of the caller's own beside it is refused;
- with Login, the account's own helpers, after the resets and before the verb's `-c` pairs:
  before the run, gitrun reads each `credential.helper` and `credential.<url>.helper` key of the
  account's global configuration, under WithHome, its includes not followed, and gives each back
  as `-c <key>=<value>`, in git's order, so the account's helpers run and the repository's stay
  reset. With NoAccount, those pairs are all that the run and its hook read take of the account's
  configuration: GIT_CONFIG_GLOBAL is still the null device, so no hook, address rewrite or other
  key of the account's reaches the run, and the home is still the account's, so a helper finds its
  own login. Files a transport reads from that home (curl's `.netrc`, a store helper's
  `.git-credentials`) are still read, as for any NoAccount verb; only NoHome or Input.Home takes
  them away. ssh takes `~` from the account and never from HOME, so neither takes `~/.ssh/config`
  away: a core.sshCommand with `-F` does. A Login verb on a Git made without WithHome, or with NoHome or Input.Home, is
  ErrSlots; Login on a verb with no Transports is ErrUnknownVerb; an entry git prints with no
  value, or a key that holds an `=` (a `-c` pair is cut at its first), is a `*Failed`, and no
  run starts. The observer's Ran.Argv shows each such pair's key with no user or password, as
  Programs answers it, and `<from the account>` for its value, which can hold a password; git's
  own stderr, which an `*Exited` quotes, may still name a helper git cannot start;
- GIT_ASKPASS empty, under gitenv's GIT_TERMINAL_PROMPT=0, so a prompt of git's for a user name or a
  password runs nothing and fails: git takes the first of GIT_ASKPASS, core.askPass and SSH_ASKPASS
  that is set, and an empty one as no program. SSH_ASKPASS, which ssh reads and git never reaches
  here, is gitenv.NoProgram;
- GIT_PROXY_COMMAND empty, which git reads before any configuration and then takes no
  `core.gitProxy`, so a git:// fetch connects without the repository's proxy program (a `-c` of the
  key would lose, as with uploadpack).

It cannot pin `url.<base>.insteadOf` and `pushInsteadOf`, which rewrite the address, or
`credential.<url>.*`. A Transports verb is for a repository whose config the caller wrote, such as
gragas' own cache, never a tree from a pull request. A caller that did not write the config, such
as one whose clone others can write, reads its program keys with Programs, below, and refuses the
fetch or the checkout on one; gitrun holds no key the more for it.

A verb whose Transports names `file` runs only on a git with the fix for a local fetch or clone:
2.39.4, 2.40.2, 2.41.1, 2.42.2, 2.43.4, 2.44.1 or 2.45.1 or later on its line, or 2.46 or later, as
git's own release notes for each give it (`Documentation/RelNotes/<version>.txt` in git's
repository). A git without it runs upload-pack in the repository fetched from and reads that
repository's configuration whoever owns it, so a partial clone there can fetch lazily and run its
hooks, out of reach of every pin above. On any other git the verb is a `*NotReady`, FileTransport,
naming the version found and the fixed releases, with `git version` alone run. 2.38 has no fixed
release, so all of it is refused. The check keys on the transport, as GIT_ALLOW_PROTOCOL does, not
on the remote's words: a remote's name, or a `url.<base>.insteadOf`, can make any remote a local
path. A verb whose Transports names no `file` runs on any git.

The format check is not the guard against a signature's program: the pins of the gpg programs
below are, and the check refuses the forms it can name.

Each run is:

- the git at the path given to New, or the one WithCheck answers, never one found on PATH;
- a Transports verb's resets (above), then a Login verb's helper pairs, then the verb's `-c` pairs, then `--no-replace-objects -c core.commitGraph=false --no-optional-locks
  -c core.fsmonitor=false -c advice.graftFileDeprecated=false -c protocol.allow=never
  -c safe.bareRepository=explicit -c gc.auto=0 -c maintenance.auto=false`, then core.editor,
  sequence.editor, gpg.program, gpg.openpgp.program, gpg.x509.program, gpg.ssh.program,
  gpg.ssh.defaultKeyCommand and core.alternateRefsCommand gitenv.NoProgram, after the pairs so no
  verb can take one back (git takes a key's last `-c`), with `--no-lazy-fetch` first on a verb that
  reads objects, on git 2.44 or later;
- `-c core.hooksPath=<Input.Hooks>` and `-c hook.<event>.enabled=false` for each of the 28 events
  githooks(5) names, after the prefix on a Writes verb, so no hook in the repository's .git/hooks,
  in a folder its own core.hooksPath names, or of the account's runs. With them go `-c
  submodule.recurse=false -c fetch.recurseSubmodules=false`, and fetch takes `--no-recurse-submodules`
  after it, over its on-demand default: a git run in a submodule reads the submodule's own
  configuration, which the hook read below, run in the repository, never sees. A git before 2.54 runs no
  hook a configuration names. Every Writes verb first reads `config -z --get-regexp
  ^(hook\.|include\.path$|includeif\..+\.path$)` as its own run reads it (its Bare, home and
  account), and one whose configuration names any `hook.<name>.command` or `hook.<name>.event`,
  with a name or none, on a git that `git version`, read then, gives as 2.54 or later, is
  NotReady, HookConfig, and starts nothing (the bands), but on 2.56 where no hook it
  names can fire for the verb (below): no pin takes a command key back, and an
  event whose name a configuration gives a hook of its own is no switch for that event, so the
  `hook.<event>.enabled` pins, which 2.55 and later read, are a second guard. Where the read
  lists an `include.path` or `includeIf.<condition>.path`, on 2.54 and later, the file each names
  is read as though its condition held, since the verb's git may meet a condition the read's
  folder does not: clone's `includeIf "gitdir:"` of the new repository, worktree add's
  `includeIf "onbranch:"` of the branch it checks out. `config -z --show-origin --type=path` lists
  each path, `~` and `%(prefix)` expanded by git, a relative one put after the folder of the file
  that names it as text, as git joins it, so on Unix a `..` after a link climbs from where the link
  leads, as for a stow-style `../` include from a file in a linked folder.
  A relative path of the repository's own configuration is read from the run's folder, as git
  prints its origin there; run below the work tree's top, git reads it from the top, and gitrun
  refuses nothing for what that file names. gitrun reads each file through its links, a regular
  file of at most 64 KiB, opened with no wait for a pipe, and hands it to `config -z --no-includes
  --file -` on stdin, its include paths a second time with `--type=path`, and each include it names
  is read in turn, each file once and 64 at most. A file that cannot be read (an
  include from no file, a path that starts `:(optional)`, which an include reads as it stands, or
  that `--type=path` does not print, one git takes as absolute and Go does not, such as Windows'
  `C:x`, on Windows one whose `..` after a link names another file than its text, which Windows
  reads first, a folder, a pipe, one past 64 KiB, one git cannot read as a configuration, a 65th),
  is HookConfig, and the hooks a file names are weighed with the configuration's own; one that is
  not there names nothing, as git skips it.
  On git 2.56 alone, the git CI runs, a Writes verb whose hooks can fire for no event its run
  fires is no HookConfig (hookExempt). Its subcommand, in its form, has a row of hookRows, the
  events git's run of it may fire: init, update-ref and tag reference-transaction; read-tree,
  update-index, write-tree, status, diff, stash create and worktree remove post-index-change;
  fetch reference-transaction and pre-auto-gc; merge --ff-only those two, post-index-change and
  post-merge; clone and worktree add reference-transaction, post-checkout and post-index-change;
  config, hash-object, commit-tree, ls-remote and worktree move none. A row may name an event in
  doubt, never leave out one the run fires: TestEachHookRowNamesEveryEventItsRunFires runs each
  row's verb on the git each system's CI runs, with a hook on every event and the enabled pins
  taken off, and fails on an event off its row. Every hook named, the included files' too, has a
  hook.<name>.event that is one of the 28 events exactly and off that row (an empty one, which
  empties the name's list, is passed over); each name with a command has one; no key is
  hook.command or hook.event with no name, or set with no value; and no hook takes an event's name
  in any case, so the hook.<event>.enabled pin, which 2.55 is the first to read, stands between
  each event and its hooks. A hook switched off is weighed as one switched on. 2.54, which has no
  such switch, 2.55, which has it but on which no CI job runs the table's check, and a git past
  2.56, whose events the table was not read from, refuse as before, as does a subcommand with no
  row (the reads, diff-tree, blame, merge-tree, archive, mktag, and worktree, merge and stash out of
  their forms). So an account's commit and push hooks leave update-ref, fetch, clone and the rest
  running on 2.56, and refuse them on 2.54 and 2.55.
  Nothing the reads find reaches the argv, and gitrun's own hash-object for WorkObjects, which
  fires no hook event, runs without them. The reads and the verb are separate processes, so a
  hook key or include written to the configuration after the reads and before the verb starts is
  not seen;
- `--upload-pack=git-upload-pack` after the subcommand of a Transports verb; `--template=` after
  init and clone (after the upload-pack pin), which copies no template, so no config of a folder
  `init.templateDir`, `GIT_TEMPLATE_DIR` or git's own templates name becomes the new repository's:
  the hook read runs before them and cannot see one; and `--no-autostash` after merge;
- for init, before anything starts, a git dir that is already there and is no empty folder (a link
  is none) is NotReady, InitGitDir: init would read what it holds, a `config` (with a HEAD or
  without) or a `commondir` naming another git dir's, as the new repository's, and the hook read,
  run where there is no repository yet, cannot see a hook it names. The git dir is a Bare verb's folder, the folder init's words name, or the run's folder
  when they name none, with `--bare`, and that folder's `.git`, and a `--separate-git-dir`'s,
  without it. gitrun reads the folder from `-q`, `--quiet`, `--bare`, `--shared`, `-b` with its
  value, a whole `--shared=`, `--object-format`, `--ref-format`, `--initial-branch` or
  `--separate-git-dir` with its value, `--`, and one folder, absolute or local to the run's
  (filepath.IsLocal); any other word of init's, a cut-short or negated option or a cluster among
  them, is ErrUnknownVerb. The check and init are two steps, so a config written between them is
  not seen;
- init runs with no home or system configuration (GIT_CONFIG_GLOBAL the null device, after the
  home, and GIT_CONFIG_NOSYSTEM), so a home's `includeIf "gitdir:..."`, which holds only once init
  has its git dir, names nothing to it. It honours no home or system key but `init.defaultBranch`:
  under WithHome, for a verb without NoAccount or NoHome and with no Input.Home, Run reads the
  last one of the home's own configuration (`config --global`, its includes not followed) before
  init, and passes it as `-c init.defaultBranch=`. That value may decide the new repository's
  branch, and nothing else: it is read as a Rev, and one that is no Rev is ErrBadRev, started no
  init;
- in an environment of gitenv.Env over the system's own part (proc.SystemEnv), with
  GIT_GRAFT_FILE the null device, LC_ALL=C, GIT_ALLOW_PROTOCOL the verb's Transports joined by `:`
  or `-`, which names none, GIT_NO_LAZY_FETCH=1, and GIT_EDITOR and GIT_SEQUENCE_EDITOR
  gitenv.NoProgram, and GIT_ASKPASS and GIT_PROXY_COMMAND empty and SSH_ASKPASS gitenv.NoProgram on a
  Transports verb, with SSH_AUTH_SOCK its AgentSocket where it is given one, then the home: WithHome's folder, or Input.Home under gitenv.NoHome for a NoHome
  verb or a Writes verb handed one; GIT_CONFIG_GLOBAL the null device for a NoAccount verb and for init;
  GIT_INDEX_FILE for an Index verb; GIT_DIR the folder for a Bare verb; then Input.Env;
- through proc.Run, in a process tree of its own that is killed whole when the run ends, with a
  deadline (10 s, or what WithDeadline sets, and twelve times it for a Long verb, 120 s without
  WithDeadline, as RemoteRefs', RemoteRefsOf's and FetchTag's runs on the remote and Archive's and
  BlobTo's streams have), stdout capped at the verb's Max and stderr at 4 KiB. A Writes verb that is
  not Long may set its own Deadline, from 10 s to MaxDeadline (15 minutes), for a clone or a
  worktree add of a large repository; WithDeadline shortens it too, to the Deadline times
  WithDeadline's value over 10 s. A Deadline run that is
  ended is given 5 s between SIGTERM and the kill where proc holds a grace (Unix), so git removes its
  locks and a clone its half-made folder; on Windows, where proc holds none for a run without a
  terminal, it is killed at once, as every other run is.

What git printed past a cap is ErrPastCap, never the output cut short; a run past its deadline is
ErrDeadline; an exit other than 0 is an *Exited, whose text quotes git's stderr.

## How a subcommand joins the list

The list of subcommands is what gitrun allows, so each one it gains grows what a caller's Verb can
reach. A subcommand joins on these rules, and on no fewer:

1. It is git's own built-in, never a script, a helper or an alias, so the word names one program
   whatever the repository's configuration says.
2. It joins as Writes-only: it runs only under Writes, with the hooks folder pinned and the hook
   read before it.
3. It joins reads (the table under One set of rules) only when no option of it writes or runs a
   program, and each option that does is added to the refused long options, the refused short
   letters or the program-running options first, with a refusal test of each.
4. A subcommand whose action cannot be told from its arguments (config, which takes its action
   anywhere among them) runs only as a closed verb of gitrun's own, matched word for word and slot
   kind for slot kind, behind a typed method; no caller's Verb of it runs without Writes.
5. Every row of "Every key whose value git runs" gets an answer for it: pinned, refused, out of
   reach, or not held. Each answer has a test that runs a real git with a program planted for
   every key of the table, in the repository's configuration and attributes, its hooks folders and
   a template, each leaving a mark that names its key: no mark is left but a not-held key's.
6. A subcommand that reaches a remote takes Transports, with the upload-pack pin and the resets
   above, and `ext` stays refused.

The subcommands that joined under these rules:

| Subcommand | Runs as | Holds |
|---|---|---|
| clone | Writes, Transports; `... -- <repository> <Path>` | `--upload-pack=git-upload-pack` and `--template=` added; `-u`, `-c`, `--recurse-submodules`, `--recursive`, `--template`, `--separate-git-dir`, `--bundle-uri` refused |
| ls-remote | Writes, Transports | `--upload-pack=git-upload-pack` added; `--upload-pack` and `--exec` refused |
| worktree | Writes; `add ... -- <Path> [<commit>]`, `move ... -- <Path> <Path>`, `remove -- <Path>` | no other action; add, an index write, refuses a filter of the local or worktree scope, and the checkout's other filters are not held (below); remove, never forced, runs on no Input.Index and refuses a filter of the scopes its clean check's status reads in the tree (below); `remove --force -- <Path>` is RemoveWorktree's own Writes verb alone, with an empty hooks folder |
| merge | Writes; `--ff-only ...` | `--no-autostash` added; `--ff`, `--no-ff`, `-s`, `-X`, `--autostash`, `--abort`, `--quit`, `--continue` refused; an index write, it refuses a filter of the local or worktree scope |
| diff-tree | Changed's, Names', Patch's, PatchPaths', CommitPatch's and Changes' closed verbs alone | Changed's `--name-only --no-renames --no-ext-diff --no-textconv`, two object names; Names' `-r -z --name-only`, then `--no-renames` or `-M --diff-filter=d`, then `--no-ext-diff --no-textconv`, two tree names; Patch's `-r -p -M --irreversible-delete` and the patch guard `--text --no-ext-diff --no-textconv --no-color --src-prefix=a/ --dst-prefix=b/ --ignore-submodules=none --unified=0`, two object names; PatchPaths' Patch's words and two object names, then `--` and one path of a tree or more, each Include path after `:(literal)`, then each Exclude path after `:(exclude,literal)`; CommitPatch's `-r -p --irreversible-delete --root --diff-merges=first-parent --no-commit-id --no-renames` and the patch guard, one object name; Changes' `--stdin -r -z --raw --no-renames --root --diff-merges=first-parent --always --no-ext-diff --no-textconv`, full commit names on stdin alone, each checked as a commit's first |
| blame | Blame's closed verb alone | `--line-porcelain --no-textconv --ignore-revs-file=`, an object name and a tree's path |
| merge-tree | MergeTree's own Writes verb alone, with an empty hooks folder | `--write-tree --name-only --no-messages -z --end-of-options`, two commits' object names; after Programs' read finds no `merge.<driver>.driver` and no clean, smudge or process filter of the local or worktree scope |
| stash | Snapshot's own Writes verb alone, with an empty hooks folder and the hook read | `-c user.name=gitrun -c user.email=gitrun@invalid -c commit.gpgSign=false stash create`, and argv's author and committer pins; after Programs' read finds no clean, smudge or process filter of the local or worktree scope, and the index no checked-out submodule |
| diff | WorkDiffers' own Writes verb alone, with an empty hooks folder and the hook read | `--quiet --no-ext-diff --no-textconv --ignore-submodules=all --end-of-options`, a commit's object name, `--` and a tree's path; after Programs' read finds no clean, smudge or process filter of the local or worktree scope |
| archive | Archive's own Writes verb alone, with an empty hooks folder; it fires no hook event, so no hook read | `--format=tar --end-of-options`, a commit's object name; after Programs' read finds no smudge or process filter of any scope git reads |
| mktag | MakeTag's own Writes verb alone, with an empty hooks folder; it fires no hook event, so no hook read | `mktag` and no other word, the tag's text on stdin, of an object MakeTag resolved and whose type it read; update-ref then names the tag as MakeTag's own verb |

worktree add, merge `--ff-only` and clone each check out a tree, through filters gitrun holds only
as an index write (below) holds them: the caller's Programs read comes first (under One set of
rules).

## Every key whose value git runs

Each key of git 2.56.0's configuration whose value git runs as a program or a shell line, or that
names where a fetch goes, through what or as whom, and what holds it off a run of gitrun's. A pin
is gitenv.NoProgram for a key that takes one value, the last given, so gitrun's `-c`, after the
repository's and the verb's, stands: the null device on Linux and macOS, and on Windows a path below
the system's own kernel32.dll. Running it fails and starts nothing. On Windows git then prints
`cannot spawn` and the path; an empty value is no pin there, since git for Windows looks for an
empty name on PATH as `.exe`. core.askPass alone is empty, which git takes as no program. Out of
reach means no subcommand gitrun runs, with the options it takes, reads the key.

The keys in code are this table: Programs answers a key of the configuration by the row that names
it, with the row's Use, and hooksOff refuses the hook rows. A test holds the two equal, key for
key and Use for Use. A row's key names its section and its name in any case, as git reads them:
`<x>` is a subsection, any; `[<x>.]` is one or none; a name `<x>` is any name with no subsection;
and `*` is every key of the section. A url, http or credential key's subsection is an address,
and Programs answers it with no user name or password. Each key has one Use, and a step runs more
than its own: a checkout runs the checkout and hook rows, and a fetch the fetch rows, gc's among
them through the auto maintenance a fetch ends in.

| Key | Held by | Use |
|---|---|---|
| `core.editor`, `sequence.editor` | pinned, and GIT_EDITOR and GIT_SEQUENCE_EDITOR, which git reads first, gitenv.NoProgram | read |
| `gpg.*`: gpg.program, gpg.openpgp.program, gpg.x509.program, gpg.ssh.program, gpg.ssh.defaultKeyCommand | pinned; a format that checks a signature is refused besides | read |
| `core.alternateRefsCommand` | pinned: git runs it through the shell for rev-list `--alternate-refs`, an `--alternate-refs` line on rev-list `--stdin`, a fetch's negotiation, and the check of what a fetch or clone brought, where the repository has an alternate | fetch |
| `core.fsmonitor` | pinned to false, which holds it on the checkout of worktree add, merge `--ff-only` and clone | checkout |
| `core.hooksPath`, and the hooks folder | pinned to Input.Hooks on a Writes verb; a verb without Writes runs only reads, which run no hook | hook |
| `hook.[<name>.]command`, `hook.[<name>.]event` (git 2.54 and later) | refused: a Writes verb on 2.54 and later whose configuration names any hook.<name>.command or hook.<name>.event is NotReady, HookConfig, but on 2.56 where every hook it names is on an event off its verb's row of hookRows (hookExempt); `hook.<event>.enabled=false` for every event, which git 2.55 and later read, is a second guard | hook |
| `gc.recentObjectsHook` | gc.auto=0 and maintenance.auto=false, pinned, and both off the caller's `-c` list, so no write ends in auto maintenance; the key takes several values, and a `-c` adds to the repository's rather than replacing them, so no pin of its own could stand; neither gc nor maintenance is on gitrun's list; a caller's fetch ends in auto maintenance, which can run it | fetch |
| `diff.<driver>.textconv` | cat-file `--textconv` refused on every verb; blame runs only as Blame's closed verb, with `--no-textconv`, since blame runs it by default, and diff-tree only as its closed verbs, each with `--no-textconv`, which plumbing diff-tree is besides; no diff or log subcommand is on the list | read |
| `trailer.<key>.cmd`, `trailer.<key>.command` | tag `--trailer` refused on every verb; no commit or interpret-trailers subcommand is on the list | read |
| `filter.<driver>.clean`, `filter.<driver>.smudge`, `filter.<driver>.process` | held for the repository's own configuration: a verb that writes an index (update-index, read-tree, write-tree, merge `--ff-only`, worktree add, WriteTree, Snapshot, WorkDiffers) is NotReady, FilterConfig, where the local or worktree scope sets a clean, smudge or process filter, and worktree add where it sets an include.path or includeIf.<condition>.path too, which its checkout reads under the new work tree's git dir and branch; Status where it sets a clean or process filter, and MergeTree where it sets any of the three; no run reads the system scope (GIT_CONFIG_NOSYSTEM), the command scope is gitrun's own pins, and the global scope is the account's only under WithHome, where its filter runs where git runs it, as does the clone's checkout; a caller's status, which refreshes the index in memory and reads a racily clean entry's file again (in the repository alone: gitrun adds `--ignore-submodules=all` after it, so no status runs in a submodule), a caller's hash-object without `--no-filters`, which cleans the file for its path, a caller's Writes ls-files `-m` or `--modified`, which cleans each file it compares, and a caller's Writes cat-file `--filters`, which runs the smudge or process filter for the path it names (both refused only without Writes), write no index and run a filter of any scope, the repository's own among them, where git runs it, with no read first; WorkObjects hashes with `--no-filters`; a caller reads Programs before a checkout verb in a clone another program can write, and refuses it on a key of this Use | checkout |
| `man.viewer`, `man.<tool>.cmd`, `man.<tool>.path`, `help.browser`, `web.browser`, `browser.<tool>.cmd`, `browser.<tool>.path` | `--help` and its kin refused; help and instaweb are not on the list | read |
| `core.sshCommand`, `core.askPass` | no transport without Transports; on a Transports verb, reset before the verb's own `-c` pairs, core.sshCommand to `ssh -o ForwardAgent=no` with an AgentSocket | fetch |
| `credential.*` | no transport without Transports; on a Transports verb, credential.helper is reset before the verb's own `-c` pairs, and credential.<url>.helper and the rest are not held; Programs answers each value as `""`, since a helper line can hold a password | fetch |
| `core.gitProxy` | GIT_PROXY_COMMAND empty on a Transports verb; no transport without one | fetch |
| `remote.<name>.url`, `remote.<name>.pushurl` | not held on a Transports verb; no transport without one; Programs answers the address with no user name or password | fetch |
| `remote.<name>.uploadpack` | `--upload-pack=git-upload-pack` on a Transports verb; clone's `--upload-pack` (`-u`) and ls-remote's `--upload-pack` and `--exec` refused on every verb | fetch |
| `init.templateDir`, GIT_TEMPLATE_DIR, and a template's config | `--template=` after init and clone, which copies no template; init's `--template` and `--no-template`, and clone's `--template`, refused on every verb; init reads no home configuration | read |
| hook.<name>.command in a config already at init's git dir, or a common dir's its commondir names, or in a home's include | init's git dir already there, and no empty folder, is NotReady, InitGitDir; init runs with no home or system configuration | hook |
| `remote.<name>.vcs` | GIT_ALLOW_PROTOCOL names no helper but a Transports verb's, and never ext | fetch |
| `protocol.[<name>.]allow` | GIT_ALLOW_PROTOCOL, which git reads over every protocol.* key, names no transport without Transports and only the verb's with it; protocol.allow=never is pinned besides | fetch |
| `url.<base>.insteadOf`, `url.<base>.pushInsteadOf` | not held on a Transports verb; no transport without one; pushInsteadOf is read by a push alone, and push is not on the list; Programs answers the base and the value with no user name or password, and RemoteURL the url configured, not rewritten | fetch |
| `http.[<url>.]proxy`, `remote.<name>.proxy` | not held on a Transports verb; no transport without one; Programs answers the address with no user name or password | fetch |
| `http.[<url>.]extraHeader`, `http.[<url>.]cookieFile`, `http.[<url>.]sslCert`, `http.[<url>.]sslKey`, `http.[<url>.]sslCAInfo`, `http.[<url>.]sslCAPath`, `http.[<url>.]pinnedPubkey`, `http.[<url>.]proxySSLCert`, `http.[<url>.]proxySSLKey`, `http.[<url>.]proxySSLCAInfo`, `http.[<url>.]curloptResolve` | not held on a Transports verb; no transport without one; Programs answers an extraHeader with no value, since a header carries a token | fetch |
| `uploadpack.packObjectsHook` | out of the repository's reach: git reads it only from protected configuration (system, global, the command line), never the repository's, and only upload-pack runs it, for the remote's end; a file:// fetch, clone or ls-remote runs that end here, under the account's own configuration, WithHome's, where the key is the account's to set | read |
| `remote.<name>.receivepack` | out of reach: push is not on the list | fetch |
| `sendemail.*`, `imap.tunnel` | out of reach: send-email and imap-send are not on the list | read |
| `core.pager`, `pager.<cmd>` | out of reach: git starts a pager only when stdout is a terminal, and a run's stdout is a pipe | read |
| `diff.external`, `diff.<driver>.command`, `diff.tool`, `difftool.<tool>.cmd`, `merge.tool`, `mergetool.<tool>.cmd`, `interactive.diffFilter` | out of reach: diff-tree runs only as its closed verbs, each with `--no-ext-diff`, which plumbing diff-tree is besides, and no diff, difftool, mergetool or add subcommand is on the list | read |
| `merge.<driver>.driver` | merge runs only with `--ff-only`, which merges no content, and gitrun's `--no-autostash` after it, over merge.autoStash, so no stash is applied back; merge's `--ff` (so `--no-ff`), `--strategy`, `--strategy-option` and `--autostash` refused on every verb; read-tree -m merges trees alone; merge-tree runs only as MergeTree's own verb, which is NotReady, MergeDriverConfig, where the repository's own configuration sets a driver | checkout |
| `alias.*` | out of reach: the subcommand is a word from gitrun's list of git's own commands, which no alias stands in for | read |
| `submodule.<name>.update`, `guitool.<name>.cmd` | out of reach: submodule and gui are not on the list, and clone's `--recurse-submodules` and `--recursive` are refused on every verb, fetch's and read-tree's `--recurse-submodules` too, and every Writes verb runs with `submodule.recurse=false` and `fetch.recurseSubmodules=false` | read |

## The bands

Ready and every verb that reads objects first read `git version`, kept for each git path while the
file there is the same file, of the same size and modification time. The hook read before a
Writes verb keeps its keys only on the prints of the files it reads (the kept configuration
reads, below), and reads `git version` every time one is found, since a launcher such as macOS's /usr/bin/git stays the same file while the git it starts
changes.

| git | What runs |
|---|---|
| before 2.38 | nothing that reads objects: NotReady, TooOld |
| 2.38 to 2.43 | the repository's configuration is read for a promisor remote (extensions.partialClone, or a remote's promisor or partialclonefilter, which git takes for one alone), with GIT_DIR at the folder for a Bare verb, as the verb runs; one named is NotReady, PartialClone, and none runs the verb with no `--no-lazy-fetch`, which these gits do not have |
| 2.44 and later | the verb, with `--no-lazy-fetch` first, so a partial clone fetches no missing object |
| any, for a Writes verb | the configuration's hook.* keys are read first, as the verb's run reads them; one naming any hook.<name>.command or hook.<name>.event has `git version` read then, and on 2.54 and later is NotReady, HookConfig, but where hookExempt holds on 2.56; before 2.54, or with none, the verb runs. These gits run the hooks a configuration names beside the hooks folder, and no pin takes a command key back; before 2.54 git runs no such hook. WorkObjects' hash-object and RemoteRefs' ls-remote fire no hook event and run without the read, keeping the hooks folder and the hook.<event>.enabled pins; a caller's Writes verb of the same words is read |
| any, for a verb that writes an index | after the hook read, the configuration is read as Programs reads it, as the verb's run reads it; a clean, smudge or process filter of the local or worktree scope is NotReady, FilterConfig, and so, for worktree add, is an include.path or includeIf.<condition>.path of those scopes, and the verb never starts; with none, it runs |

A verb that reads no object and writes nothing runs on any git. Ready reads root as a verb without
Bare does, so a bare repository's configuration is read only by a Bare verb's own check. A lazy fetch is held off on every verb and every git
besides: GIT_ALLOW_PROTOCOL names no transport but a Transports verb's, and git puts it over every
protocol.* key, so neither a verb without Objects that reads a missing object nor a
remote-object-info line on cat-file's stdin reaches a remote; GIT_NO_LAZY_FETCH=1 says it again to
git 2.44 or later.

## The kept configuration reads

A Git keeps the output of its own configuration reads, and of the work-tree reads Status makes
before its run, against a print of every file the read can read (go-files fileprint): the reads
config-programs, work-top, top-level, git-dir, config-promisor, config-hooks, config-includes,
config-included, config-included-paths and config-helpers, each marked so by gitrun where it makes
the read (a caller's Verb of the same name is a caller's), never a Writes verb, and a caller's
only as [the kept reads across processes](#the-kept-reads-across-processes) say. A read whose
git, folder, argv, whole environment and stdin match a kept one, with no file of its print moved,
starts nothing and answers what git printed then; every check of gitrun's (the hook read, the
filter read, Programs, the work-tree reads) judges those bytes as it judges a run's. WithOnRun is
called for each process started, so a kept read is not seen there. The caller's verb, Status's
status and a fetch, always runs.

A read's files are:

- the git at the path, so a git replaced in place reads again;
- `<folder>/.git` where it is a file, the git dir it names or the `.git` folder, the git dir's
  HEAD (an includeIf `onbranch:` reads it), config.worktree and commondir, and the common dir's
  config. A `.git` folder is not a file of the set: git makes and removes files in it on every
  write;
- WithHome's `.gitconfig` and `.config/git/config`, or a GIT_CONFIG_GLOBAL file; gitenv sets
  GIT_CONFIG_NOSYSTEM=1, so no system file is read;
- the file each include.path and includeIf.<condition>.path names, under any condition and there
  or not, read with `--show-origin` after the files above are stat'ed, and read again until the set
  stands.

A file there or not, its size, its modification and change times, its device and inode are its
print. A read is kept only when its print is settled: no file's time within fileprint.Settle (2 s)
of the read's start, so a file written twice in one tick of its clock is read again. Nothing is
kept:

- on Windows, whose stat gives no change time, so a writer that keeps a file's size and sets its
  modification time back leaves its print as it was (configs_windows.go);
- for a folder with no `.git` of its own, as below the top of a work tree, or whose `.git` folder
  git takes for no repository (HEAD no regular file in it, objects or refs no folder in its common
  dir), where git looks in the folders above;
- under an environment that names GIT_DIR, GIT_WORK_TREE, GIT_COMMON_DIR, GIT_CONFIG,
  GIT_CONFIG_SYSTEM, any other GIT_CONFIG_* but GIT_CONFIG_GLOBAL and GIT_CONFIG_NOSYSTEM,
  XDG_CONFIG_HOME, GIT_CEILING_DIRECTORIES or a name twice, or that lacks GIT_CONFIG_NOSYSTEM=1:
  so no Bare verb's read and no read of no repository;
- where an include names a path gitrun does not follow as git does: `~user/`, `%(prefix)/`, an
  empty value, or one from no file;
- for a read that exited but 0, or 1 with nothing on stderr (no key matched).

A Git keeps at most 256 reads and 256 sets, the oldest dropped first. Ownership is not in a print:
a repository whose owner changes keeps its reads, and the verb that runs makes git's own
safe.directory check. A file system whose server's clock runs ahead of the host by more than
Settle, as an NFS or SMB server's may, can settle a file changed just before the read. A FAT or
exFAT file system on Linux keeps no change time of its own and reports the modification
time, so a writer that sets that time back leaves the print standing, as on Windows.

A second Status of an unchanged work tree starts status alone, where it started six processes;
a second fetch with Login starts the fetch alone, where it started three. Where the configuration
names a hook or an include, the hook read's `git version` still runs on each write.

## The kept reads across processes

A Git made with KeepIn(folder) also keeps reads in a go-files keep store in that folder, so a
new process, as each `skein status` is, starts no git for a read another process made while no file
of its print has moved. The store is go-files': it owns the folder's trust (the owner, the mode,
links, a second name, a torn write) and answers an entry only while the print it was put with has
not moved. The folder holds kept git answers, ref names and program paths from the configuration:
keep it per account, and never share it, cache it in CI or upload it. gitrun keeps there:

- the configuration and work-tree reads work-top, top-level, git-dir and config-promisor, and
  their read sets, on the prints above. config-promisor is kept as one fixed key where git printed
  any, never a key, a remote's name or an address. config-programs, the listing Programs and a
  Writes verb's filter check read, is kept in its process alone and never written to the folder:
  a new process reads it again, once. A run given its own environment (Input.Env), and its read
  set, are kept in the process alone, as the store would hold its variables in the key;
- a caller's read of refs, of these words alone, with no -c pair, no Input value and no
  environment of its own, on a Verb that neither writes nor reads stdin, an index or a bare git
  dir, and reaches no remote:
  - `for-each-ref`, at most one `--format` whose atoms are `refname` and `symref` (bare or with
    `lstrip=` or `rstrip=`), `objectname`, `objecttype`, `objectsize`, `tree`, `parent`,
    `numparent`, `*objectname` and `*objecttype`, with literal text, `%%` and `%xx`, and one or
    more full ref names (`refs/...`);
  - `rev-list --count`, with `--left-right` or not, of revisions each HEAD, a full ref name or an
    object name, alone, after `^`, or as `A..B` or `A...B`;
  - `rev-parse` `--show-toplevel`, `--git-common-dir`, `--git-dir` or `--absolute-git-dir` alone,
    or `--symbolic-full-name` or `--verify` of one such revision;
- HasFolder's cat-file, where the revision is HEAD or a full ref name.

Any other word runs live: a short name, which git looks up six ways; `:short`, `upstream`, `push`,
`HEAD`, `worktreepath`, `ahead-behind` or `if`; a sort; a pathspec. A caller's read's print holds
its read set and the files its refs rest on: the common dir's packed-refs, shallow,
objects/info/alternates and config, its reftable there or not, and each name's loose file, in the
git dir for HEAD and refs/worktree, refs/bisect and refs/rewritten (each folder itself, as a
prefix names it, and every name under it) and the common dir for the rest, there or not; for a prefix, every folder and file under it; and the file of each symbolic ref one
leads to, up to five. A revision of rev-list or rev-parse, and HasFolder's, names all six refs git
looks a full name up as: itself, and it under refs/, refs/tags/, refs/heads/, refs/remotes/, and
refs/remotes/ with /HEAD after, so a tag refs/tags/refs/heads/x moves a read of refs/heads/x; a name of hex digits
rests on its own file at the common dir's root too, there or not, which git reads first, in a linked worktree too. These are found again after the run, and the read is kept only where they
are the same. Nothing of a caller's is kept:

- in a repository whose config names an extensions.refStorage other than files, or a
  repositoryformatversion but 0 or 1, or names refStorage in a form gitrun's reading of the file
  does not take; or that has a reftable folder;
- where a ref's file is a link or of another kind, holds neither an object name nor `ref: ` and a
  full name, or leads through more than five symbolic refs, or a prefix holds more than 4,096
  files and folders;
- for a run whose stdout and stderr together pass 1 MiB.

`git version` is not kept across processes: a launcher, such as macOS's /usr/bin/git, stays the
same file while the git it starts changes, so each process reads it once, as it did, and every entry is kept under the version
read: a store filled through one git answers nothing to a process that reads another. An object
fetched later moves no file of a print, so HasFolder of an object name, which cat-file answers as
missing with exit 0, runs live. Nothing is kept on Windows, as above.

## The readers

What git prints for a repository it does not own is as untrusted as the repository: a tree can
name any path, and a commit any message. Each reader takes output only as git prints it, and
answers either all of it or an error and nothing:

| Output | Read as | Held to |
|---|---|---|
| ls-tree -z --long | `[]Entry` | a file, link or submodule each, its type its mode's; one object name length; a size of digits, no sign or leading zero, none for a submodule; each path after the one before in git's order, so none twice |
| ls-files -z with the format `%(objectmode) %(objectname) %(objectsize) %(stage)%x09%(path)` | `[]Entry`, and whether a path is unmerged | stage 0 to 3; each stage-0 path once; an unmerged path held as any other |
| ls-files --others --exclude-standard -z | `[]string`, Untracked's | each path NUL-ended and none empty, as it is on disk, in git's order; a nested repository's folder ends in `/`; nothing printed is an empty list, not nil |
| ls-files -z --cached, and with --ignored --exclude-from, of the match's own index | `[]string`, Excluded's | as Untracked's listing, above; then the first listing must hold every path handed to update-index, or the answer is a `*NotTaken` |
| for-each-ref | `[]Tag` | a ref under refs/tags/ whose name TagName takes, though git stores names it refuses (`-x`, `@`); each object name of the listing's length; a commit, or a tag of a commit, and nothing else (git 2.38 to 2.43 peel a tag one level, so a tag of a tag there is refused) |
| merge-base, rev-list, rev-parse | object names | each a line, of one length; a range's commit once |
| cat-file --batch, for commits | `[]Message` | each headed by the commit asked for, of the size its line gives; the message as stored: an encoding other than UTF-8 in its header, or a NUL in it, is ErrHidden, as git log would answer less |
| cat-file --batch, for Log's commits | `[]LogEntry` | as for commits, above; then the header's first author and first committer line, each with a name and an address between `<` and `>`, both there; a name or address as stored, nothing taken out |
| cat-file --batch, for blobs | `[][]byte` | each headed by the blob its listing names, of the listing's size; a missing one named |
| cat-file --batch, for BlobTo's one object | the blob, BlobTo's, on the caller's writer | a header line under 96 bytes, read before any byte is handed on: the object asked for and `missing` (a `*Missing`), or the object asked for, `blob` and a size within the caller's cap; another type is an ErrValue naming it, a size past the cap ErrPastCap with nothing written; then exactly that many bytes, handed on as they come, the newline after and nothing past it |
| config -z, for user.name and user.email | `Identity` | the last of a key set twice; each half one line, its control characters and escape sequences taken out; a key not asked for refused |
| diff-tree -r --name-only --no-renames -z | `[]string`, Changed's | each path NUL-ended and a path as above; sorted, and none twice |
| diff-tree -r -z --name-only, `--no-renames` or `-M --diff-filter=d` | `[]string`, Names' | each path NUL-ended and a path as above; in git's order, each once |
| diff-tree -p, Patch's, PatchPaths' and CommitPatch's | `[]byte` | nothing, or a file's `diff --git ` header first and its last line ended; the lines between are the files', a deleted file's its `diff --git `, `deleted file mode` and `index` lines alone |
| diff-tree --stdin -z --raw --always | `[]CommitChanges`, Changes' | each commit asked for, in the order asked, once, and no other; each change a colon, two modes of a file, a link or a submodule or `000000`, two object names of the commits' length, all zeros on the side whose mode is `000000`, and a status A, D, M or T whose sides match it; a path as above after each |
| merge-tree --write-tree --name-only --no-messages -z | `Merge`, MergeTree's | the merged tree's object name, of the commits' length, NUL-ended; then, for exit 1 alone, each conflicted path NUL-ended, a path as above, none twice; a clean merge (exit 0) prints no path |
| stash create | `string`, Snapshot's | nothing, or one object name and its newline |
| diff --quiet | `bool`, WorkDiffers' | nothing on stdout: exit 0 is false, exit 1 true, any other exit a failure |
| archive --format=tar | the tar, Archive's, on the caller's writer | not read: the bytes as git prints them, up to the caller's cap, past which the run ends |
| write-tree, rev-parse --absolute-git-dir | `string`, WriteTree's | one object name and its newline; the git dir one absolute path and its newline |
| commit-tree | `string`, CommitTree's and CommitTreeAs' | one object name and its newline |
| mktag | `string`, MakeTag's | one object name and its newline |
| hash-object -w --no-filters --stdin-paths | `[]string`, TreeOf's | one object name and its newline for each path, as many as TreeOf sent |
| blame --line-porcelain | `[]Line`, Blame's | each line's header of the commit, its number in that commit and in the file, and a count or none; one object name length; numbers of digits, the final ones from 1 with none skipped; a `filename` header, C-quoted or not, a path as above, once for each commit; the text after its tab, as stored |
| worktree list --porcelain -z | `[]Worktree`, Worktrees' | each record ended by an empty field; a field git prints and no other: `worktree`, an absolute, clean path, `HEAD` of one object name length, `branch` in UTF-8 with no control character, `bare`, `detached`, `locked` and `prunable` with a reason or none |
| config -z --no-includes --name-only --file - --get-regexp for `^(hook\|include\|includeif)\.` | `[]string`, HookKeys' | each key NUL-ended, UTF-8, with no control character, of the hook, include or includeif section and a variable past it; a file that sets none (exit 1, nothing on stderr) an empty list |
| config -z --get-regexp for `^remote\..+\.url$` | a url, RemoteURL's | only keys of that form; the first url of the name asked for, UTF-8, with no user name or password, and its control characters and escape sequences taken out |
| config -z --show-scope --get-all core.hooksPath | `[]Scoped`, HooksPaths' | pairs of a scope and a value, each NUL-ended; a scope git prints (system, global, local, worktree, command) and no other; a value as stored |
| config `<scope>` -z --no-includes --name-only --get-regexp `^(hook\|include\|includeif)\.` | `[]string`, ScopeHookKeys' | as HookKeys' |
| config `<scope>` -z [--type=bool] --get-all `<key>` | `[]string`, ScopeValues' | each value NUL-ended, as stored; read as a boolean, true or false and nothing else |

A path any of them answers is relative and slash-separated, UTF-8, at most 4096 bytes, with no
empty, `.`, `..` or `.git` part in any case, and no control character or backslash.

## The read API

The methods a caller such as gragas reads a repository through, each one or two of gitrun's own
verbs, held to every rule above, with the pins above kept on each: no protocol, no help, the gpg
programs pinned and signature atoms refused, no filter or textconv from attributes, no editor, a
caller's `-c` only from its list, and `safe.bareRepository=explicit`. Each answers all it read or
an error and nothing, and an empty list, never nil, for none.

| Method | Runs | Answers |
|---|---|---|
| `Resolve(root, rev)` | rev-parse --verify -q `<rev>^{commit}` | the commit a revision names; one naming nothing, or a tree or a blob, is a `*Missing`, matching ErrNoRev |
| `Base(root, a, b)` | merge-base --all | the one merge base; none, or more than one, is a `*NoBase` counting them, matching ErrNoBase, and none is picked |
| `Commits(root, from, to)` | rev-list --topo-order --reverse --parents | the commits of `to` that `from` lacks, each after its parents |
| `Messages(root, base, head)` | rev-list `^base head`, then cat-file --batch | each commit's message as stored; another encoding or a NUL is ErrHidden |
| `Log(root, base, head)` | rev-list --topo-order --reverse --parents `head ^base`, or `head` alone for a base of `""`, then cat-file --batch | each commit of head that base lacks, or of head's whole history, after its parents: its parents, and its author, committer and message as its object stores them, with no mailmap and never a replacement; another encoding or a NUL is ErrHidden; base and head are full object names of commits, or ErrBadRev |
| `Entries(root, rev)`, `Files(root, rev)` | ls-tree -r -z -l --full-tree, or ls-files -z with the format above for `""` | a commit's tree or the index, sorted by path; Files leaves out submodules; a listing of commits is kept for the last 64 commits read |
| `Blob(root, rev, path)`, `Blobs(root, rev, paths)` | the listing, then cat-file blob, or cat-file --batch for many | each file's bytes by its listed object; a link, a submodule or a path the listing lacks matches fs.ErrNotExist |
| `HasFolder(root, rev, folders...)` | the promisor read, once per root on a git 2.44 or later; then cat-file --batch-check, `<rev>^{tree}` and a `<rev>:<folder>/` line for each folder on stdin, no folder on argv and no listing | whether rev's tree holds a folder at each path, from its top whatever the root: a blob, a link, a submodule and no entry are false; a name matches byte for byte, as the tree does, so on a checkout that folds case or Unicode form a folder under another spelling is false; a rev that names no tree is a `*Missing`, matching ErrNoRev; a folder checkTreePath refuses is ErrBadPath and nothing runs; a repository that names a promisor remote is a `*NotReady`, Promisor, as a partial clone may lack a folder's tree and git answers it as no folder; the read's answer of none is kept on the Git, for its last 64 roots, so a promisor named later goes unseen there |
| `BlobTo(root, oid, w, limit)` | cat-file --batch, the object name on stdin | a blob's raw bytes on w as stored, no filter or textconv run and a filter of any scope no refusal, by its full object name, 40 or 64 lowercase hex and no revision; its header decides before any byte reaches w: a missing object is a `*Missing`, a tree, commit or tag an ErrValue naming its type, and a size past limit a `*Failed` matching ErrPastCap with nothing on w; a body short of its size, past it or without its newline, and a failed run, are a `*Failed` with part of the blob on w, which the caller discards; a writer's error, a short write as io.ErrShortWrite, is returned wrapped and ends the run; limit is 1 to the largest int less 97, and no copy of the blob is kept: git waits on a slow w, within a Long verb's deadline; the bytes are hashed as they pass, as git names a blob, by SHA-1 for a name of 40 digits and SHA-256 for one of 64, and a sum that is not the name is a `*Failed` after the last byte, with the whole of what was stored on w; under GODEBUG=fips140=only, which refuses SHA-1, a name of 40 digits is an error matching errors.ErrUnsupported naming the mode and starts nothing, and one of 64 is read; a name not full, a nil w and a limit out of range are an ErrValue and start nothing |
| `Tags(root)` | for-each-ref refs/tags/ | each tag with the commit it names, through tag objects |
| `TagsOf(gitDir)` | rev-parse --is-bare-repository, then Tags' for-each-ref, each as a Bare verb with GIT_DIR at gitDir | Tags' rows and order, of a bare repository; a work tree, its .git, a file or a folder that is no repository is a `*NotReady`, NoRepository, and a missing folder matches fs.ErrNotExist, each before any tag is read |
| `Who(root)` | config -z --get-regexp, word for word | user.name and user.email; one missing is NotReady, NoIdentity |
| `FormatPretty(root)` | config -z --get-all format.pretty, word for word | whether any scope git reads sets format.pretty, an include followed, the account's under WithHome alone: exit 0 true, exit 1 false; any other exit an error holding the `*Exited`; the value is never answered |
| `Programs(root)` | config --list --show-scope -z, word for word | each key of the configuration git reads at root that a row of "Every key whose value git runs" names, in git's order: the scope git read it from (system, global, local or worktree; one behind include.path is the including scope's), the key as git prints it, the value cleaned as Who's is, and the row's Use; no row of the command scope, which holds gitrun's own pins; an extraHeader's and a credential key's value is `""`; a url, http or credential key's subsection, and a proxy's, a remote's url and pushurl and a url key's value, have no user or password; a read with no local row is a `*NotReady`, NoRepository; no other key, so no other value, is answered |
| `HookKeys(path)` | a read of the file, then config -z --no-includes --name-only --file - --get-regexp `^(hook\|include\|includeif)\.`, word for word, the file's bytes on stdin, in an empty folder made for the run | each key of the file that names a hook git runs or brings in another file, in the file's order, once each time the file sets it: hook.<name>.<variable>, include.<variable> and includeif.<condition>.<variable>; no include is followed, so a file holding one cannot be read whole by it; the file is read as a regular file of at most 64 KiB reached through no link at its name, and its path never reaches git; a missing file is a `*fs.PathError` matching fs.ErrNotExist |
| `Merging(root)` | rev-parse --git-path MERGE_HEAD, then a read of that file | the commits of a merge in progress, each resolved; never a rev named MERGE_HEAD |
| `WorkObjects(root, paths)` | hash-object --no-filters --stdin-paths, no -w | each work-tree file's object name as its bytes are, `""` for a path that is no regular file reached through no link |
| `Changed(root, base, head)` | merge-base --all, then diff-tree -r --name-only --no-renames -z --no-ext-diff --no-textconv | the paths that differ between the one merge base of base and head and head, as git diff --name-only base...head names them with renames off: a rename as both its paths; none or many bases is a `*NoBase` |
| `Names(root, base, head, r)` | rev-parse of each `<rev>^{tree}`, then diff-tree -r -z --name-only, `--no-renames` (NoRenames) or `-M --diff-filter=d` (NewPaths), --no-ext-diff --no-textconv | the paths that differ between base's tree and head's, a commit or a tree each, the empty tree among them, no merge base read: NoRenames a rename as both its paths, NewPaths each path head holds that differs, a rename by its new path and no deleted path; in git's order, each once; no pathspec reaches git; a Renames off the list is ErrValue |
| `Patch(root, base, head)` | diff-tree -r -p -M --irreversible-delete and the patch guard, two object names | the patch from base's tree to head's, as git diff --text -M -D base head prints it with no context: every file as text, whatever `-diff` or `binary` says, a/ and b/ before each path, a rename as one with its lines, a deleted file as its `diff --git`, `deleted file mode` and `index` lines alone, none of its lines; no program the repository names; a header's path quoted as core.quotePath says, so a path is read from Changes; past 4 MiB, counting what is printed, is ErrPastCap, never a short patch |
| `PatchPaths(root, base, head, Paths{Include, Exclude})` | rev-parse --is-inside-work-tree --show-prefix, then Patch's diff-tree and the patch guard, two object names, `--`, each Include path after `:(literal)` and each Exclude path after `:(exclude,literal)` | Patch's patch held to the files at Include, or the whole range's when it is empty, less those at Exclude: each a path of a tree, a folder's every file under it, read as a name alone, so one that starts with `:` or `-` or holds `*`, `?` or `[` names that file, and no magic but gitrun's two fixed forms reaches git; a rename is one only with both its paths read, and with one, that path added or deleted; both lists empty, or a path in either that is empty, absolute, or has an empty, `.`, `..` or `.git` part, a backslash or a control character, is ErrValue and starts nothing; a root below the top is a `*NotReady`, BelowTop; past 4 MiB is ErrPastCap per read, with one Include path a `*Failed` naming it, so a range past the cap is read in batches of its paths, or less a file past it (Exclude) |
| `CommitPatch(root, rev)` | diff-tree -r -p --irreversible-delete --root --diff-merges=first-parent --no-commit-id --no-renames and the patch guard, one object name | the commit's patch against its first parent, a root commit's against the empty tree, every file as text, a deleted file as its header lines alone, a rename as the path it left, deleted, and the path it took; no program the repository names; a commit that changes nothing is an empty patch; past 4 MiB, counting what is printed, is ErrPastCap |
| `Changes(root, commits)` | cat-file --batch-check of the names, then diff-tree --stdin -r -z --raw --no-renames --root --diff-merges=first-parent --always --no-ext-diff --no-textconv, the names on stdin | for each commit, in the order given, each file it adds, deletes or changes against its first parent: status, both modes, both objects and the path; each of commits is a full object name of a commit by that name, or ErrBadRev and diff-tree never starts, since diff-tree reads a line of stdin as a commit and its parents |
| `Blame(root, rev, path)` | the listing, then blame --line-porcelain --no-textconv --ignore-revs-file= `<commit>` -- `<path>` | each line of the file at rev with the commit that last changed it, its path there and its numbers; blame's textconv, which it runs by default, is off, and no blame.ignoreRevsFile is read; a link, a submodule or a path the listing lacks matches fs.ErrNotExist |
| `MergeTree(root, into, commit)` | config --list (Programs), then merge-tree --write-tree --name-only --no-messages -z, two commits' object names, with an empty hooks folder | the merge of commit into into in the object store alone: the merged tree, Clean, and each conflicted path once; no ref, index or work file moves; a merge driver or a clean, smudge or process filter of the repository's own configuration is a `*NotReady`, MergeDriverConfig or FilterConfig, and merge-tree never starts; two commits with no common history are a `*Failed` |
| `Snapshot(root)` | config --list (Programs), rev-parse --is-inside-work-tree --show-prefix, the index's ls-files, then `-c user.name=gitrun -c user.email=gitrun@invalid -c commit.gpgSign=false stash create`, with an empty hooks folder | the full name of a commit of the tracked work tree over HEAD, the index's commit its second parent, or `""` when neither differs from HEAD; no ref moves, refs/stash and the stash list among them; author and committer gitrun <gitrun@invalid>, unsigned; a clean, smudge or process filter of the repository's own configuration is a `*NotReady`, FilterConfig, a submodule with anything at its folder's `.git` a `*NotReady`, Submodule, and stash never starts |
| `WorkDiffers(root, commit, paths)` | config --list (Programs), rev-parse --is-inside-work-tree --show-prefix, the commit's resolve, then, once a path in paths' order until one differs, diff --quiet --no-ext-diff --no-textconv --ignore-submodules=all --end-of-options `<commit>` -- `<path>`, with an empty hooks folder | whether the work tree differs from the commit's tree at any of paths, content compared after the clean filter an attribute names; a submodule's path is false, a path the commit holds and the work tree lacks true, and a file the index does not track is not read; no paths is false and starts nothing; a path that starts with `:` or holds `*`, `?`, `[` or `\` is an ErrValue and starts nothing, so no pathspec magic or wildcard reaches git; a clean, smudge or process filter of the repository's own configuration is a `*NotReady`, FilterConfig, and diff never starts |
| `Archive(root, commit, w, limit)` | config --list (Programs), rev-parse --is-inside-work-tree --show-prefix, the commit's resolve, then archive --format=tar --end-of-options `<commit>`, with an empty hooks folder | a tar of the commit's tree on w as git prints it, git's built-in tar, export-ignore and export-subst read from the commit, each file's content after the smudge filter an attribute names; limit is 1 to the largest int, and past it the run ends, a `*Failed` matching ErrPastCap, with part of the tar on w, which the caller discards; no copy is kept: git waits on a slow w, within a Long verb's deadline; a writer's error, a short write as io.ErrShortWrite, is returned wrapped and ends the run; a smudge or process filter of any scope git reads is a `*NotReady`, FilterConfig, and archive never starts; a root below the work tree's top is a `*NotReady`, BelowTop; a commit that starts with `-`, a nil w and a limit out of range are an ErrValue and start nothing |
| `WriteTree(root, index)` | rev-parse --is-inside-work-tree --show-prefix, then for a given index rev-parse --absolute-git-dir, then write-tree with GIT_INDEX_FILE the index, or none for `""`, with an empty hooks folder | the full name of the tree written from the index, the repository's own for `""`; a given index is an absolute, clean path of a regular file, not itself a link, whose folder, read through its links, is in the repository's own git dir (a linked work tree's own) or below the temporary folder, out of the work tree and any folder named `.git`, each read through its links, and anything else is an ErrValue, and write-tree never starts; an index with an unmerged path, or naming an object the repository lacks, is a `*Failed` that says so; a clean, smudge or process filter of the repository's own configuration is a `*NotReady`, FilterConfig, and write-tree never starts; a root below the work tree's top is a `*NotReady`, BelowTop |
| `CommitTree(root, tree, parent, message)` | the tree's and the parent's resolves, then `-c user.name=gitrun -c user.email=gitrun@invalid -c commit.gpgSign=false commit-tree --no-gpg-sign -F -`, `-p <parent>` for a parent, `--end-of-options <tree>`, the message on stdin, with an empty hooks folder | the full name of a commit of tree, with parent its one parent or none for `""`, and the message as given; author and committer gitrun <gitrun@invalid>, whatever author.*, committer.*, user.* and the process's GIT_AUTHOR_* and GIT_COMMITTER_* say; unsigned; no ref moves; a tree or parent naming nothing is a `*Missing`; one that starts with `-`, a message past 64 KiB and one holding a NUL are an ErrValue and start nothing |
| `CommitTreeAs(root, tree, parent, message, who)` | for a zero who, config --get of user.name and user.email (Who's read); then CommitTree's, with author.* and committer.* pinned to who | CommitTree's commit, its author and committer both who; a zero who is user.name and user.email of any scope, never the process's GIT_AUTHOR_* or GIT_COMMITTER_*, and a half missing there a `*NotReady`, NoIdentity, Missing the key; a half that is empty or holds `<`, `>`, a newline or a NUL is an ErrValue, with nothing run |
| `TreeOf(root, folder)` | hash-object -w --no-filters --stdin-paths of a copy of each file, read through a handle that opens no link and held to the file the walk saw, and of a copy of each link's target, with an empty hooks folder; update-index --index-info and write-tree on a temporary index of TreeOf's own, each with an empty hooks folder and the hook read | the full name of the tree, written into root, of every file below folder as its bytes are: no ignore rule, attribute, filter, end-of-line conversion or LFS; a link a link; 100755 where the owner may run a file and the system has an exec bit, and on Windows every regular file 100644; no empty folder; root's index, work tree, HEAD and refs as they were; a folder that is not absolute and clean, not a folder or a link is an ErrValue, as is a file that is not, when read, the regular file the walk saw, and a name git reads as `.git`, or a link it reads as `.gitmodules`, `.gitattributes` or `.gitignore`, by its NTFS or HFS+ rules, whole or in any piece after a backslash, at any depth and on every system, ErrGitPath, each with nothing run |
| `Worktrees(root)` | worktree list --porcelain -z, word for word | each work tree, the main one first, as git lists it |
| `SetHooksPath(root, dir)` | rev-parse --path-format=absolute --git-common-dir, then config --local --replace-all -- core.hooksPath dir, with an empty hooks folder | the local core.hooksPath set to dir as given, every value it had there replaced; a dir not absolute and clean, holding a control character or starting with `-` is an ErrBadPath, and one that, links resolved, is no folder at or below the common git dir, links resolved, an ErrValue; config never starts to write |
| `RemoveWorktree(root, tree)` | worktree list --porcelain -z and rev-parse --path-format=absolute --git-common-dir, then worktree remove --force -- tree, with an empty hooks folder | the linked work tree removed, modified or not, with its admin folder, and no clean filter or fsmonitor run; a tree Worktrees does not answer as given, the main one, a locked one, or one whose folder, links resolved, is or holds the main work tree or the common git dir, is an ErrValue, and worktree remove never starts |
| `RemoteURL(root, name)` | config -z --get-regexp `^remote\..+\.url$`, word for word | the url of the remote name as its first remote.<name>.url sets it, with no user name or password: the url configured, which url.<base>.insteadOf does not rewrite, as git remote get-url's would be; a remote named only in .git/remotes or .git/branches is not read; none is a `*fs.PathError` matching fs.ErrNotExist; the name never enters git's argv |
| `RemoteRefs(root, remote, q)` | RemoteURL's read, then, as a Login verb with Transports https, ssh and file, an empty hooks folder and no hook read, ls-remote --end-of-options remote (AllRefs), ls-remote --symref --end-of-options remote HEAD (HeadSymref), ls-remote --exit-code --tags --end-of-options remote refs/tags/<TagName> (TagRef) or ls-remote --exit-code --end-of-options remote refs/<Rev> (Ref) | each ref the remote advertises for q with its object, and HEAD's Symref for HeadSymref; for TagRef and Ref the ref named alone, whole, and none (exit 2) an empty list; a remote that is no Rev, or names no remote with a url, is an ErrValue, a TagRef no TagName an ErrBadRev, a Ref not under refs/ or the zero RefQuery an ErrValue, and none starts ls-remote; a Git made without WithHome is ErrSlots; the ls-remote is Long, 120 s without WithDeadline |
| `RemoteRefsOf(url, t, q)` | the URL's and the Transport's checks, then, as a Writes verb with t's Transports, NoHome, an empty hooks folder and no hook read, in an empty folder of its own under GIT_CEILING_DIRECTORIES, t's -c pairs after the resets, then RemoteRefs' ls-remote of q, the URL in place of the remote; AllTags is ls-remote --tags --end-of-options url | what RemoteRefs answers for q, of the remote at the URL, over the caller's transport alone: no configuration of the account's, the system's or a repository's is read, and the account's credential helpers are never; a URL that is no scheme:// of one of t's Transports nor an scp-like host:path over ssh, or that is ext::, a helper's `<transport>::`, starts with `-`, holds a NUL or a password, is ErrValue and starts nothing, as is an AgentSocket with a transport other than ssh, or a Helper with one other than https; the ls-remote is Long, as RemoteRefs' is |
| `FetchTag(root, remote, name)` | RemoteURL's read; the configuration of every scope as Programs reads it, for `fetch.bundleURI`; for-each-ref of refs/tags/<TagName>; RemoteRefs' TagRef; then, as a Login Writes verb with Transports https, ssh and file and the hook read a fetch takes, fetch --no-tags --refmap= --no-prune --no-prune-tags --no-write-fetch-head --end-of-options remote refs/tags/<name>:refs/tags/<name>, with no + | nil once refs/tags/<name> is at the object the remote advertises, the one ref written, and no FETCH_HEAD; a local tag already at it nil, with nothing fetched; one at another object an error matching fs.ErrExist that names both, the tag never moved; a tag the remote has not an error matching fs.ErrNotExist; a set fetch.bundleURI a `*NotReady`, BundleConfig, Found the key; a remote RemoteRefs refuses an ErrValue, a name TagName refuses an ErrBadRev, a Git made without WithHome ErrSlots, and none fetches; the listing and the fetch are each Long, up to 240 s in all without WithDeadline |
| `TagMessage(root, name)` | for-each-ref of refs/tags/<TagName>, then cat-file --batch | the message of the tag object refs/tags/<name> names, as stored, ended where the last line that starts a PGP, X.509 or SSH signature starts, as git's %(contents) is; a tag of a tag the named tag's own; another encoding or a NUL is ErrHidden naming the tag; a lightweight tag, a ref to a commit, tree or blob, ErrNotAnnotated; no such tag a `*Missing` |
| `MakeTag(root, name, object, message, who)` | CommitTreeAs' read of who; for-each-ref of refs/tags/<TagName>; the object's resolve and its type by cat-file --batch-check; mktag, the tag's text on stdin, with an empty hooks folder; then update-ref --no-deref --end-of-options refs/tags/<name> `<tag>` `<zero id>`, with an empty hooks folder and the hook read | the full name of the unsigned annotated tag object refs/tags/<name> now names, of object, typed as the object is, with who its tagger and message its message, a final newline added; a tag already there an error matching fs.ErrExist naming its object, refused by update-ref's zero old id too, and the tag where it was; a name TagName refuses ErrBadRev; an object not there a `*Missing`; a NUL in the message, or who as CommitTreeAs refuses it, ErrValue; nothing pushed |
| `HooksPaths(root)` | config -z --show-scope --get-all core.hooksPath, word for word | every core.hooksPath with its scope, in git's order, the last the one git runs hooks from; includes followed, as git follows them; the command scope answered; no system file read, as gitrun sets GIT_CONFIG_NOSYSTEM; none is an empty list |
| `ScopeHookKeys(root, scope)` | config `--system`, `--global`, `--local` or `--worktree` -z --no-includes --name-only --get-regexp `^(hook\|include\|includeif)\.`, word for word | the hook, include and includeIf keys of the scope's file alone, an include key answered and what its file sets not, so a file holding one cannot be read whole; ScopeCommand, the zero Scope or one past the list is ErrValue and starts nothing; none is an empty list |
| `ScopeValues(root, scope, key)` | config `<scope>` -z --get-all core.hooksPath, or -z --type=bool --get-all extensions.worktreeConfig, word for word | the key's values in the scope's file alone, extensions.worktreeConfig's as true or false; a scope as for ScopeHookKeys, and a ScopeKey off the list, is ErrValue and starts nothing; none is an empty list |
| `Status(root)` | Programs' read, then rev-parse --is-inside-work-tree --show-prefix and rev-parse --show-toplevel, then status --porcelain=v2 --branch -z --no-renames --ignore-submodules=all --untracked-files=normal | the branch (`""` and Detached on a detached HEAD), its upstream, Ahead and Behind (nil with no upstream, or one that is gone), and how many paths are Staged, Changed, Untracked and Unmerged; a clean or process filter in the repository's own configuration is a `*NotReady`, FilterConfig, naming the key; a root whose work tree git reports is not its repository's own, as Untracked reads it, a `*NotReady`, OutsideWorkTree, and no status run |
| `Untracked(root)` | rev-parse --is-inside-work-tree --show-prefix and rev-parse --show-toplevel, then `-c core.untrackedCache=false` ls-files --others --exclude-standard -z | the untracked files, relative to root, in git's order, unquoted; an ignored file left out; each file of an untracked folder by its own path; a nested repository one entry, its folder and `/`; no submodule read; none an empty list, not nil; past 4 MiB a `*Failed` matching ErrPastCap, never a short list; a root whose work tree git reports is not its repository's own, under a core.worktree that names another folder, above root, below it or beside it, or inside a git dir, a `*NotReady`, OutsideWorkTree, and no list; an exit 0 with anything on stderr a `*Failed` naming its first line, and no list; no filter run and a filter of any scope no refusal |
| `Excluded(root, folder, texts, fold)` | Files' reads; then, in a repository of its own below os.TempDir(), or in `WorkIn`'s folder, under GIT_CEILING_DIRECTORIES, with no home of the account's and an empty hooks folder, init -q, update-index --index-info of the paths, ls-files -z --cached once, and ls-files -z --cached --ignored --exclude-from=`<text>` once a text | one `Match` a text, in their order: the tracked files below folder that git leaves out by that text alone, from root and sorted, an empty list for none; or Unwritable, with fold, for a text that cannot be written in small letters; an error is for every text, and a path git takes into no index is a `*NotTaken` |
| `TopLevel(dir)` | rev-parse --is-inside-work-tree --show-prefix, rev-parse --show-toplevel and rev-parse --absolute-git-dir; where one exits 128, Programs' config --list --show-scope -z | the top folder of the work tree dir is in, dir or a folder above it, links resolved as git resolves them, absolute, clean and in this system's form (backslashes on Windows), so it is a root every method takes; in a linked work tree, that tree's top; a folder git reads no repository at, none there, a bare one, another user's or one of a format git does not know, a `*NotReady`, NoRepository, which does not say the folder is free to make one in; a dir inside a git dir, or whose work tree is not its repository's own, as Untracked reads it, a `*NotReady`, OutsideWorkTree; a configuration git cannot parse a `*Failed`, as is no repository on a git before 2.26, which lists no scopes; never `""` with nil |
| `ProgramFolders()` | `--exec-path`, git's own option and no subcommand, on Windows alone | git's own program folders, `<top>\<name>\bin` and then `<top>\usr\bin`, where git answers `<top>\<name>\libexec\git-core`, with either slash; the name is git's answer, never a list of gitrun's; an answer of another shape, an install at the top of its volume, or a folder that is not there is a `*Failed` and no folders; on every other system none, with no error, and git is not started; no answer is kept |
| `Interpreter(name)` | ProgramFolders' `--exec-path`, on Windows alone | two answers about the program a hook's `#!` line names, and no PATH is read for either. What is looked for: on Windows the name with `.exe`, or as it is where it ends in `.exe` in any case, as `node.exe` for `/usr/local/bin/node`; on every other system the path as written, up to the first space. Whether git brings it: whether one of ProgramFolders' folders holds that file, by a look at the disk and no list of names. The name is what follows the last slash of all of it (the last backslash where it has no slash) up to a space, as git for Windows takes it; `env` is a program like another, so true says nothing of what `env` is to start; where a folder holds `busybox.exe`, `sh` is true and another name not found a `*Failed`; a folder that can't be looked at is a `*Failed` where the other has no such program; an empty name, a colon or backslash in what is left, or a control character is ErrValue and starts nothing, on every system; an error comes with nothing to look for and false. On every other system git brings none, with no error, and is not started. On no system does false say that the interpreter is missing: on Windows the caller then looks for that file along the PATH the hook is to have, elsewhere at that path |

Every method but Who, FormatPretty, Programs, HookKeys, Merging's read of the file, WorkObjects, Status, Untracked, TopLevel, ProgramFolders, Interpreter, Worktrees, RemoveWorktree, SetHooksPath, RemoteURL, RemoteRefs, RemoteRefsOf and the scope reads reads objects, so it runs only on a
git Ready passes, and a shallow clone, a root below its work tree's top, or an index mid-merge is a
`*NotReady` with its Reason. Status runs only on a git Ready's band check passes, and counts what git
status counts in each of those: a merge's paths as Unmerged, and from a folder below the top, the
whole work tree. Untracked runs on the same band check alone, and lists from root: from a folder
below the top, that folder's untracked files, relative to it. Status and Untracked each first read
whether root is in its repository's own work tree. A core.worktree in the repository's
configuration moves the work tree: under one naming a folder below root or beside it, ls-files
lists that folder, relative to its top, or nothing when it is empty, and status counts it, with
exit 0 either way; --is-inside-work-tree answers false there, and inside a git dir. Under one
naming a folder above root, git answers true, with root below the top, and ls-files lists the
repository's tracked files as untracked, as status counts them deleted. So the top
--show-toplevel prints must be the folder git's discovery found the repository in: the nearest
at or above root, links resolved, whose `.git` is the git dir `--absolute-git-dir` prints: a
folder that is it, or a gitfile naming it. Any other `.git`, an empty folder or a link to
nothing, is walked past, as git's discovery does. The tops are compared as folders, by
os.SameFile, never as text. Any of these is a `*NotReady`, OutsideWorkTree, and
neither ls-files nor status starts; a root below the top of its repository's own work tree, or
under a core.worktree naming the repository's own folder, as an absorbed submodule's does, is
read. GIT_WORK_TREE never reaches git: gitenv removes it. A cat-file never takes `--filters`
or `--textconv`, and no ls-files takes `-m`.

Changed, Names, Blame and RemoteURL refuse a revision, a path or a name that starts with `-`, and
RemoteURL an empty name, with ErrValue before anything starts, as git could read it as an option.
Changed and Blame resolve each revision to its commit first, and Names to its tree, so only an
object name reaches diff-tree or blame, through an OID slot; Blame's path goes through a slot whose kind is a tree's
path, and is one the listing names. Blame's verb has no `--end-of-options`, which git 2.56's
blame fails on before a `--` ("bad revision"), so the object name its slot takes is the guard.

Programs reads `git version` first, and on a git before 2.38, below the 2.26 that `--show-scope`
needs among them, is a `*NotReady`, TooOld, with nothing else run. Its cap is 4 MiB, and a
configuration that prints past it is ErrPastCap, never a short list. A read with no row of the
local scope, where init and clone write core.repositoryformatversion, read no repository's
configuration: git, exiting 0, found none at root, or a bare one, which Programs reads as none, or
one another user owns or of a format git does not know, whose local file git does not read. That is a `*NotReady`, NoRepository,
never an empty list. It answers the configuration
as that one read found it: what is written between the read and a later run, the caller's own
fetch or checkout among them, is not held, as the hook read before a Writes verb holds only its
own run.

Merging reads the file git names through a root at its folder, with go-files' confine.ReadCapped:
a regular file of at most 64 KiB, reached through no link at its name. WorkObjects looks at each
path with confine.NoLinks before it hands git any. go-files is gitrun's alone: depguard's
files-gitrun row refuses it to every other package, proc and gitenv among them, and task layers
holds the row red on a planted import of each. Its one exception is gitenv/gittest, a package for
tests only, whose Pair copies a tree with go-files' filestest, a package for tests only: the
files-gittest row lets it import filestest and nothing else of go-files, and task layers holds that
row red on a planted import of confine there, so no caller of proc, gitenv or gitrun's code builds
filestest.

hash-object is off the read list, so WorkObjects is a Writes verb, with an empty hooks folder made
for the run and removed after, rather than a read the list grows to take: `--no-filters` reads no
attribute, and no `-w` writes nothing, but the list stays what holds a read to writing nothing.

status is off the read list too: git status runs the clean filter of any driver an attribute
names, and no pin takes a filter back, since the repository picks the driver's name. So a caller's
status runs only with Writes, and Status's own runs with Writes, through the same empty hooks
folder as WorkObjects, after Programs' read finds no `filter.<driver>.clean` or
`filter.<driver>.process` of the local or worktree scope (include.path followed). One found is a
`*NotReady`, FilterConfig, whose Found names the key and whose Fix is one fixed line, with no
text the repository chose, and git status never starts. A filter of the account's, under WithHome, or of the system's runs as git runs it: those
are the account's and the machine's, which the caller trusts, and LFS's is one. On git 2.54 and
later a configuration naming a hook is NotReady, HookConfig, as for every Writes verb, but on 2.56
where no hook it names is on post-index-change, status's row, and hookExempt holds. The prefix's
`--no-optional-locks` keeps git from writing a refreshed index back, so the index file's bytes are
as they were, and `core.fsmonitor=false` runs no fsmonitor. What is written between Programs' read
and the status, a filter among it, is not held: Status answers the configuration that one read
found. An entry marked assume-unchanged or skip-worktree is counted as git status counts it: its
file, changed or not, is not Changed.

Every status gitrun runs, a caller's and Status's own, takes `--ignore-submodules=all` after the
subcommand, and form refuses a caller's `--ignore-submodules` of any other value after it: without
it, git status runs `git status` in each populated submodule, which reads that submodule's own
configuration and attributes, which no read before the verb sees, and runs the clean filter they
name on a stat-dirty file there, in porcelain v1 or v2 and with `-uno` alike. With it, a caller's status, as
Status has always done, counts no change to a submodule, a moved gitlink among them.

Untracked lists what Status counts as untracked through ls-files, which is on the read list, and
takes no Programs read and no refusal of a filter: ls-files `--others --exclude-standard`, without
`-m`, reads no file's content, so it runs no clean or process filter an attribute names, and
git-lfs's filter refuses nothing. git 2.56.0's source gives it no other program to run. ls-files
starts no pager, even where a pager.ls-files sets one, since git pages only to a terminal and
gitrun's stdout is a pipe, and it fires no hook event. Its index read runs the fsmonitor only when core.fsmonitor names a hook or the daemon, and
the prefix's `core.fsmonitor=false`, in every run, holds that off; its directory walk refreshes
the fsmonitor only on the untracked cache's path, and ls-files sets up the standard exclusions
before it walks, which git takes as a reason not to use the cache. Untracked's own pin,
`core.untrackedCache=false`, after the prefix, holds the cache off besides, so the answer comes
from the folders git reads and never from a cache the repository wrote into its index. A folder git
cannot open (dir.c's open_cached_dir) it leaves out, warns of on stderr ("could not open
directory") and exits 0 for, so Untracked's run is quiet: an exit 0 with anything on stderr is a
`*Failed` naming the first line, and no list, since a list missing that folder's files would read
as whole. Beyond
that it reads files alone: core.excludesFile, info/exclude, each `.gitignore` in the tree (opened
through no link), and a folder's `.git` to tell a nested repository. `--no-optional-locks` keeps
it from writing the index, and with a sparse index, where it may read a tree, it runs as an
Objects verb, so a lazy fetch is held off as for every read. It never takes
`--recurse-submodules`.

An index write: when git writes an index it reads each racily clean entry's file again (one whose
stat matches and whose mtime is not before the index file's), through the clean or process filter
an attribute names, and a checkout writes files through the smudge filter; no setting turns either
off, and a repository's attributes, its info/attributes among them, name the driver. So every verb
that writes an index reads the configuration first, after the hook read, as its run reads it (its
Bare, home and account), with Programs' `config --list --show-scope -z`: update-index, read-tree,
write-tree, merge `--ff-only` and worktree add in Run, and WriteTree through it; Snapshot and
WorkDiffers read Programs themselves, once, before any of their runs. A `filter.<driver>.clean`,
`.smudge` or `.process` of the local or worktree scope (include.path followed) is a `*NotReady`,
FilterConfig, whose Found names the key, and the verb never starts, so nothing is written. worktree
add is one too for an include.path or includeIf.<condition>.path of those scopes: its checkout
reads the configuration under the new work tree's git dir and branch, where an includeIf `gitdir:`
or `onbranch:` condition the read judged false can hold. The same refusal keeps out a hook key
(`hook.<name>.command` or `.event`, which git 2.54 and later runs) behind such an include, which
the hook read before it does not see either. No run reads the system scope (GIT_CONFIG_NOSYSTEM),
the command scope is gitrun's own pins, and the global scope is the account's only under
WithHome, whose filter runs as git runs it, as for Status. Status writes no index
(`--no-optional-locks`), and none of commit-tree, update-ref, tag, hash-object, config, fetch,
init, ls-remote, worktree move, RemoveWorktree, MergeTree or Archive writes one. Writing no index
is not running no filter: Status, gitrun's own, refuses a clean or process filter of the
repository's own configuration, but a caller's status still reads a racily clean entry's file
again through one (in the repository itself, not in a submodule), a caller's hash-object without `--no-filters` cleans its path's file through
one, a caller's Writes ls-files `-m` or `--modified` cleans each file it compares through one,
and a caller's Writes cat-file `--filters` runs the smudge or process filter for its path (both
are refused only without Writes); none reads the configuration first, so each runs a filter of
any scope where git runs it. clone writes its
new repository's index, whose configuration is only what clone writes. What is written between
the read and the verb is not held, as for Status.

merge-tree is off every list a caller's Verb runs from: a content merge runs the
`merge.<driver>.driver` an attribute names, and under merge.renormalize the smudge and clean
filters, and the repository picks the driver's name, so no pin takes either back. MergeTree's own
verb is the one merge-tree that runs: a Writes verb marked as gitrun's own, word for word, with an
empty hooks folder (merge-tree fires no hook event), after Programs' read finds no merge driver
and no clean, smudge or process filter of the local or worktree scope (include.path followed).
One found is a `*NotReady`, MergeDriverConfig or FilterConfig, whose Found names the key and whose
Fix is one fixed line, and merge-tree never starts. A driver or filter of the account's, under
WithHome, or of the system's runs as git runs it. merge-tree writes the merged tree and its blobs
into the object store and nothing else: no ref, no index, no work file. What is written between
the read and the merge is not held, as for Status.

stash is off every list a caller's Verb runs from: stash push and the rest move refs/stash and
rewrite the work tree, and stash create, which moves no ref, still refreshes and writes the index
(post-index-change fires), runs the clean filter an attribute names for a file whose stat changed,
and, for a submodule checked out in the work tree, runs `git status` inside it under the
submodule's own configuration, a clean filter and an fsmonitor among it. stash reads diff.*
through git's basic diff configuration alone, so diff.ignoreSubmodules does not reach it, and no
key a run can pin keeps the submodule's status out. Snapshot's own verb is the one stash that runs:
`stash create` with gitrun's user.name, user.email and commit.gpgSign=false as its own -c pairs,
and argv pins author.name, author.email, committer.name and committer.email after them, keys no
caller's `-c` takes, so the commit is gitrun <gitrun@invalid>'s whatever the repository or the
process names (the environment gitrun hands git holds no GIT_AUTHOR_* or GIT_COMMITTER_*). It is a
Writes verb marked as gitrun's own, word for word, with an empty hooks folder and the hook read,
after Programs' read finds no clean, smudge or process filter of the local or worktree scope, the
work-top read, and the index's read finds no submodule with anything at its folder's `.git` (a
folder, a gitfile, or a folder reached through a link out of the work tree). One found is a
`*NotReady`, FilterConfig or Submodule, and stash never starts. What is written between the reads
and the stash is not held, as for Status.

diff is off every list a caller's Verb runs from: it refreshes the index, which may write it back
(post-index-change fires), and runs the clean filter an attribute names for a file whose stat
changed; --ext-diff, --textconv and a submodule's status run more. WorkDiffers' own verb is the
one diff that runs: `diff --quiet --no-ext-diff --no-textconv --ignore-submodules=all
--end-of-options`, a commit's object name, `--` and one path of a tree, a Writes verb marked as
gitrun's own, word for word, with an empty hooks folder and the hook read, after Programs' read
finds no clean, smudge or process filter of the local or worktree scope, the work-top read and the
commit's resolve. A filter of the global or system scope is the user's own and runs, as for
Status. The path is a tree's path after `--`, never a pathspec's: one that starts with `:` or
holds `*`, `?`, `[` or `\` is refused before any run. What is written between the reads and the
diff is not held, as for Status.

archive is off every list a caller's Verb runs from: it runs the smudge filter an attribute names
for each file, the attributes read from the commit itself, a `tar.<format>.command` program for a
format the configuration names, and with `--remote` reaches a remote's upload-archive. Archive's
own verb is the one archive that runs: `archive --format=tar --end-of-options`, a commit's object
name, a Writes verb marked as gitrun's own, word for word, with an empty hooks folder, after
Programs' read finds no smudge or process filter of any scope git reads, the work-top read and
the commit's resolve. Unlike WorkDiffers', the read refuses a filter of the account's scope too:
a commit's own `.gitattributes` names the driver, so a cloned repository chooses which of the
account's filters runs, and git-lfs's smudge fetches from what the commit's `.lfsconfig` names.
Without WithHome, git reads no account's or system's file at all, since gitenv.Env hands it no
home, no GIT_CONFIG_GLOBAL or GIT_CONFIG_SYSTEM, and GIT_CONFIG_NOSYSTEM=1. `--format=tar` is git's
built-in tar, registered before any `tar.<format>.command`, so no format runs a program; no
`--remote`, `--exec`, `--output` or `--worktree-attributes` is in its words. export-subst's `%G?`
checks a signature through gpg.program, which the prefix pins to gitenv.NoProgram. It fires no
hook event, so it runs without the hook read. The tar goes to the caller's writer as git prints
it, under the caller's cap, 1 to the largest int: past it the run ends and the writer holds part of
a tar. Both stream runs, Archive's and BlobTo's, go through proc's Cmd.Stream: a Write carries one
read of git's output, at most 32 KiB, the next read waits for it, and no copy is kept, so the cap
bounds what the writer is given and no memory. git's stderr goes to a writer of gitrun's that keeps
4 KiB and one byte, enough to tell it is past its cap, since proc would keep as much of it as the
caller's cap.

What a caller's writer owes: a slow one slows git, and the run is a Long verb's, 120 s without
WithDeadline, the writer's time counted. Its first error, or a short write, ends the run at once and
is the answer, wrapped, whatever cap or deadline git would have met after it. One that can block for
ever has to be ended by the caller, since the call returns only once the Write it waits on has: a
reader of an io.Pipe that stops calls CloseWithError, which fails the Write and so ends git.

BlobTo's cat-file --batch is the one other stream read, on the same route: gitrun's own verb, a
read with no Writes, marked as its own and streaming, which no caller's Verb can be, so it may
pass the 4 MiB cap as Archive's does. Its cap is the caller's limit and the 97 bytes of the header and the
newline after, together at most the largest int. The object name goes on stdin, never into argv, and is
refused before git starts unless it is a full one, so no revision syntax reaches git. Its words
are `cat-file --batch` alone, never `--filters`, `--textconv` or `--batch-command`, so git runs no
smudge, clean, process or textconv program and hands on the raw blob as stored. Unlike Archive,
BlobTo takes no Programs refusal: a filter the configuration defines, in any scope, is harmless
to it, and git-lfs's `filter.lfs.smudge`, set system-wide on GitHub's macOS runners and on any
Mac with git-lfs, refuses nothing. The prefix, the environment and the configuration gitrun fixes
for every verb stay as they are. The header
is read first: nothing is written for a missing object, an object of another type or a blob past
the cap. The bytes are hashed as they pass, as git names a blob, `blob`, the size and a NUL, then the
bytes, by SHA-1 for a name of 40 digits and SHA-256 for one of 64, and the sum is compared with
the name after the last byte: another blob's object put under the name, which cat-file serves
with exit 0, is a `*Failed` then, every byte written and the call failed. Go's SHA-1 detects no
crafted collision, so an object made to collide with the name's passes.

write-tree and commit-tree are on the Writes list a caller's Verb runs from. WriteTree's and
CommitTree's are their own verbs, not ones a caller's form refuses. write-tree writes the index's
cache tree back, which fires post-index-change, so WriteTree's runs with an empty hooks folder and
the hook read. A given index reaches git as GIT_INDEX_FILE, which git both reads and writes back,
so it is held to a place before any run: a regular file, not itself a link (os.Lstat), whose
folder, the git dir and the temporary folder are compared after each is read through its links,
since macOS's temporary folder is below /var, itself a link to /private/var, and Windows may give
a short name. The place is the repository's own git dir, `rev-parse --absolute-git-dir`, a linked
work tree's own and not the common one, or below the temporary folder; below it, the index is out
of the repository's work tree and out of any folder named `.git`, since a test's repositories,
this one's and others', are below it too. A folder of os.MkdirTemp's is the place for one: git
writes the index back through a lock file it opens exclusively and a rename, so a link put in a
shared temporary folder after the check redirects no write. A bare repository's git dir below the
temporary folder, not named `.git`, is not told from any other folder there.

CommitTree's is `-c user.name=gitrun -c user.email=gitrun@invalid -c commit.gpgSign=false
commit-tree --no-gpg-sign -F -`, `-p` and the parent's object name for one, `--end-of-options` and
the tree's object name, each resolved first, the tree peeled with `^{tree}` and the parent with
`^{commit}`. Its message goes on stdin, at most 64 KiB, with no NUL. As Snapshot's, argv pins
author.* and committer.* to gitrun <gitrun@invalid> over the repository's, and gitenv.Env hands
git no GIT_AUTHOR_ or GIT_COMMITTER_ variable; gpg.program is pinned to gitenv.NoProgram besides.
commit-tree fires no hook event, so it runs without the hook read.

CommitTreeAs is CommitTree's verb with argv's author.* and committer.* pins naming who in place of
gitrun, which git reads before user.*. A zero who is read as Who reads it, user.name and
user.email of any scope, and a half missing there is Who's `*NotReady`, never gitrun's identity
in its place. A half git would write as something else, empty or holding `<`, `>`, a newline or a
NUL, is refused before any run.

A caller's worktree remove is one form, `worktree remove -- <Path>`, a Writes verb, and never
forced: `--force` and `-f`, anywhere, are refused, as is any second word. git itself then refuses
what a remove would lose. git 2.56.0's builtin/worktree.c, remove_worktree, refuses a path that is
no work tree of the repository's ("is not a working tree"), the main work tree, and a locked tree
(while force is under 2), and validates the tree; then, unforced and with the tree's folder there,
check_clean_worktree runs before delete_git_work_tree and delete_git_dir. check_clean_worktree
first runs validate_no_submodules, which refuses a `modules` folder in the tree's git dir or a
populated gitlink in its index, so no status is run in a submodule; only then does it start
`git status --porcelain --ignore-submodules=none` in the tree, with GIT_DIR and GIT_WORK_TREE set
to it, and any line it prints refuses the remove, so a tree with a modified or an untracked file
stays. An ignored file prints no line, and goes with the tree. Under `core.ignoreCase=true` on a
file system that keeps case apart (a repository made on macOS or Windows and copied to Linux
carries the key), git folds the whole path: a file whose path differs only by case from a tracked
one, or that lies in a folder whose path so differs from a tracked folder's, is taken as tracked,
prints no line, and would go with the tree too, and so would one beside a skip-worktree entry
absent from disk, which status lists as no deletion. So where the tree's read of Programs below
lists `core.ignoreCase` last as true (a key with no value, or any value but false, no, off, 0 or
empty), Run reads the top of the tree and each folder below it that is a tracked folder at its own
path, as the `git ls-files -v -z` below lists the entries, and writes nothing. A name there that is
not tracked at its own path, but whose path equals a tracked entry's path, on disk or not, or a
folder above one, ignoring case, is a `*NotReady`, IgnoreCase, Found its path, and the remove never
starts, unless it is the same file as a tracked spelling of that path (`os.SameFile` on both
`Lstat`s): a folder that folds case (macOS's and Windows' default, where git sets the key itself)
keeps a tracked Docs renamed to docs, or README.md renamed to readme.md, as one file under the new
spelling, which status does not list. That name is the tracked file: it passes, a folder is read as
its tracked spelling, and a clean tree is removed. Each name is answered on its own: Windows can
set one folder case-sensitive below a top that folds case, so no folder speaks for another. A
folder that cannot be read is a `*Failed`, and the remove never starts. Nor does a file whose index entry
is marked assume-unchanged (a lower-case tag in `git ls-files -v`: `git update-index
--assume-unchanged`, or every entry of a tree added under `core.ignoreStat=true`) or skip-worktree
(`S`), changed or not: status skips its file, so git's clean check cannot see past either bit. So
before a caller's remove, Run reads `git ls-files -v -z` in the tree, with GIT_DIR and
GIT_WORK_TREE set as for the tree's read of Programs below; an entry with a lower-case tag, or an
`S` entry whose file is in the tree, is a `*NotReady`, HiddenEntry, Found its path, and remove
never starts. An `S` entry whose file is absent, as a sparse checkout leaves it, holds nothing to
lose, and the tree is removed; one whose file Lstat cannot tell is there or not is taken as there.
So an absent `S` entry whose name the tree's file system cannot hold, which Lstat answers with
ENAMETOOLONG (ERROR_INVALID_NAME on Windows) and not with the file's absence, is taken as there:
such a tree is HiddenEntry at every caller's remove, and only RemoveWorktree takes it.
The read's cap is 4 MiB, so a tree whose index lists more than that in tags and paths is
ErrPastCap, and every caller's remove of it is refused. That status passes no
`--untracked-files` (builtin/worktree.c), so a `status.showUntrackedFiles=no` in the repository's
configuration, the tree's `config.worktree` or the account's `.gitconfig` would have it list no
untracked file, and git would remove the tree and the file with it. Under the untracked cache
(`core.untrackedCache=true`, `feature.manyFiles=true`, or the default `keep` with the cache already
in the tree's index), that status answers a folder whose stat data has not moved from the list
of untracked files the index holds, so a file added where the folder's time did not move, or was
set back under `core.trustctime=false`, prints no line. A caller's remove runs with
`-c status.showUntrackedFiles=normal` and `-c core.untrackedCache=false` among its pins
(removePins), after the prefix, and those pins are what make git's refusal of an untracked file
hold: they reach the status through GIT_CONFIG_PARAMETERS, the command scope, over every file,
so it lists untracked files and reads each folder for them. Each refusal is git's, a failed run's
`*Exited`, with the tree still on disk. A delete past the check can still stop part way: under a
folder the account cannot read, which the check passes with a warning, git deletes what it can,
then deletes the tree's admin folder all the same (builtin/worktree.c:1420-1426), so the run is an
`*Exited` with the tree half gone and no longer listed as a tree. Nothing is lost: what git deleted
its check found clean, and what is under that folder stays.

That status inherits the remove's environment: GIT_CONFIG_PARAMETERS, so the prefix's pins
(`core.fsmonitor=false`, the hook pins, `submodule.recurse=false`) and the remove's
`status.showUntrackedFiles=normal` stand in it;
GIT_OPTIONAL_LOCKS=0, so it writes no index; GIT_CONFIG_GLOBAL, the null device, for a NoAccount
verb; and GIT_INDEX_FILE, which would have it check the tree against Input.Index, so the form runs
on none. It reads the tree's own configuration: the local scope, with includeIf judged for the
tree's git dir and branch, and, under extensions.worktreeConfig, the tree's `config.worktree`,
which a read at root does not see. So Run reads Programs' filter keys for a caller's remove twice,
at root, as for every index write, and once more in the tree it names, when that is a folder
holding a `.git`, with GIT_DIR at that `.git` and GIT_WORK_TREE at the tree, as git starts its
status there, so it reads the tree's configuration as that status reads it; a clean, smudge or
process filter either read finds is a `*NotReady`, FilterConfig, and remove never starts. Found by
no discovery, the tree's read makes no ownership check, as git's status, given GIT_DIR, makes
none: a read by discovery in a tree git judges another account's lists the command scope alone,
exits 0, and would find no filter where the status runs one. A tree read that lists no local
scope read no repository's configuration, and is a `*NotReady`, NoRepository. A
core.fsmonitor in `config.worktree` the prefix's pin holds off. What is written between the reads
and the remove is not held.

RemoveWorktree is the other remove: `worktree remove --force -- <Path>`, gitrun's own, which no
caller's Verb may spell. It deletes a modified tree, and one `--force` skips git's clean check, so
no status, and no filter, runs in the tree. RemoveWorktree's own verb runs as `worktree remove --force -- <Path>`, a Writes verb
marked as gitrun's own, word for word, with an empty hooks folder, after a read of the work trees
and the common git dir. The tree must be one Worktrees answers, exactly as it answers it, past the
main one and not locked (one `--force` still refuses a locked tree), and its folder, links
resolved, must neither be nor hold the main work tree or the common git dir; git checks besides
that the tree's `.git` file points back to its admin folder. What is moved or linked between the
read and the remove is not held.

core.hooksPath names where git finds every hook it runs, so SetHooksPath writes it only to a folder
at or below the repository's common git dir, both resolved through links: a caller's bug cannot aim
it at another folder. Its value is of gitrun's own folder kind, a Path that does not start with
`-`, written after config's `--` (git 2.56's config ends its options there, so `-c...` after it
would be stored as a value); the verb is noHook, as config fires no hook event, and runs with an
empty hooks folder. A core.hooksPath of another scope stays: HooksPaths answers each, the last
being the one git runs hooks from.

RemoteRefs is the one read that reaches a remote, so it runs as a Login verb through Run, not as a
closed one: a Writes ls-remote whose Transports are https, ssh and file, with every pin those name
(`--upload-pack=git-upload-pack`, the resets, GIT_ALLOW_PROTOCOL, GIT_TERMINAL_PROMPT=0, the
askpass and proxy pins, a file transport only on a git with the local fetch fix) and the account's
own credential helpers alone. Its four forms are each `ls-remote [--exit-code] [--tags | --symref]
--end-of-options <remote> [<ref>]`, which a caller's Verb could also run. The remote is of gitrun's
own remote name kind, a Rev, so never a URL or a path, and it must have a `remote.<name>.url`,
read as RemoteURL reads it, before the run. ls-remote's pattern matches the end of a ref's name,
so Tag and Ref answer only the line whose name is the one asked for, whole. It is a Long verb, with a
fetch's time, 120 s without WithDeadline: at 10 s the deadline would end the run before ssh's
ConnectTimeout or https' low-speed limit, where a caller sets one at 30 s, could give git's own
reason. A remote that does not answer holds the call that long, and the context's end ends it at
once. ls-remote updates no
ref, and neither it nor the upload-pack a file:// remote runs here fires a hook event that
githooks(5) defines, so the four verbs are noHook: a configuration that names a hook (git 2.54 and
later) is no HookConfig for RemoteRefs, and a caller's Writes verb of the same words is still read,
and refused but on 2.56, where ls-remote's row of hookRows names no event and hookExempt
holds.

RemoteRefsOf is RemoteRefs for a remote no repository names: a URL, over a Transport the caller
gives whole. It is never a Login verb, so the account's helpers are never read. It is a Long verb, as
RemoteRefs' is, for the same reason. Its run takes the
resets first and the Transport's -c pairs after them, each a key of transportKeys, so the caller's
credential helper, core.sshCommand, CA and proxy pins are the only ones set on the command line. It
reads no other configuration: its home is an empty folder of its own (NoHome, so GIT_CONFIG_GLOBAL
is the null device, and no .netrc), GIT_CONFIG_NOSYSTEM is set as for every run, and it runs in an
empty folder of its own with GIT_CEILING_DIRECTORIES at that folder's parent, so git finds no
repository there or above it, and no url.<base>.insteadOf of anyone's rewrites the URL. All three
folders are removed after the run. ssh reads its own ~/.ssh/config by the account's passwd entry,
not HOME, so a caller that wants none passes a core.sshCommand with `-F`. The URL is of gitrun's own
kind, checked before any run: its scheme, or ssh for an scp-like host:path, must be one of the
Transport's, and ext::, any remote helper's `<transport>::`, a leading `-`, a control character,
a password, a host or user starting with `-` and a one-letter host:path (a Windows drive) are each
ErrValue.

An Access is what a remote run is given of its caller's own logins: Transport.Access for
RemoteRefsOf, Input.Access for a caller's Writes verb with Transports. Its zero value gives nothing,
and changes neither the run's argv nor its environment. Its AgentSocket is the ssh agent's socket,
handed to the run as SSH_AUTH_SOCK:

- only the git that talks to the remote has it: the reads gitrun starts before the run do not;
- it is for a run whose Transports are ssh alone. Beside any other the run is refused, so a caller
  that uses https too makes two runs, and no https run is handed an agent;
- git's home stays an empty folder. RemoteRefsOf makes its own; a caller's verb is handed one as
  Input.Home, and one that is not given, is not there or holds anything is refused, as is a Login
  verb. An Input.Env that names SSH_AUTH_SOCK is taken as before with no AgentSocket, and refused
  beside one;
- it is handed on as it is and not looked for, since an ssh on Windows may take a named pipe; one
  that holds a NUL or other control character is refused;
- each refusal comes before any git starts: ErrSlots from Run, ErrValue from RemoteRefsOf;
- Ran.Argv and Ran.Env show it as given: it is a path, not a login.

ssh still reads the account's `~/.ssh`, whose config can start a program (ProxyCommand) and name
another agent (IdentityAgent). A caller that takes addresses from others gives a core.sshCommand of
its own, with `-F`, its own known_hosts and `-o ForwardAgent=no`: gitrun's ForwardAgent=no is in
gitrun's own ssh line alone, and a caller's line is run as it is written. So does a caller whose
verb runs in a repository others can write: a `url.<base>.insteadOf` of its configuration can send
the run to another ssh host, where the agent then signs in. RemoteRefsOf runs in no repository, and
reads none.

An Access's Helper is the one credential helper of a run over https, named by its parts: Program, its
absolute path; Args, its fixed words, none of them a login; Home, the absolute path of the folder it
finds its logins in; and Env, variables for it alone. gitrun writes the line git runs it by:

    !unset <names>; cd '<Home>' && HOME='<Home>' <NAME>='<value>' '<Program>' '<Arg>'...

git gives that text, with its own word get, store or erase at the end, to sh. Each value is in single
quotes, a quote in it as `'\''`, so a space, `$`, `;` or backslash arrives as it was given; Program
and Home have forward slashes on Windows.

- Of the rules above, those on who has it, git's empty home, when a refusal comes and what Ran.Argv
  shows hold for a Helper too: the line is shown whole, so no part of it may be a login.
- It is for a run whose Transports are https alone, since over http a login goes in the clear.
- Refused beside it: a credential.helper of the caller's own, in Transport.Config or among the verb's
  `-c` pairs. Refused in it: a Program or Home that is relative or not given, a NUL or other control
  character in any part, and an Env name that is not on the system's list. The list is APPDATA and
  LOCALAPPDATA on Windows, spelled so, and is empty on every other system.
- Home is the helper's alone, as HOME, and as USERPROFILE too on Windows. git keeps its empty one, so
  a .netrc or a global configuration in Home gives git nothing; a git the helper starts reads that
  configuration.

What git hands the helper of the run's environment:

| Variables | The helper | Why |
|---|---|---|
| GIT_CONFIG_GLOBAL, XDG_CONFIG_HOME | does not have them | they would keep a git it starts from Home's own configuration |
| GIT_CONFIG_PARAMETERS, GIT_CONFIG_COUNT | does not have them | they hand on the run's `-c` pairs, the helper's own line among them, so a git it starts would call it again |
| GIT_DIR, GIT_WORK_TREE, GIT_IMPLICIT_WORK_TREE, GIT_COMMON_DIR, GIT_INDEX_FILE, GIT_PREFIX, GIT_SHALLOW_FILE, GIT_OBJECT_DIRECTORY, GIT_ALTERNATE_OBJECT_DIRECTORIES | does not have them | they name the run's repository, which is not the helper's |
| GIT_CONFIG_NOSYSTEM, GIT_TERMINAL_PROMPT, GIT_ALLOW_PROTOCOL, GIT_NO_LAZY_FETCH, GIT_GRAFT_FILE, GIT_ASKPASS, SSH_ASKPASS, GIT_PROXY_COMMAND, GIT_EDITOR, GIT_SEQUENCE_EDITOR | has them | they hold a git it starts to gitrun's own limits: no prompt, no editor, no transport but the run's |
| PATH, GIT_EXEC_PATH, LC_ALL, GIT_CEILING_DIRECTORIES, and the system's part | has them | they name programs, a language and a bound for git's search, and no login |
| Input.Env | has it | git hands its environment on, so what a caller sets for git reaches the helper too |

A Helper is for a repository whose configuration the caller wrote, or for RemoteRefsOf, which reads
none. In one others can write, a `url.<base>.insteadOf` makes git ask the helper for another host's
login, and an `http.sslVerify=false` or a proxy of its own can put the login in other hands.

The helper starts in Home, and only if Home could be entered, not in the folder git runs in: with
GIT_DIR and the rest of the third row unset too, a git it starts finds no repository of the run's and
reads none of its configuration. A Home that lies inside a repository is the caller's own choice, and
that git then reads that one's. On Windows git's sh can rewrite a word that looks like one of its own
paths, such as `/x`, for a program that is not of its kind.

TagsOf is Tags for a bare repository, the one read that runs as a Bare verb: the session is bare, so
its rev-parse, Ready's promisor read, the shallow read and the for-each-ref all run with GIT_DIR at
the folder, and every other read keeps safe.bareRepository=explicit. It first asks git whether the
folder is a bare repository, and anything else, a work tree's .git among them, is NoRepository.

FetchTag is the one method that writes a ref from a remote. It reads what RemoteRefs reads, and
the configuration of every scope, before it fetches: a `fetch.bundleURI` makes git fetch the
bundles it names first and write a ref under refs/bundles/ for each ref a bundle holds, which no
option of fetch turns off, so a set one is `NotReady`, `BundleConfig`, and nothing is fetched.
It reads the local refs/tags/<name> and the remote's by TagRef, and fetches only when the local
tag is not there: one at the remote's object is nil, and one at another object an error naming
both, since the refspec has no + and FetchTag never moves a tag. The fetch is
`fetch --no-tags --refmap= --no-prune --no-prune-tags --no-write-fetch-head --end-of-options
<remote> refs/tags/<name>:refs/tags/<name>`: no tag is followed, `--refmap=` keeps a configured
`remote.<name>.fetch` from mapping what it fetches to another ref, no prune key deletes a ref,
and FETCH_HEAD is not written. git 2.56 prunes nothing for a fetch of one exact refspec, prune
keys set or not, so the two prune pins hold for a git that would, and their test reads the
fetch's argv. fetch fires reference-transaction and pre-auto-gc, so FetchTag is no noHook verb:
it takes the hook read a caller's Writes fetch takes, and `gc.auto=0` and
`maintenance.auto=false` as every run does. The listing and the fetch are each a Long verb, so a host
that does not answer may hold FetchTag for 120 s in the listing alone, and for up to 240 s in the
two, the short local reads aside.

TagMessage reads a tag object by cat-file, as Messages reads a commit: the bytes after the header,
under the same encoding and NUL rules. A signed tag keeps its signature at the end of its message,
and TagMessage cuts it where git's parse_signed_buffer does, at the start of the last line that
starts `-----BEGIN PGP SIGNATURE-----`, `-----BEGIN PGP MESSAGE-----`,
`-----BEGIN SIGNED MESSAGE-----` or `-----BEGIN SSH SIGNATURE-----`; it checks no signature.

MakeTag makes the tag git tag would, without git tag: no hook, editor, tag.gpgSign or
tag.forceSignAnnotated takes part. Its text, `object`, `type`, `tag` and `tagger` lines, a blank
line and the message, goes to mktag, which checks it as fsck does and also that the object is
there and of the type the type line names; hash-object -t tag checks the format alone. mktag fires
no hook event, writes only an object no ref names, and is on no list a caller's Verb runs from:
MakeTag's verb, `mktag` alone, is the one that runs. The ref is then written by
`update-ref refs/tags/<name> <tag> <zero id>`, whose all-zero old value has git make the ref only
where there is none, under its lock, so a tag made between MakeTag's read and the write is not
moved: the refusal is read again as fs.ErrExist. A tag object a refused ref leaves unnamed is
pruned as any other.

Excluded asks git which tracked files an ignore file leaves out, one text at a time. git's own
question for that, `check-ignore --no-index`, also reads the account's core.excludesFile and the
repository's .gitignore and info/exclude, so it cannot answer for one text alone. Excluded puts the
paths, and no object, into the index of an empty repository of its own and has `ls-files --ignored
--exclude-from` list it. The configuration there is written whole after `git init`, which would set
core.ignoreCase by the disk: exact case is exact on every system. None of git's protections is
turned off to get a path in. update-index leaves out a path it does not take and exits 0, so the
index is listed once before any text is asked, and a path that is not in it is a `*NotTaken`.

With fold, letters are folded by writing the paths and the texts in small letters, not by
core.ignoreCase=true, which git 2.56.0 follows in part of a pattern only. With README and readme in the index:

| Pattern | git with core.ignoreCase=true | Excluded with fold |
|---|---|---|
| `[R]EADME` | neither | both |
| `READM[E]` | neither | both |
| `\README` | neither | both |
| `[^R]EADME` | both | neither |

A text is made small in one walk of each line that reads a set as git's wildmatch.c does, so that
what it means to git stays as it was. Three patterns show where a plain replacement would not do:

| Pattern | What git reads | With fold |
|---|---|---|
| `[:upper:]`, with no outer bracket | a set of the characters `:`, `u`, `p`, `e` and `r` | the same set |
| `[[:UPPER:]]` | a class of no name git knows, so nothing matches | as written; `[:upper:]` inside a set is `[:lower:]` |
| `[a-Z]` | a range that ends before it starts, which matches `a` alone | Unwritable, where `[a-z]` would match every letter |

A range that mixes capitals with anything else (`[A-z]`, `[0-z]`) has no form in small letters
that means the same, and is Unwritable too. So is a `[` that ends nowhere with a `]` after it.

TreeOf is a tree of a folder outside any repository, written into root's object store as git
would commit the folder's files. Each file is hashed by `hash-object -w --no-filters
--stdin-paths`, which reads no attribute, so no end-of-line conversion and no clean or LFS filter
applies. git never opens a file of the folder: each regular file is copied into a folder of
TreeOf's own below os.TempDir(), or in `WorkIn`'s folder, from a handle go-files' `confine.Open` opens in the folder,
which follows no link at any part of the name and never waits on a FIFO, held by `os.SameFile` to
the file the walk saw, and each link's target is written there, and git hashes the copies. So a
writer to the folder who swaps a file, or a folder above it, for a link, or renames another file
over it, between the walk and the read gets an ErrValue, never the other file's bytes in a 100644
blob. What TreeOf cannot tell is a file a writer hard-linked into the folder before the walk: it is
the folder's own file then, so a writer who can link a file it may not read into the folder has
that file's bytes stored. Hash only a folder whose writers you trust as far as its contents.
The index is a temporary one beside the copies, removed afterwards with them, written by
`update-index --index-info` and read by write-tree, so root's index never changes, and no ignore
rule applies, since only the folder's walk chooses the files. TreeOf refuses as ErrGitPath, before
git runs, every name git's checkout refuses as `.git` under core.protectNTFS or core.protectHFS
(`.GIT`, `git~1`, `.git. `, `.git::$INDEX_ALLOCATION`, `.g<U+200C>it`), and a link git refuses as
`.gitmodules`, `.gitattributes` or `.gitignore`, including their 8.3 names: ports of git's
is_ntfs_dotgit, is_hfs_dotgit and is_ntfs_dot_generic, checked in Go on every system, since
neither key is one gitrun pins and a tree made on Linux is checked out on a Mac or on Windows.
Both checks also run on each piece of a name split at a backslash, as git's fsck_tree reads one,
since NTFS reads `a\.git` as `.git` below `a`, and a remote with `receive.fsckObjects` refuses it.

A Verb with `Bare` is the caller saying the folder is a bare repository: the run's GIT_DIR is the
folder, so git never takes one from a tree's text, and gragas' `init --bare` cache works under
`safe.bareRepository=explicit`. Without Bare, a folder holding a bare repository's files is no
repository to git, and none of its configuration is read.

## The home a person's own git reads

New takes the home as a folder the caller names (WithHome), and reads no variable for it. A caller
that serves the person whose environment it has asks gitenv.HomeOf(environ) for the one their own git
takes, and hands the answer to WithHome. On Windows the order is git for Windows', read at
v2.55.0.windows.3 (`compat/mingw.c`, setup_windows_environment); each step is taken only where the
ones above it gave nothing:

| Step | The home | Passed over where |
|---|---|---|
| 1 | HOME | it is not set |
| 2 | HOMEDRIVE and HOMEPATH put together (Windows) | one is not set, no such folder is there, or it is Windows' own system folder |
| 3 | USERPROFILE (Windows) | it is not set |
| 4 | none: ErrNoHome | |

A variable that is set and empty counts as set, so an empty HOME is ErrNoHome and never the profile.
ErrNoHome is no leave to start git in that environment as it is: with an empty HOME git reads
`/.gitconfig`, at the root of the file system. A caller that goes on without a home hands git
gitenv.NoHome's, or makes its Git without WithHome.
A home WithHome would refuse is ErrBadHome with the reason. git's own source, unlike git for Windows',
takes the system folder in step 2 as a home. git for Windows' `cmd\git.exe`, a starter with the same
order of its own, also takes a HOMEPATH with no HOMEDRIVE; that path has no drive, and HomeOf passes
it over.

A caller that serves an account it names itself, or whose environment came from somewhere it does not
trust, names the home and does not ask: whoever sets HOME there names the configuration git reads.
Nor is the home all that the person's own git reads: GIT_CONFIG_GLOBAL and XDG_CONFIG_HOME, where
they are set, name a file in its place and a folder beside it. HomeOf looks at neither, and
gitenv.Env drops both.

## Finding git

`Find` answers a path for `New` where a program does not know its git, as one a login unit starts
with a minimal `PATH`. It takes no arguments: a caller that knows its git hands that path to `New`.

It looks, in order, in each entry of `PATH` that is an absolute path, for `git` (`git.exe` on
Windows, with no `PATHEXT`, so no `git.cmd` or `git.bat`), and then at this system's own places:

| System | Places, in order |
|---|---|
| macOS | `/opt/homebrew/bin/git`, `/usr/local/bin/git`, `/usr/bin/git` |
| Linux | `/usr/bin/git`, `/usr/local/bin/git` |
| Windows | `%ProgramFiles%\Git\cmd\git.exe`, skipped when the variable is unset or empty |
| any other | none: `PATH` alone |

A git found is held to `New`'s rules for a path (`checkProgram`), and then to go-files'
`trust.Path(path, trust.Program, trust.Who{})`: every folder from the top of its volume down, and
the file, its links followed, owned by root (on Windows Administrators, SYSTEM or TrustedInstaller)
or by the account that runs `Find`, writable by no other account by mode or access list, and the
file a regular file its owner may run. On a Unix other than Linux and macOS trust refuses every
name, so `Find` finds no git there. One that fails is skipped and `Find` looks on. It answers the
first that passes, as found, never a link's target, so a Homebrew git keeps its path across an
upgrade. It checks the path once: what a run later starts there is not checked again.

With none found, the error names every place `Find` looked and why each gave none: a relative
`PATH` entry, a place that is not there (`fs.ErrNotExist`), or a file refused (`ErrProgram`).

## Where a run's folders are

Some calls need a folder of their own while they run: `TreeOf` for its copies and its index,
`Excluded` for the repository it matches in, `RemoteRefsOf` and `HookKeys` for an empty folder to
run git in, and every call that gives git an empty hooks folder, `Archive` among them. Each makes it
by `os.MkdirTemp`, readable by this account alone, and removes it at its end. A process killed in the
call leaves it behind.

By default it is below `os.TempDir()`. `g.WorkIn(folder)` answers a Git that is g but for that: its
folders are made in `folder`, so a caller that sweeps a work folder of its own after a killed run
finds them there. gitrun removes what it made, and never removes, locks or sweeps `folder` itself.

- `folder` is absolute and clean (else `ErrBadPath`), and there. One that is missing, is no folder or
  is itself a link is an `ErrValue`. So is one whose path holds the character that parts a list of
  paths, a colon, or on Windows a semicolon: git reads `GIT_CEILING_DIRECTORIES` as such a list, so
  it could not be told where to stop. Each is refused by `WorkIn` itself, which starts no git.
- A link above the last element is followed: macOS's temporary folder is behind one, `/var`.
- Who else can write to `folder`, or to a folder above it, is yours to answer for. gitrun doesn't look.
- `folder` may be in a repository. A run in a folder of gitrun's own has that folder's parent as its
  `GIT_CEILING_DIRECTORIES`, so git looks for no repository above it, and no answer changes. This holds
  without `WorkIn` too, where the temporary folder is in a repository.
- `WriteTree` takes a caller's index from where it did: the repository's git dir, or a folder of
  `os.MkdirTemp`'s below `os.TempDir()`. `folder` is no third place.

The two share the check, the home, the deadline, the observer, git's version and every kept read, and
run side by side. `KeepIn`'s store stays open while either is held.

## Guards

Each refusal of a run starts no process: its test runs a stand-in git that logs every start and
finds the log empty, or nothing seen by WithOnRun. Each refusal of a reader answers no value beside
its error.

| Guard | Test | The break | The red line |
|---|---|---|---|
| New refuses a git path that is empty, relative, unclean, not UTF-8, or holds a control character or an = (ErrProgram) | TestNewRefusesAProgramPathItWillNotStart | checkProgram takes a relative path | `New("git"): <nil>, want ErrProgram` |
| New refuses a deadline out of (0, 10 s], a nil check (ErrValue) and a home that is no absolute, clean path (ErrBadPath) | TestNewRefusesAnOptionOutOfItsRange | WithDeadline takes 0 | `WithDeadline(0): <nil>, want ErrValue` |
| A Verb whose name, cap, words before the subcommand, -c key (one off the caller's list, include.path, includeIf, gc.auto, maintenance.auto and core.alternateRefsCommand among them, or a transport's without Transports), subcommand, words after it (a help word among them), slots or Transports (on any subcommand but fetch among them) break Verb's rules is ErrUnknownVerb, started nothing | TestEveryVerbGitrunDoesNotRunStartsNothing | `-c include.path=x` is let through | `<case>: <nil>, want ErrUnknownVerb` and the log names the start |
| A Verb without Writes whose subcommand is off the read list, a config other than gitrun's own word for word (`config -z a.b c --get` among them), rev-list with `--output` or `--show-signature`, ls-files with `--modified` or `-m`, cat-file with `--filters`, whole, cut short or with `=`, a `%G`, `%(signature` or `%(*signature` format, for-each-ref's `--sort` by signature, or rev-list's `--pretty` or `--format` with `%+G`, `%-G` or `% G` or a name that is not git's own, is ErrUnknownVerb, started nothing; each read runs without Writes, and each refused verb runs with it | TestAVerbThatCanWriteRunsOnlyWithWrites | readOnly takes every config; mayBe takes only a name past 4 bytes | `"config -z a.b c --get" without Writes: <nil>, want ErrUnknownVerb`; `"cat-file --filt HEAD:a" without Writes: <nil>, want ErrUnknownVerb`; and the log names the start |
| cat-file with `--textconv`, tag with `--trailer` and init with `--template` or `--no-template`, whole, cut short (`--te`, `--t`, `--no-te` and `--no-t` among them), with `=` or at a slot a value could complete to one, are ErrUnknownVerb with Writes and without, held refusing them, started nothing | TestAProgramTheRepositoryNamesForItselfIsRefusedForEveryVerb | argHeld skips repoPrograms; repoPrograms names no `--no-template` | `"cat-file --textconv HEAD:a" with Writes: <nil>, want ErrUnknownVerb`; `"init -q --no-template x" with Writes, held: <nil>, want ErrUnknownVerb` |
| A real git in a repository whose configuration or attributes name a program starts none and reaches no remote: no lazy fetch without Objects, no remote-object-info, no man viewer, no gpg program (`%(*signature)` on a tag of a signed commit among the ways), no clean filter, no editor, no bare repository's configuration found in the folder, no core.alternateRefsCommand (rev-list `--alternate-refs` with Objects and without, and an `--alternate-refs` line on `--stdin`), and under Writes no hook a configuration names (update-ref's reference-transaction): a named hook, and a command or `parallel = true` under the event's own name beside one, are NotReady, HookConfig, on 2.54 and later, and a repository with no hook key runs, and init runs no hook a home's `init.templateDir` copies in, nor one a home's `includeIf "gitdir:"` of the new folder names (on 2.54 and later a NotReady, HookConfig, with no folder made, as the hook read takes each include's condition as holding), and runs on the home's `init.defaultBranch`, one that is no Rev being ErrBadRev with no folder made; init where a folder's `.git/config` names a hook, from its parent or in it, or a `.git` holding only `commondir` names a common dir whose config does, from its parent or in it, is NotReady, InitGitDir; the promisor read finds a bare repository's promisor for a Bare verb | TestNoRepositoryConfigurationStartsAProgramOrReachesARemote | helps answers false; nullPrograms drops core.alternateRefsCommand; hooksOff answers nil before the read; noPromisor drops Bare; env gives init the home's configuration (no `isInit`); argv drops the `init.defaultBranch` pair; homeBranch checks no Rev; initReady answers nil | `rev-parse --help: the repository's program ran`; `rev-list --alternate-refs HEAD, Objects false, stdin "": the repository's program ran`; `a command under the event's name, and a named hook: update-ref refs/heads/probe HEAD under Writes: the repository's program ran`; `a bare repository naming a promisor, read as Bare, on 2.43: <nil>, want NotReady PartialClone`; `init with a home's includeIf gitdir: of the new folder: the repository's program ran`; `init with a home's init.defaultBranch trunk: HEAD "ref: refs/heads/master\n", <nil>, want refs/heads/trunk`; `init with a home's init.defaultBranch -x: <nil>, folder <nil>, want ErrBadRev and no folder`; `init of a folder holding .git/config, from its parent: the repository's program ran`; with initEmpty reading only a config, `init of a folder whose .git holds only commondir, from its parent: the repository's program ran` and `init in a folder whose .git holds only commondir: the repository's program ran` |
| A Writes init whose git dir is already there and no empty folder (a `config`, HEAD or none, a lone `commondir`, a file, a link) is NotReady, InitGitDir, naming it, and starts no git: the folder the words name (by path, by name, after `--`), the run's folder when they name none, `--bare`'s folder and a Bare verb's, a `--separate-git-dir`'s (whole or with `=`), `-b`'s value (apart or joined) not taken for the folder; words gitrun does not read the folder from (a folder or `--separate-git-dir` out of the run's by `..`, a cut-short or negated option, a cluster, `--bare=`, two folders) are ErrUnknownVerb; an empty folder runs (TestBareIsTheCallerSayingSo's bare init) | TestInitStartsOnlyWhereItsGitDirIsNewOrEmpty | initReady answers nil; initEmpty reads only a config; initEmpty takes a link for a folder; the `..` check removed; initDirs reads an unknown option as known; the one-folder check removed; `-b`'s value not taken; `--bare` and Bare read as a `.git`; the `--separate-git-dir` folder not checked; initEmpty refuses an empty folder | `the folder, by its path, from its parent: <nil>, want a *NotReady, InitGitDir, naming a folder under <dir>, with a fix`; `a .git holding only commondir: <nil>, want a *NotReady, InitGitDir, ...`; `a .git that is a link to an empty folder: <nil>, want a *NotReady, InitGitDir, ...`; `a folder out of the run's: <nil>, want ErrUnknownVerb`; `--quie: <nil>, want ErrUnknownVerb`; `two folders: <nil>, want ErrUnknownVerb`; `-b and its value: gitrun: a verb gitrun does not run: "init": init names more than one folder, want a *NotReady, InitGitDir, ...`; `--bare, the folder itself: <nil>, want a *NotReady, InitGitDir, ...`; `--separate-git-dir: <nil>, want a *NotReady, InitGitDir, ...`; `init --bare: init's git dir "<dir>/cache" is already there, and is no empty folder; ...` |
| A real git's Transports fetch in a repository whose configuration names a program for the transport starts none: over file, by a remote's URL or name with `remote.<url or name>.uploadpack` planted, it takes git-upload-pack and succeeds, and a `-c` of that key is ErrUnknownVerb; over https, from a server that answers 401, with `core.askPass` and `credential.helper` planted, it fails at the prompt and runs neither; over git, with `core.gitProxy` planted, it connects without it and fails | TestATransportsFetchRunsNoProgramTheRepositoryNamesForItsTransport | argv and env take no Transports pins, as at 288298e; env sets no GIT_PROXY_COMMAND, as at 622ed30 | `fetch file:///...: the repository's program ran ("... prog ..."), want it to take git-upload-pack and succeed`; `fetch from a server that answers 401: the repository's program ran ("... prog get ... prog Username for 'https://127.0.0.1:...'")`; `fetch git://127.0.0.1:9: the repository's program ran (".../prog 127.0.0.1 9\n")` |
| A real git's Login fetch under WithHome, from a server that answers 401, runs the account's `credential.helper` and fails at the prompt; it runs neither the repository's `credential.helper` nor its `credential.<url>.helper`, nor the account's `credential.<url>.helper` for another address, and without Login runs no helper; Ran.Argv has the resets, the account's pairs as `<from the account>`, then the verb's pairs, and no helper's path; a Login verb without WithHome, or with NoHome or Input.Home, is ErrSlots, one with no Transports ErrUnknownVerb, and a home helper with no value or under a key holding an = a `*Failed`, each starting no fetch | TestALoginFetchRunsTheAccountsHelpersAlone | verbHelpers reads without `--global`; shownArgs counts the resets to find the pairs, and argv puts a pair before them; Run takes a Login verb with no WithHome; fits takes Login with NoHome or a home; transportsHeld takes Login with no Transports; homeHelpers takes an entry with no value, or a key with an = | `a Login fetch: the repository's credential.helper ran (".../prog get\n")`; `a Login fetch: fetch's Ran names the account's helper in ...: {Verb:fetch Argv:[... -c credential.helper=.../prog ...`; `no WithHome: git config could not be read: git exited 128: "fatal: $HOME not set", want gitrun: the values or the input do not fit the verb`; `no Transports: git exited 128: "fatal: transport 'https' not allowed", want gitrun: a verb gitrun does not run`; `a key holding an =: git exited 128: "error: invalid key: credential.https://third.example/?a\nfatal: unable to parse command-line config", want a *Failed` |
| A real git's Login fetch with NoAccount under WithHome, whose home's configuration names a hook (`hook.x.command`, `hook.x.event`, on reference-transaction, which a fetch fires), a `credential.helper` and a `url.<base>.insteadOf` that sends file:// and https:// elsewhere: from a file:// remote it runs and succeeds, and Ran.Argv has the resets, then the account's helper pair as `<from the account>`, and nothing the observer is given names the helper; from a server that answers 401 the account's helper runs and the fetch fails at the prompt; the hook's program never runs. The same fetch without NoAccount is a `*NotReady`, HookConfig, on git 2.54 and later, starting no fetch, and fails on the insteadOf before 2.54 | TestALoginNoAccountRunTakesTheAccountsHelpersAlone | fits refuses Login with NoAccount (v0.3.1's rule); env drops GIT_CONFIG_GLOBAL for a Login verb; hooksOff reads the account's configuration under NoAccount; shownArgs counts the resets to find the pairs, and argv puts a pair before them | `a NoAccount Login fetch from a file:// remote: gitrun: the values or the input do not fit the verb: "fetch": Login logs in as the account, which NoAccount, NoHome and a home of the run's take away, want it to run, reading no hook and no insteadOf of the account's` (from reading the code: the test's commit, before the fix); `a NoAccount Login fetch: fetch's Ran names the account's helper in ...: {Verb:fetch Argv:[... -c credential.helper=.../prog ...` |
| An Input the verb's flags do not take or need and lack, and an Input.Env entry that is malformed, given twice or names GIT_*, a home, NETRC, LC_ALL or SSH_ASKPASS, is ErrSlots | TestAnInputTheVerbDoesNotTakeStartsNothing | checkEnv lets GIT_DIR through | `<case>: <nil>, want ErrSlots` |
| An AgentSocket is refused, ErrSlots from Run and ErrValue from RemoteRefsOf, for a run whose Transports are not ssh alone and when it holds a NUL or other control character; from Run also for a verb with no Transports, a Login verb, an Input.Home that is not given, not there or not empty, and beside an Input.Env that names SSH_AUTH_SOCK in any case, which is taken with no AgentSocket | TestAnAccessARunDoesNotTakeStartsNothing | refusal takes ssh beside another transport; homeEmpty takes any Input.Home; fitsAccess compares the variable's name by case | `an AgentSocket and https beside ssh: <nil>, want ErrSlots`; `a Home with a file: <nil>, want ErrSlots`; `Ssh_Auth_Sock: <nil>, want ErrSlots` |
| A real git's RemoteRefsOf and fetch over ssh hand an AgentSocket to the caller's own ssh command as SSH_AUTH_SOCK, and with none it finds no such variable; the command is run with the caller's own words first; the configuration read before the fetch has no socket | TestAnAgentSocketReachesTheCallersSSHAlone | env leaves out Access.env; the hook read's Env has Access.env | `the planted ssh saw "unset\|...", <nil>, want the socket ".../agent.sock"`; `run 1 of 3, config-include-set, had ["SSH_AUTH_SOCK=.../agent.sock"] in its environment` |
| gitrun's own ssh line holds ForwardAgent=no with an AgentSocket, before a caller's core.sshCommand, which is passed as written; with the zero Access the resets are the three of every Transports verb, and the environments differ in SSH_AUTH_SOCK alone, whose value is the one given, a named pipe's among them | TestAnAgentSocketPutsForwardAgentOffInGitrunsOwnLine | Access.resets answers its pair for the zero Access and none for an AgentSocket | with no Access the argv has `-c "core.sshCommand=ssh -o ForwardAgent=no"`, and with an AgentSocket it lacks it |
| A real git's RemoteRefsOf and ls-remote over https log in by a Helper alone, asked to get the login and to store it, and start no helper the repository names, for all urls or for one; each part arrives as given, Home as HOME and on Windows as USERPROFILE too, with no variable of the unset list; git reads nothing of Home, and the Helper starts there, where a git it starts reads its global configuration and no key of the repository's | TestAHelperIsTheOnlyOneOfItsRunAndGetsItsPartsWhole | line puts Args in double quotes; helperUnsets leaves out GIT_CONFIG_GLOBAL; transportResets leaves out the empty credential.helper; Run gives git the Helper's Home as its own; line leaves out the cd; helperUnsets leaves out GIT_DIR | `the helper was run with ["a b" "it's" ".../003" "; exit 3" "q" ...], want ["a b" "it's" "$HOME" "; exit 3" "\"q\"" ...] and git's word`; `the helper was handed GIT_CONFIG_GLOBAL="/dev/null"`; `a git the helper starts reads probe.mark as "", want its home's`; `a helper the repository names ran: ".../prog get\n.../prog store\n"`; `the server saw the logins ["" "planted" "acme"], want none but the helper's, acme`; `the helper started in a folder whose file here holds "", and a git it starts reads probe.planted as "repository", want its Home and no key of the repository's`; `the helper was handed GIT_DIR=".git"` |
| A git a Helper starts does not run the Helper again | TestAGitAHelperStartsDoesNotCallItAgain | helperUnsets leaves out GIT_CONFIG_PARAMETERS | `the git the helper started ran the helper` |
| A Helper whose Home is not there is not started, and the run gets no login | TestAHelperWhoseHomeIsNotThereIsNotStarted | line leaves out the cd | `a Helper whose Home is not there was started: "run\narg get\n..."`; `the server saw the logins ["" "acme"], want requests, and no login` |
| A host a server redirects git to gets no login, and the run fails: once the first host has taken the Helper's login, curl keeps it back and git asks the Helper for no other login, but runs it with `erase` for the first host, so a Helper that keeps logins drops a good one; before the first host asks for one, git asks the Helper for the other host by its name, and a Helper that has none for it gives none | TestARedirectToAnotherHostGetsNoLogin | the redirect after the login: none, as curl keeps the login back and no break of gitrun's turns it red; the `erase`: none of gitrun's, the other host answers 403, for which git keeps the login; the redirect before it: none of gitrun's, the test's own helper answers for every host | on Linux, the redirect before the login: `the second host saw the logins ["" "acme"], want requests, and no login`; `a run sent to a host the helper has no login for: <nil>, want git's exit`; on Linux and Windows, the `erase`: `the helper was not run with erase for the first host, https://127.0.0.1:45763: [{args:[get] ...` |
| A Helper is refused, ErrSlots from Run and ErrValue from RemoteRefsOf, for a run whose Transports are not https alone, beside an AgentSocket or a caller's own credential.helper, for a relative or missing Program or Home, a control character in any part, and an Env name not on the system's list | TestAHelperARunDoesNotTakeStartsNothing | refusal takes https beside another transport; it compares the caller's key by case; Helper.refusal takes a relative Home; it takes any Env name | `a fetch with a Helper over ["https" "http"]: <nil>, want ErrSlots`; `a fetch with a Helper beside Credential.Helper=: <nil>, want ErrSlots`; `a fetch with a Helper with a relative Home: gitrun: not a path gitrun hands git: ..., want ErrSlots`; `a fetch with a Helper with the name "PATH" in its Env: <nil>, want ErrSlots` |
| A value of another kind, the zero Value, a count of values other than the slots', is ErrSlots; a written value empty, with a NUL, with a leading - at a Slot, or, without Writes, writing with its slot's fixed text `%G`, `%(signature` or `%(*signature`, a sort by signature, or a rev-list format with `%+G` or a name that is not git's own, is ErrValue; a folder that is no absolute, clean path is ErrBadPath | TestAValueOutsideItsSlotStartsNothing | fill skips the leading - check | `<case>: <nil>, want ErrValue` |
| A caller's check that errs, or answers a path New refuses, starts nothing | TestACheckThatFailsOrAnswersNoPathStartsNothing | program skips checkProgram on the answer | `a relative answer: <nil>, want ErrProgram` |
| A value is checked again at its slot | TestAValueIsCheckedAgainAtItsSlot | fill trusts Value.ok | `<nil>, want ErrSlots` |
| Each kind takes only its own texts | TestEachKindTakesOnlyItsOwnTexts | checkRev takes `-x` | `Rev "-x": <nil>, want ErrBadRev` |
| Before 2.38 a verb that reads objects is NotReady; 2.38 to 2.43 with a promisor is NotReady | TestEachBandRunsWhatItsVersionAllows | ready returns nil for bandOld | `2.37: <nil>, want NotReady TooOld` |
| On 2.38 to 2.43, a Bare verb's promisor read runs with GIT_DIR at its folder, and a verb without Bare's with none | TestABareVerbsBandCheckReadsTheBareRepository | noPromisor drops Bare | `Bare true: the promisor read ran with [...]`, with no GIT_DIR |
| A Writes verb reads the hook keys on every version; one naming a hook.<name>.command or hook.<name>.event has the version read then, and on 2.54, 2.55 and past 2.56 is NotReady, HookConfig, with only the read and the version started, and so it is on 2.56 for a command with no event or an event the verb's row names; 2.53 runs it after both; other hook keys alone, or none, run the verb after the read with no version read; a verb without Writes runs on each | TestAWritesVerbRunsOnlyWhereNoHookAConfigurationNamesCanRun | hooksOff answers nil before the read | `2.54.0, none: the runs were ["update-ref"], want ["config-hooks" "update-ref"]` |
| The hook read's version is read for that write, not kept: a git whose files are replaced, whose steps file alone is replaced (the program's file stat'ed the same), or a launcher whose files stay while the git it starts moves from 2.53.2 to 2.56.0, is NotReady, HookConfig, 2.56.0 found, on the write after | TestAGitUpgradedInPlaceHasItsHookKeysRead | hooksOff takes the kept version, `g.version` | `a launcher, the git it starts moved on: the write after the upgrade to 2.56.0: <nil>, want NotReady HookConfig with 2.56.0 found` |
| The read starts on 2.54 itself | TestAWritesVerbRunsOnlyWhereNoHookAConfigurationNamesCanRun | the version gate at 2.55 | `2.54.0, a hook named: <nil>, want NotReady HookConfig with the version found and a fix` |
| hook.command and hook.event with no name, which 2.54 runs as a hook named "", are refused | TestAWritesVerbRunsOnlyWhereNoHookAConfigurationNamesCanRun | only three-part keys match | `2.54.0, hook.command and hook.event, no name: <nil>, want NotReady HookConfig with the version found and a fix` |
| A key's last part matches in any case | TestAWritesVerbRunsOnlyWhereNoHookAConfigurationNamesCanRun | no case fold | `2.56.0, a dotted name, upper case: <nil>, want NotReady HookConfig with the version found and a fix` |
| A real git's clone and worktree add under WithHome, where the account's configuration names a hook only behind an include whose condition holds for the new repository or work tree and not where the hook read runs (`includeIf "gitdir:"` of the clone's folder, `includeIf "onbranch:"` of the branch worktree add checks out), and so a relative include, an include inside the included file and an include of a folder, leave no mark and are NotReady, HookConfig, on 2.54 and later, with no folder made; an included file that names no hook, and one that is not there, run the verb | TestAWritesVerbSeesAHookBehindAnInclude | hooksOff reads no include (main 73151dc) | `clone, includeIf gitdir: of the new folder on git 2.56.1: git exited 128: "fatal: in 'preparing' phase, update aborted by the reference-transaction hook", want a *NotReady, HookConfig` |
| An include's path is read from the folder of the file that names it, the repository's own origin from the run's folder; an include from no file is a file that cannot be read | TestParseIncludesReadsEachPathFromItsOrigin | parseIncludes reads a relative path from the run's folder | `include 1: "[...]/001/b.cfg", want "[...]/001/.git/b.cfg"` |
| The hook read runs with the verb's Bare, NoAccount and NoHome, and its Input.Home and Env | TestTheHookReadRunsInTheWritesVerbsOwnEnvironment | the read without the verb's flags; the read handed no Input | `NoAccount: the read's environment is not the verb's: [...] beside [... "GIT_CONFIG_GLOBAL=/dev/null"]`; `Input.Home: the read's environment is not the verb's: [...]` |
| RemoteRefs of each form, in a repository whose configuration, its remote's and its home's name a hook for every event hookEvents lists, answers the refs and runs no hook on every git, as the host's ls-remote of each form does with no pin; a caller's Writes verb of its words is NotReady, HookConfig, on 2.54, 2.55 and past 2.56, and runs with no mark on 2.56, where ls-remote's row names no event; the host's commit there runs the pre-commit hook on 2.54 and later | TestRemoteRefsRunsNoHookAConfigurationNames | lsRemote without noHook | `RemoteRefs of AllRefs on git 2.56.1, a hook named for every event: [], the configuration names a hook (hook.<name>.command or hook.<name>.event), which git "2.56.1" runs and no setting of gitrun's turns off, want the remote's refs`, and the same for HeadSymref, TagRef v1 and Ref, on Linux, macOS and Windows (2.56.1.windows.1) |
| A caller's Writes verb of RemoteRefs' ls-remote words, Login and Transports among its marks, is still read, and refused on 2.54 and past 2.56: the skip is the ls-remote verbs' noHook, not Login | TestRemoteRefsRunsNoHookAConfigurationNames | start skips the hook read for every Login verb | `a caller's Writes ls-remote on git 2.56.1: <nil>, want a *NotReady, HookConfig`, on Linux, macOS and Windows |
| WorkObjects runs past the hook read on 2.54 and 2.56 in a repository naming a pre-commit hook; a caller's verb of its words is refused on 2.54, and runs on 2.56, where hash-object's row names no event | TestWorkObjectsRunsPastTheHookRead | verbWork without noHook | `"git version 2.54.0\n": WorkObjects the configuration names a hook (...), the runs ["config-hooks" "version"], want its hash-object run and no hook read` |
| Each subcommand a Verb may run has a row of hookRows, in its form for worktree, merge and stash, or is on hookUnrowed; each row names events of hookEvents() once each; a caller's worktree add, move and remove and merge --ff-only, and Status, RemoveWorktree, Snapshot, WorkDiffers and WriteTree, have rows; a subcommand at a slot and worktree out of its forms have none | TestEachSubcommandHasAHookRowOrNone | hookRows without its worktree remove row | `a caller's worktree remove: a row false, want true` |
| Each row names every event its verb's run fires: run as plain git with gitrun's argv and environment, the hook.<event>.enabled pins taken off, where the account names a hook for every event, each row's verb succeeds and fires none off its row on the git each system's CI runs, and none before 2.54; the events fired are logged | TestEachHookRowNamesEveryEventItsRunFires | clone's row without post-checkout | `clone on git 2.56.0 fired post-checkout, which is off its row ["reference-transaction" "post-index-change"]` |
| The probe's hooks are shown to run: on 2.54 and later update-ref's run fires reference-transaction and clone's post-checkout, or the row fails | TestEachHookRowNamesEveryEventItsRunFires | the probe's programs write no mark | `update-ref on git 2.56.0 fired [], want reference-transaction among them: the probe's hooks left no mark`, and the same for clone and post-checkout |
| On 2.56 a Writes verb whose hooks are all on events off its row runs: worktree move and update-ref with an account's pre-commit or pre-receive hook, beside an empty event, hook.jobs or a dotted name, and a real git's verb of each row with a pre-commit and a pre-receive hook, leaving no mark | TestAHookOffItsVerbsRowIsNoReasonOn256, TestAHookOffItsVerbsRowRunsNoProgram | hookExempt answers false, the rule before | `clone on git 2.56.0: the configuration names a hook (...), want the run` |
| A hook on an event the verb's row names is refused on 2.54 and later, switched off or not, beside an exempt one too; a real git's verb of each row with a hook on its row's first event is NotReady, HookConfig, leaves no mark and never starts | TestAHookOffItsVerbsRowIsNoReasonOn256, TestAHookOffItsVerbsRowRunsNoProgram | hookExempt answers true | `update-ref with a reference-transaction hook on git 2.56.0: <nil>, want NotReady HookConfig` |
| 2.54, which has no hook.<event>.enabled switch, and a git past 2.56 (2.57, 3.0), whose events the table was not read from, refuse as before | TestAHookOffItsVerbsRowIsNoReasonOn256, TestAHookOffItsVerbsRowRunsNoProgram | hookTable takes 2.54 and later | `2.57.0, worktree move, pre-commit: <nil>, want NotReady HookConfig with the version found` |
| 2.55, which reads the hook.<event>.enabled switch but on which no CI job runs, so TestEachHookRowNamesEveryEventItsRunFires never checks the table there, refuses as 2.54 does | TestAHookOffItsVerbsRowIsNoReasonOn256 | hookTable takes 2.55 too, the floor before | `2.55.0, worktree move, pre-commit: <nil>, want NotReady HookConfig with the version found` |
| A Writes verb whose subcommand has no row (ls-files) is refused | TestAHookOffItsVerbsRowIsNoReasonOn256 | hookTable answers an empty row for a verb with none | `2.56.0, Writes ls-files, no row: <nil>, want NotReady HookConfig with the version found` |
| An event in another case than git's, or one git does not have, is refused | TestAHookOffItsVerbsRowIsNoReasonOn256 | any event off the row taken | `2.56.0, worktree move, an event in upper case: <nil>, want NotReady HookConfig with the version found` |
| A command with no event, or with an empty one alone, is refused | TestAHookOffItsVerbsRowIsNoReasonOn256 | hookExempt without the evented check | `2.56.0, worktree move, a command with no event: <nil>, want NotReady HookConfig with the version found` |
| A hook whose name is an event's, in any case, is refused, so no name stands between an event's enabled pin and the event; hook.<event>.enabled set is such a name | TestAHookOffItsVerbsRowIsNoReasonOn256 | hookExempt without the event-name case | `2.56.0, worktree move, a hook of an event's name: <nil>, want NotReady HookConfig with the version found` |
| hook.command or hook.event with no name is refused | TestAHookOffItsVerbsRowIsNoReasonOn256 | only keys set with no value refused | `2.56.0, worktree move, hook.command and hook.event: <nil>, want NotReady HookConfig with the version found` |
| An event key set with no value is refused, a pre-commit event after it too | TestAHookOffItsVerbsRowIsNoReasonOn256 | only unnamed keys refused | `2.56.0, worktree move, an event with no value, then pre-commit: <nil>, want NotReady HookConfig with the version found` |
| A version git does not print, or a version or promisor read that fails, is Failed, and no verb that reads objects runs | TestAVersionGitDoesNotPrintIsFailed, TestAPromisorReadThatFailsIsFailed | parseVersion takes `2.47` | `<line>: <nil>, want *Failed` |
| A hung git ends at the deadline | TestAHungGitEndsAtTheDeadline | the Timeout is not passed to proc | the test times out |
| A verb whose Transports names file, on a git below the first fixed release of its line (2.38 and before, 2.39.3, 2.43.3, 2.44.0, 2.45.0 and the rest, Apple's and Windows' builds among them), is NotReady, FileTransport, naming the version and the fixed releases, with `git version` alone run, for a file:// remote, a local path and an https one; on a fixed release it runs; a verb whose Transports names https alone runs on every one | TestAFileTransportRunsOnlyOnAGitWithTheLocalFetchFix | fileReady answers nil; Run does not call fileReady; the 2.39 floor at 2.39.3 | `git 2.30.9, an https remote, Transports file: <nil>, want a *NotReady, FileTransport, found "2.30.9"`; `git 2.30.9, a file:// remote, Transports file: <nil>, want ...`; `git 2.39.3, a file:// remote, Transports file: <nil>, want a *NotReady, FileTransport, found "2.39.3"` |
| A Deadline is the run's deadline, shortened by WithDeadline | TestADeadlineVerbEndsAtItsDeadlineScaled | start takes the Git's deadline for a Deadline verb | `a hung git under Deadline 5m and WithDeadline(100ms) ended after 155.351834ms, want from 3s and well before 120s` |
| RemoteRefs' and RemoteRefsOf's ls-remote ends at a Long verb's deadline, twelve times WithDeadline's | TestAListingEndsAtAFetchsDeadline | lsRemote without Long; Transport.lsRemote without Long | `RemoteRefs of a hung git under WithDeadline(500ms) ended after 530.901631ms, want from 6s and well before 1m`; `RemoteRefsOf of a hung git under WithDeadline(500ms) ended after 510.9244ms, want from 6s and well before 1m` |
| A cancel ends RemoteRefs' and RemoteRefsOf's ls-remote at once, with the context's error | TestACancelEndsAListingAtOnce | start runs a Long verb without the caller's cancel | `RemoteRefs cancelled while the host did not answer: git ls-remote failed: gitrun: git did not end before the deadline (2m0s), want the context's error`; `RemoteRefs came back 2m0.092364696s after its cancel, want at once, long before its 120s`; the same two for RemoteRefsOf |
| A Deadline is a Writes verb's alone, not a Long verb's, and from 10 s to MaxDeadline | TestADeadlineOutOfBoundsStartsNothing | held skips deadlineHeld | `a Deadline of 1m without Writes: <nil>, want ErrUnknownVerb` and `the observer saw 1 runs, want none` |
| A Deadline run ended at its deadline is sent SIGTERM and given its grace where proc holds one | TestADeadlineVerbIsGivenItsStopGrace | start runs a Deadline verb with no Grace | `a Deadline run, grace held here true: the git's SIGTERM mark written false, want true` |
| Output past a cap is ErrPastCap | TestAGitThatPrintsPastItsCapFails | result returns the cut stdout | `stdout past the cap: 1024 bytes, <nil>` |
| git's stderr is quoted in an error | TestAnExitIsExitedWithGitsWordsQuoted | Exited.Error prints %s | `the error carries git's words as "...\x1b..."` |
| The prefix comes after the verb's -c pairs, hooksPath, every hook event and submodule recursion off on a write, and `--no-recurse-submodules` after fetch | TestTheArgvIsThePrefixThenTheVerb | prefix drops --no-replace-objects | `git was run with [...], want [...]` |
| Under Writes, a real git runs no hook in the repository's .git/hooks or in a folder its own core.hooksPath names, for update-ref, tag, fetch, read-tree and update-index; with Input.Hooks the hooks' own folder, each does run | TestUnderWritesNoHookOfTheRepositoryRuns | argv drops core.hooksPath | `update-ref, hooks in .git/hooks, ...: a hook ran true, want false` |
| A Writes verb handed Input.Home runs with it under gitenv.NoHome, not WithHome's folder: a real git's config --get then reads none of the account's .gitconfig | TestAWritesVerbHandedAHomeReadsNotTheAccounts, TestEachVerbFlagSetsItsPartOfTheEnvironment | env takes Input.Home only for a NoHome verb | `config --get with an empty Input.Home: "account\n", <nil>, want an exit of 1 and nothing` |
| The environment is bare whatever the caller's holds | TestTheEnvironmentIsBare | env passes os.Environ | `GIT_DIR reached git` |
| A nil stored in an exported error changes no refusal | TestANilStoredInEachErrRefusesStill | a refusal returns ErrX, not errX | `refusal <n> with nil in its variable` |
| A reader refuses output git does not print, answering no value: a record not ended as its listing ends one, a field of the wrong form, a mode or type of no file, a bad or mixed-length object name, a path empty, too long, not UTF-8, with a control character, a backslash or an empty, `.`, `..` or `.git` part in any case, a size with a sign or leading zero or other than its listing's, a path twice or out of git's order, a tag of no commit, an object headed as another, bytes left over | TestEachReaderRefusesOutputGitDoesNotPrint | checkTreePath matches `.git` by case | `a path .GIT/config: <nil>, want an error naming "has the part"` |
| A commit whose header names an encoding other than UTF-8, or whose message holds a NUL, is ErrHidden, and no message is answered | TestEachReaderRefusesOutputGitDoesNotPrint | stored skips the NUL check | `a NUL in the message: [...], <nil>; want ErrHidden naming the commit, and no message` |
| A tag of a tag answers the commit it names, not the tag object | TestEachReaderReadsWhatGitPrints | peeled keeps the tag's own object | `parseTags: [... {Name:release/v2 Commit:89ab...}], <nil>; want [... {Name:release/v2 Commit:0123...}]` |
| A tag whose name TagName refuses (`-x`, `@`, `a b`, `a.lock`, U+202E) is refused, with no value | TestEachReaderRefusesOutputGitDoesNotPrint | parseTags checks the name with checkTreePath alone | `a tag named -x: <nil>, want an error naming "no tag's ref"` |
| A tag object's own name is an object name of the listing's length | TestEachReaderRefusesOutputGitDoesNotPrint | peeled skips the check of the tag object | `a tag object of another length: <nil>, want an error naming "two lengths"` |
| An identity is one line that draws as itself | TestTheIdentityReaderReadsWhatGitPrints | clean keeps a newline | `a newline in a value: {Name:Ada\n Example ...}, want {Name:AdaExample ...}` |
| The tree cache holds at most 64 listings | TestTheCacheHoldsAtMostItsSize | put never evicts | `the tree cache holds 128 values` |
| A Git is safe for concurrent use | TestRunAndReadyAreSafeForConcurrentUse, under -race | the band is read outside mu | `WARNING: DATA RACE` |
| Resolve answers the commit a name peels to, and a name of a tree or of nothing is a `*Missing` | TestResolveNamesTheCommit | commitOf writes no `^{commit}` | `Resolve("v1"): "89f2...", <nil>, want "fcf8..."`; `Resolve("f4b3..."): <nil>, want a *Missing naming it, matching ErrNoRev` |
| Base picks no base of two or more: a `*NoBase` | TestBaseIsTheOneMergeBase | Base takes the first of many | `Base(982b..., 0688...): <nil>, want a *NoBase of 2 bases` |
| A shallow clone answers no history, and no merge-base, rev-list or cat-file runs | TestAShallowCloneAnswersNoHistory | notShallow answers nil | `Base: <nil>, want a *NotReady, Shallow`; `merge-base ran in a shallow clone` |
| Files answers no submodule; an index mid-merge, and a root below its work tree's top, are NotReady | TestEntriesListTheTreeAndTheIndex | entries keeps submodules; the unmerged check, and onTop's, never refuse | `Files: [... {Path:sub ... Submodule:true}]`; `Files of an unmerged index: <nil>, want a *NotReady, MergeInProgress`; `Files("") below the top: <nil>, want a *NotReady, BelowTop` |
| Who runs without Writes only as gitrun's own identity read, word for word | TestWhoReadsTheIdentity | closed leaves out verbWho | `Who: {Name: Email:}, git config could not be read: gitrun: a verb gitrun does not run: "config-identity": ...` |
| Programs runs without Writes only as gitrun's own read of the program keys, word for word; `config --list --show-scope` with no `-z`, or with words after it, is ErrUnknownVerb | TestProgramsAnswersEachProgramKeyByScopeAndUse, TestAVerbThatCanWriteRunsOnlyWithWrites | closed leaves out verbPrograms | `Programs: [], git config could not be read: gitrun: a verb gitrun does not run: "config-programs": config takes its action anywhere among its arguments, so it runs only with Writes` |
| Programs answers a key of each Use by the scope git read it from, local, worktree, behind a local include.path and WithHome's global, a key in capitals in git's own case, a value with no escape sequence or newline, and no row of the command scope, though each run carries gitrun's pins | TestProgramsAnswersEachProgramKeyByScopeAndUse | parsePrograms keeps the command scope | `Programs answered {Scope:command Key:core.fsmonitor Value:false Use:checkout}: a pin of gitrun's, or a secret` |
| Programs answers an extraHeader and a credential key with no value; a url, http or credential key's subsection, and a proxy's, a remote's url and pushurl and a url key's value, with no user or password, an escape sequence in the user's part, or one ending in the @, among them | TestProgramsAnswersEachProgramKeyByScopeAndUse | told answers every value as it is; toldKey answers every key as it is; told runs only after clean; told runs only before clean | `Programs answered {Scope:local Key:http.extraheader Value:Authorization: Bearer ... Use:fetch}: a pin of gitrun's, or a secret`, and the same of the proxies, the remote urls, the pushInsteadOf and the credential helper; `Programs answered {Scope:local Key:url.https://x-access-token:...@example.com/o/.insteadof ...}`, and the same of the http and credential keys; `Programs answered {Scope:local Key:remote.up.proxy Value:http://user:...proxy.example Use:fetch}`; `Programs answered {Scope:local Key:remote.up.url Value:https://user:...@example.com/o/r.git Use:fetch}` |
| Programs where git reads no repository's configuration, outside any repository, in a bare repository's folder, or (a stand-in printing what git prints there) in one another user owns, is a `*NotReady`, NoRepository, and no list | TestProgramsReadsNoRepositoryAsNone | Programs answers the list whatever its scopes | `Programs outside any repository: [{Scope:global Key:core.pager Value:gpager Use:read}], <nil>, want a *NotReady, NoRepository`, and the same of the bare and the other user's |
| Programs on a git before 2.38 is a `*NotReady`, TooOld, and only version runs | TestProgramsRunsOnlyOnAGitThatReadsScopes | Programs skips the band check | `Programs on 2.25.0 ran ["version" "config-programs"], want version alone` |
| Programs past 4 MiB is ErrPastCap and no list; a configuration past 64 KiB and within 4 MiB is answered whole | TestProgramsPastTheCapIsNoShortList | verbPrograms takes maxStdout | `Programs of 65538 bytes: 0 settings, git config could not be read: gitrun: git printed more than its cap, want each` |
| Programs refuses output git does not print, answering no list: a scope or an entry not ended by NUL, a scope git does not print, an entry with no key, a program key or its value not UTF-8 | TestProgramsRefusesOutputGitDoesNotPrint | parsePrograms takes any scope | `a scope git does not print: [{Scope:unknown Key:core.pager Value:less Use:read}], <nil>, want an error and no list` |
| A row of the key table names its keys in any case of the section and the name, and no key of another form | TestEachKeyMatchesItsRowAlone | matches ignores whether a key has a subsection | `"remote.<name>.vcs" matches "remote.vcs": true, want false` |
| The key table is "Every key whose value git runs", key for key and Use for Use; hooksOff refuses its UseHook rows, so the hook keys a Writes verb is refused on and the ones Programs answers as UseHook are one list | TestTheKeyTableIsTheDocsTable, TestAWritesVerbRunsOnlyWhereNoHookAConfigurationNamesCanRun | a row dropped from programKeys; `hook.[<name>.]event` made UseRead | `docs/gitrun.md names merge.<driver>.driver, checkout, which the key table lacks`; `the row "hook.[<name>.]event", read: docs/gitrun.md gives "hook" (true)` and `2.56.0, an event alone: <nil>, want NotReady HookConfig with the version found and a fix` |
| Merging reads the MERGE_HEAD file through no link and past no cap, and answers only commits it names by their own names | TestMergingReadsTheMergeHeadFile | Merging reads with os.ReadFile in place of readCapped; Merging skips the peel check | `Merging through a link: ["9cef..."], <nil>, want a *Failed`; `Merging of past the cap: <nil>, want a *Failed`; `Merging of a tag's object: <nil>, want a *Failed` |
| WorkObjects runs no clean filter the attributes name, and hands git only a regular file reached through no link, with no leading double quote | TestWorkObjectsHashesTheWorkTreeAsItIs | verbWork drops `--no-filters`; regularFiles stats through links; regularFiles takes a leading `"` | `WorkObjects: the repository's program ran (".../prog ...")`; `WorkObjects:` with a link's target hashed; `WorkObjects: [], git hash-object failed: git exited 128: "fatal: line is badly quoted"` |
| Status where the repository's own configuration sets a clean or process filter, in its local file, behind include.path, or in a linked worktree's config.worktree, is a `*NotReady`, FilterConfig, whose Found names the key and whose Fix is the fixed line; the program never runs and git status never starts | TestStatusRefusesAFilterTheRepositoryDefines | Status skips the refusal; Status reads the local scope alone | `local, clean: the repository's program ran (".../prog ...")`, and the same of the process, the include.path and the worktree; `a linked worktree's config.worktree: the repository's program ran (".../prog ...")` |
| Status counts what git status counts where an attribute names a driver no configuration defines, nil Ahead and Behind with no upstream; under a planted core.fsmonitor and a post-index-change hook neither runs, and the index file's bytes are unchanged though a staged file's time moved | TestStatusCountsWhatGitStatusCounts | the prefix drops `core.fsmonitor=false`; the prefix drops `--no-optional-locks`; that and status with no empty hooks folder | `Status under a planted fsmonitor and post-index-change hook: the repository's program ran (".../prog ...")`; `the index file changed under Status (<nil>)`; `...: the repository's program ran ("post-index-change\n")` and the index line |
| A branch two commits behind its upstream is Behind 2, Ahead 0, and branch.ab's counts are read in git's order | TestStatusCountsAgainstTheUpstream, TestStatusReadsWhatGitStatusPrints | the header swaps Ahead and Behind | `Status: upstream "up", Ahead 2, Behind 0, <nil>, want upstream up, Ahead 0 and Behind 2` |
| The account's filter runs under WithHome, and not without | TestStatusRunsTheAccountsFilterUnderWithHome | verbStatus with NoAccount | `the account's filter did not run under WithHome: stat .../mark: no such file or directory` |
| parseStatus reads a rename's second path, skips a header it does not know, and refuses an entry, a header's count or an ending git does not print | TestStatusReadsWhatGitStatusPrints | a rename reads no second path | `parseStatus: {...}, an entry git does not print: "old"`; `parseStatus("2 R. N... 100644 100644 100644 a a R100 new\x00"): {...Staged:1...}, want an error` |
| A caller's status, Status's own words, without Writes is ErrUnknownVerb | TestEveryVerbGitrunDoesNotRunStartsNothing | status on the read list | `status without Writes: gitrun: the values or the input do not fit the verb: "status": 1 values for 0 slots, want ErrUnknownVerb` |
| Without Bare a folder holding a bare repository's files reads no configuration of it; with Bare it is read as one | TestBareIsTheCallerSayingSo | env sets no GIT_DIR for Bare | `rev-parse with Bare: "", git exited 128: "fatal: cannot use bare repository '...' (safe.bareRepository is 'explicit')"` |
| The tree cache holds the last 64 commits' listings and evicts the oldest | TestTheTreeCacheHoldsAtMostItsCap | put never evicts | `the first commit read was listed 0 times, want once, as the cache holds 64` |
| The read API is safe for concurrent use | TestTheReadsRunFromManyGoroutines, under -race | cache.get takes no lock | `WARNING: DATA RACE` |
| go-files is imported by gitrun alone | task layers, on the planted imports of gate/layers/testdata/proc and gitenv | the files-gitrun row is dropped | `layers: depguard on the planted packages is not their want lines`, with `gate/layers/testdata/proc/plant.go:6 files-gitrun` and gitenv's under want alone |
| gitenv/gittest imports go-files' filestest and nothing else of go-files | task layers, on the planted imports of gate/layers/testdata/gitenv/gittest | the files-gittest row is dropped | `layers: depguard on the planted packages is not their want lines`, with `gate/layers/testdata/gitenv/gittest/plant.go:6 files-gittest` under want alone |
| gittest's setup helpers run no program the repositories name: no hook file, `hook.<name>.command`, `uploadpack.packObjectsHook`, file system monitor, editor, signing program, `diff.external`, textconv or remote's receive-pack and upload-pack, on the remote's side of a push or a clone among them, where git hands the remote no `-c` | TestEachSetupHelperRunsNoProgramTheRepositoryNames | quiet writes nothing into the repository's configuration | `a setup helper ran the repository's program (...)` |
| a setup helper handed a name, key, rev, path, url or refspec that starts with `-` or holds a NUL, CR or LF, or a relative folder where it takes an absolute one, fails the test before git starts | TestASetupValueThatStartsWithADashFailsTheTest | word refuses nothing | `Detach's rev: failed true, "git checkout -q --detach --orphan=x --: exit status 1: ", and want the test failed before git starts`, one such line for each helper, and `a helper given a refused value started git: <nil>` |
| worktree runs only as add or move, with Path slots after `--` | TestASubcommandOutOfItsFormStartsNothing | form takes any worktree verb | `worktree add, a word for a Path, Writes true: <nil>, want ErrUnknownVerb` and `a subcommand out of its form: git was started` |
| worktree remove `--force` runs only as RemoveWorktree's own Writes verb: a caller's, in RemoveWorktree's own words among them, is refused | TestASubcommandOutOfItsFormStartsNothing | form takes any ownWrites Args without the own mark | `worktree remove, its own Args, Writes true: <nil>, want ErrUnknownVerb` |
| SetHooksPath writes no value git would read as an option, and no path but an absolute, clean one with no control character: ErrBadPath, and config never starts to write | TestSetHooksPathOfAnythingButAGitDirFolderWritesNothing | checkFolder takes any text (its `-` refusal alone cannot redden: no absolute path starts with `-`) | `SetHooksPath of a -c value: gitrun: not a value of its kind: ..., want gitrun: not a path gitrun hands git` |
| SetHooksPath writes only a folder at or below the common git dir, links resolved: a folder outside it, the work tree, a link out of it, a missing folder or a file is ErrValue, and config never starts to write | TestSetHooksPathOfAnythingButAGitDirFolderWritesNothing | inGitDir answers nil | `SetHooksPath of a folder outside the git dir: <nil>, want gitrun: not a value of its kind` |
| RemoveWorktree runs no clean filter in the tree it removes: one `--force` skips git's clean check | TestRemoveWorktreeRemovesAModifiedTreeAndRunsNoFilter | verbRemoveWorktree drops `--force` | `RemoveWorktree of a modified tree: the program of "filter.x.clean" ran` |
| RemoveWorktree refuses the main tree, a tree git does not list, a locked one, and one linked to the main tree's parent or the common git dir, and starts no remove | TestRemoveWorktreeRefusesAnyTreeButALinkedOneAndRemovesNothing | removable takes every listed tree | `RemoveWorktree of a tree linked to the main: <nil>, want gitrun: not a value of its kind` |
| A caller's worktree remove is `remove -- <Path>` alone: `--force`, `-f` and `-f -f` before `--`, `-f` past its Path, two Paths, no `--` and a word for its Path are refused | TestASubcommandOutOfItsFormStartsNothing | form takes `remove`, at least three words, whose last is a Path slot | `worktree remove --force, Writes true: gitrun: the values or the input do not fit the verb: "probe": value 1 is missing or not of its slot's kind, want ErrUnknownVerb` (and `-f`, `-f -f`, two Paths) |
| A caller's worktree remove on Input.Index is refused | TestASubcommandOutOfItsFormStartsNothing | form without its Index refusal for remove | `worktree remove on Input.Index, Writes true: gitrun: the values or the input do not fit the verb: "probe": an index exactly for a verb that runs on one, want ErrUnknownVerb` |
| A caller's worktree remove of a tree with a modified tracked file is git's refusal, an `*Exited`, and the tree stays | TestWorktreeRemoveRefusesATreeWithAModifiedFile | form refuses remove (before the form) | `worktree remove of a modified tree: gitrun: a verb gitrun does not run: "remove": a worktree is add -- <Path> [<commit>], move -- <Path> <Path> or remove -- <Path>, want git's refusal, an *Exited saying "contains modified or untracked files"` |
| ... of a tree with an untracked file: git's refusal, the tree stays | TestWorktreeRemoveRefusesATreeWithAnUntrackedFile | form refuses remove | `worktree remove of a tree with an untracked file: gitrun: a verb gitrun does not run: "remove": ..., want git's refusal, an *Exited saying "contains modified or untracked files"` |
| ... of a tree with an untracked file under `status.showUntrackedFiles=no` in the repository's configuration, the tree's `config.worktree` or the account's `.gitconfig` under WithHome: git's refusal, the tree stays | TestWorktreeRemoveRefusesAnUntrackedFileWhateverShowUntrackedFilesSays | argv without removePins | `worktree remove under status.showUntrackedFiles=no in local: <nil>, want git's refusal, an *Exited saying "contains modified or untracked files"` and `... the tree is gone`, and the same for config.worktree and home .gitconfig |
| ... of a locked tree: git's refusal, the tree stays | TestWorktreeRemoveRefusesALockedTree | form refuses remove | `worktree remove of a locked tree: gitrun: a verb gitrun does not run: "remove": ..., want git's refusal, an *Exited saying "cannot remove a locked working tree"` |
| ... of the main work tree: git's refusal, the tree stays | TestWorktreeRemoveRefusesTheMainTree | form refuses remove | `worktree remove of the main tree: gitrun: a verb gitrun does not run: "remove": ..., want git's refusal, an *Exited saying "is a main working tree"` |
| ... of a folder that is no work tree: git's refusal, the folder and its file stay | TestWorktreeRemoveRefusesAFolderThatIsNoTree | form refuses remove | `worktree remove of a folder that is no tree: gitrun: a verb gitrun does not run: "remove": ..., want git's refusal, an *Exited saying "is not a working tree"` |
| A caller's worktree remove of a tree holding a populated submodule, whose own configuration defines a clean filter for every path and whose file is restat, is git's refusal before any status runs in the submodule: an `*Exited`, no mark, the tree stays (a plain status in that tree runs the filter) | TestWorktreeRemoveRefusesATreeHoldingASubmodule | form refuses remove | `worktree remove of a tree holding a submodule: gitrun: a verb gitrun does not run: "remove": a worktree is add -- <Path> [<commit>], move -- <Path> <Path> or remove -- <Path>, want git's refusal, an *Exited saying "containing submodules"` |
| A caller's worktree remove of a clean tree removes it, its admin folder and its entry in Worktrees | TestWorktreeRemoveRemovesACleanTree | form refuses remove | `worktree remove of a clean tree: gitrun: a verb gitrun does not run: "remove": ..., want the tree removed`; `... the tree's admin folder is still there: <nil>` |
| A caller's worktree remove of a tree whose only extra file info/exclude ignores removes it, the ignored file with it | TestWorktreeRemoveRemovesATreeWhoseOnlyExtraFileIsIgnored | form refuses remove | `worktree remove of a tree with an ignored file: gitrun: a verb gitrun does not run: "remove": ..., want the tree removed` |
| A NoAccount worktree remove runs no filter the home's `.gitconfig` defines in the status git runs in the tree, and removes the tree | TestWorktreeRemoveWithNoAccountReadsNoGlobalConfig | env sets no null GIT_CONFIG_GLOBAL for NoAccount | `a NoAccount worktree remove: the repository's program ran ("filter.x.clean\n"); the run gave <nil>` |
| A caller's worktree remove runs no clean filter the tree's own `config.worktree` defines: NotReady, FilterConfig, Found filter.x.clean, no mark, and the tree stays; a `core.fsmonitor` there leaves no mark and the tree is removed | TestWorktreeRemoveRunsNoProgramItsTreesConfigWorktreeNames | start without the read at the tree (treeFiltersOff); and, apart, the prefix without `core.fsmonitor=false` | `worktree remove under a config.worktree filter: the repository's program ran ("filter.x.clean\n"); the run gave <nil>`; `... the tree is gone`; `worktree remove under a config.worktree fsmonitor: the repository's program ran ("core.fsmonitor\ncore.fsmonitor\n"); the run gave <nil>` |
| A caller's worktree remove of a linked tree whose a.txt is changed and hidden from git's clean check is a `*NotReady`, HiddenEntry, Found a.txt, git's remove never runs and the tree stays: under `core.ignoreStat=true` at the add, with a.txt `--assume-unchanged` by hand, and with a.txt `--skip-worktree` by hand, its file present; a sparse tree whose skip-worktree files are absent is removed | TestWorktreeRemoveRefusesAnEntryThatHidesAChange | start without the read of the tree's index (treeBits) | `worktree remove under core.ignoreStat=true at the add: <nil>, want a *NotReady, HiddenEntry, Found a.txt`; `... git's remove ran: [... "remove"]`; `... the tree is gone: ...`, and the same with a.txt assume-unchanged and with a.txt skip-worktree and present |
| A caller's worktree remove under `core.untrackedCache=true` and `core.trustctime=false`, after one plain status in the tree, of a tree whose ignored d/x.log was swapped for a new d/n.txt with d's time set back, which a plain status there does not list, is git's refusal, an `*Exited`, and the tree and d/n.txt stay | TestWorktreeRemoveRefusesAFileTheUntrackedCacheWouldHide | removePins without `core.untrackedCache=false` | `worktree remove of a file the untracked cache would hide: <nil>, want git's refusal, an *Exited saying "contains modified or untracked files"`; `... the tree is gone: ...`; `... d/n.txt is gone: ...` |
| A caller's worktree remove of a tree whose skip-worktree d/k.txt Lstat cannot tell is there or not (d's mode 0) is a `*NotReady`, HiddenEntry, Found d/k.txt, and the tree stays; not on Windows | TestWorktreeRemoveTakesAnEntryItCannotLstatAsPresent | treeBits takes only a nil Lstat error as present | `worktree remove with d/k.txt skip-worktree and d unreadable: git exited 255: "warning: could not open directory 'd/': Permission denied\nerror: failed to delete '.../wt': Directory not empty", want a *NotReady, HiddenEntry, Found d/k.txt`; `... the tree is gone: stat .../wt/a.txt: no such file or directory` |
| A caller's worktree remove of a linked tree whose configuration sets `core.ignoreCase=true`, on a file system that keeps case apart, with a.txt tracked and an untracked A.TXT that git's status there does not list, is a `*NotReady`, IgnoreCase, Found A.TXT, git's remove never runs and A.TXT stays; on one that folds case, the clean tree under the key is removed | TestWorktreeRemoveRefusesIgnoreCaseWhereTheFileSystemKeepsCase | treeFiltersOff without the core.ignoreCase check; and, apart, caseTwin taking every name that matches a tracked one ignoring case as a twin, its own case too | `worktree remove under core.ignoreCase=true with an untracked A.TXT beside a.txt: <nil>, want a *NotReady, IgnoreCase, Found A.TXT`; `... git's remove ran: [... "index-bits" "remove"]`; `... A.TXT is gone: stat .../wt/A.TXT: no such file or directory` (a case-keeping volume); `worktree remove under core.ignoreCase=true on a file system that folds case: the tree's configuration sets core.ignoreCase=true and "a.txt" differs only in case from a tracked path or a folder above one, ...` and `... the tree is still there` (macOS) |
| Under `core.ignoreCase=true`, a folder below a linked tree's top that keeps case apart, with d/a.txt tracked and an untracked d/A.TXT beside it that git's status does not list, refuses a caller's worktree remove: a `*NotReady`, IgnoreCase, Found d/A.TXT, git's remove never runs and d/A.TXT stays; on Windows d is set case-sensitive with `fsutil file setCaseSensitiveInfo` below a top that folds case; where d folds case, the clean tree under the key is removed | TestWorktreeRemoveRefusesIgnoreCaseInAFolderBelowTheTop | the check goes back to probing the top folder alone for case (caseApart) | `worktree remove under core.ignoreCase=true with an untracked d/A.TXT beside d/a.txt: ..., want a *NotReady, IgnoreCase, Found d/A.TXT`; `... git's remove ran: [... "index-bits" "remove"]`; `... d/A.TXT is gone: stat .../wt/d/A.TXT: no such file or directory` (a top that folds case over a case-sensitive d, on macOS with a case-sensitive volume mounted at d); `Found ""` alone where every folder keeps case |
| Under `core.ignoreCase=true`, a linked tree whose d/a.txt is skip-worktree and absent from disk, as a sparse checkout leaves it, with an untracked d/A.TXT that git's status does not list, refuses a caller's worktree remove: a `*NotReady`, IgnoreCase, Found d/A.TXT, git's remove never runs and d/A.TXT stays (Linux) | TestWorktreeRemoveRefusesIgnoreCaseBesideAnAbsentSkipWorktreeEntry | caseTwin per folder, matching only tracked names on disk beside the name | `worktree remove under core.ignoreCase=true, a skip-worktree d/a.txt absent and an untracked d/A.TXT: <nil>, want a *NotReady, IgnoreCase, Found d/A.TXT`; `... git's remove ran: [... "index-bits" "remove"]`; `... d/A.TXT is gone: stat .../wt/d/A.TXT: no such file or directory` |
| Under `core.ignoreCase=true`, a linked tree with d/a.txt and D/b.txt tracked and an untracked D/a.txt that git's status does not list, refuses a caller's worktree remove: a `*NotReady`, IgnoreCase, Found D/a.txt, git's remove never runs and D/a.txt stays; a level down, d/x/a.txt and D/b.txt tracked and an untracked D/x/a.txt, Found D/x (Linux) | TestWorktreeRemoveRefusesIgnoreCaseAcrossFoldersThatDifferOnlyInCase | caseTwin per folder, folding one name within its folder | `worktree remove under core.ignoreCase=true, d/a.txt beside D/b.txt, an untracked D/a.txt: <nil>, want a *NotReady, IgnoreCase, Found D/a.txt`, and `..., want ..., Found D/x` a level down; `... git's remove ran: [... "index-bits" "remove"]`; `... is gone` |
| Under `core.ignoreCase=true`, on a file system that folds case and keeps the spelling it was given (macOS's and Windows' default), a clean linked tree whose tracked Docs folder is spelled docs on disk, or whose tracked README.md is spelled readme.md, which git's status does not list, is removed by a caller's worktree remove; the row fails unless the two spellings are one file there | TestWorktreeRemoveRemovesACleanTreeRenamedByCaseAlone | caseTwin taking a name whose lowered path is tracked as a twin though a tracked spelling is the same file | `worktree remove under core.ignoreCase=true, Docs/a.txt tracked, the folder spelled docs on disk: the tree's configuration sets core.ignoreCase=true and "docs" differs only in case from a tracked path or a folder above one, ...` and `... the tree is still there`, and the same for readme.md |
| Under `core.ignoreCase=true`, a linked tree with Docs/d/a.txt tracked, Docs spelled docs on disk, d set case-sensitive below it with fsutil and an untracked docs/d/A.TXT that git's status does not list refuses a caller's worktree remove: a `*NotReady`, IgnoreCase, Found Docs/d/A.TXT, git's remove never runs and the file stays; the walk reads docs as its tracked spelling (Windows) | TestWorktreeRemoveRefusesIgnoreCaseBelowAFolderRenamedByCaseAlone | caseTwin walking only a folder tracked at its disk spelling | `worktree remove under core.ignoreCase=true with Docs spelled docs and an untracked docs/d/A.TXT: <nil>, want a *NotReady, IgnoreCase, Found Docs/d/A.TXT`, with `git's remove ran` and the file gone |
| A caller's worktree remove of a tree git judges another account's (GIT_TEST_ASSUME_DIFFERENT_OWNER=1 in the tree), whose `config.worktree` defines a clean filter for every path: NotReady, FilterConfig, Found filter.x.clean, no mark, and the tree stays; not on Windows | TestWorktreeRemoveReadsAnotherOwnersTreeAsGitsStatusDoes | treeFiltersOff reads by discovery, without GIT_DIR and GIT_WORK_TREE; and, apart, by discovery with no local-scope check | `worktree remove of another account's tree: git read no repository's configuration at the folder: ..., want a *NotReady, FilterConfig, Found filter.x.clean`; `... the repository's program ran ("filter.x.clean\n"); the run gave <nil>` and `... the tree is gone` |
| RemoteRefs answers only the ref TagRef or Ref names, whole: a tag or branch whose name ends in it, which ls-remote's pattern matches, is left out | TestRemoteRefsAnswersTheRefsItAsksForAlone | RemoteRefs keeps every line ls-remote prints | `RemoteRefs of TagRef v1: [{Name:refs/tags/v1 ...} {Name:refs/tags/x/refs/tags/v1 ...}], <nil>, want [{Name:refs/tags/v1 ...}]` |
| RemoteRefs reaches only a configured remote by its name: a URL, a path, a name starting with `-` or one with no remote.<name>.url is ErrValue, and starts no ls-remote | TestRemoteRefsOfAnythingButAConfiguredRemoteStartsNothing | RemoteRefs skips RemoteURL's read | `RemoteRefs of a name with no url: [], gitrun: git ls-remote failed: ..., want gitrun: not a value of its kind` and `an ls-remote was started` |
| RemoteRefs runs no program the repository names for its transport: core.sshCommand, credential.helper, remote.<name>.uploadpack, a url.<base>.insteadOf to ext:: and remote.<name>.vcs, with ssh.variant set, leave no mark | TestRemoteRefsRunsNoProgramTheRepositoryNames | argv takes no `--upload-pack` pin (the https helper and askpass pins are TestATransportsFetchRunsNoProgramTheRepositoryNamesForItsTransport's and TestALoginFetchRunsTheAccountsHelpersAlone's rows) | `RemoteRefs of up: the program of "remote.up.uploadpack" ran` |
| RemoteRefsOf runs the Transport's credential helper alone: a helper and a url.<base>.insteadOf in the Git's home change nothing, the account's helpers are never read, and the run's folder is removed | TestRemoteRefsOfRunsTheCallersHelperAlone | no NoHome and no Input.Home, so the run reads the Git's home | `the URL's server took ... requests and the insteadOf's ..., want some and none` |
| RemoteRefsOf reads no configuration but the Transport's: HOME's, XDG_CONFIG_HOME's, GIT_CONFIG_GLOBAL's, GIT_CONFIG_SYSTEM's, and a repository's at the run folder, each with a helper and an insteadOf, change nothing | TestRemoteRefsOfReadsNoConfigurationButTheCallers | no GIT_CEILING_DIRECTORIES for a noRepo verb | `the URL's server took ... requests and the insteadOf's ..., want some and none` |
| RemoteRefsOf answers what RemoteRefs answers of a remote that URL names, AllTags each ref under refs/tags/, and TagRef and Ref the ref named alone, whole | TestRemoteRefsOfAnswersAsRemoteRefs | remoteAnswer without its want filter | `RemoteRefsOf of ...: [...], <nil>, want [...]`, the decoy refs among the answer |
| RemoteRefsOf refuses each URL, Transport and RefQuery a caller must not hand git, ext:: and every `<transport>::` among them, with ErrValue, and starts no git | TestRemoteRefsOfRefusesAURLOrTransportBeforeAnyRun | helperForm answers false | `RemoteRefsOf of ...: ..., want gitrun: not a value of its kind` and `a git was started: ...` |
| RemoteRefsOf reads an scp-like host:path as ssh, so it is checked against the Transport's ssh | TestRemoteRefsOfReadsTheTransportOfAURL | urlScheme answers https for an scp-like URL | `urlScheme("..."): "https", <nil>, want "ssh"` |
| TagsOf of a bare repository answers Tags' rows on a clone of it, every run with GIT_DIR at it; Tags of the bare repository is still refused | TestTagsOfAnswersWhatTagsAnswersOnAClone | the bare session's runs without Bare | `TagsOf of the bare repository: [], ..., want [...]` and `TagsOf's ... ran with no GIT_DIR at the bare repository: ...` |
| TagsOf of a work tree, its .git, an empty folder or a file is NotReady, NoRepository, and reads no tag | TestTagsOfRefusesAnythingButABareRepository | the rev-parse --is-bare-repository answer not checked | `TagsOf of ...: [...], <nil>, want NotReady NoRepository` |
| TagsOf's promisor read runs with GIT_DIR at the bare repository, and a promisor is NotReady, PartialClone | TestTagsOfReadsAPromisorInTheBareRepository | beReady passes bare false | `the promisor read ran with no GIT_DIR at the bare repository: ...` |
| HasFolder answers a 10,000-file commit's present, absent and nested folders (a/.githooks is not .githooks) in one cat-file --batch-check, with no -r, no ls-tree and no folder on argv; a second call runs that verb alone | TestHasFolderAnswersATreeOf10000FilesInOneRunWithNoListing | whole keeps no answer of none | `second call: ran ["config-promisor" "object-types"], want object-types alone` |
| HasFolder of a blob, a link, a submodule and no entry is false; a folder named with a space or as describe's output is true | TestHasFolderIsFalseForABlobALinkASubmoduleAndNoEntry | the lines written with no slash after the folder | `HasFolder(...): git cat-file printed what it does not print: type "blob" where a tree's was asked for` |
| HasFolder of a rev the repository lacks, or of a blob, is a `*Missing` matching ErrNoRev, not false | TestHasFolderOfARevThatNamesNoTreeIsMissing | the first line, `<rev>^{tree}`, dropped | `HasFolder("nope"): map[hooks:false], <nil>; want a *Missing for it matching ErrNoRev, and no answer` |
| HasFolder of a folder checkTreePath refuses is ErrBadPath, of a rev Rev refuses ErrBadRev, and of no folder an empty map, each starting no git | TestHasFolderRefusesANameBeforeGitRuns | the folders checked after the run | `HasFolder("..") ran 2 verbs, want none` |
| HasFolder in a repository naming a promisor remote (remote.<name>.promisor, remote.<name>.partialclonefilter, extensions.partialClone) is a `*NotReady`, Promisor (PartialClone on a git before 2.44), every call, and cat-file never runs | TestHasFolderRefusesAPromisorRepository | whole not called | `"[extensions]\n\tpartialClone = origin\n", first call: cat-file ran in a promisor repository` |
| FetchTag of the annotated v1 from a remote by file:// writes refs/tags/v1 at the remote's tag object and no other ref, and no FETCH_HEAD; run again it is nil and fetches nothing | TestFetchTagFetchesTheOneTag | the local read left out, so a second run fetches | `FetchTag of a tag already here ran [... "fetch-tag"], want no fetch` (from reading the code) |
| FetchTag under a remote.origin.fetch mapping every tag to a branch, remote.origin.tagOpt --tags, and fetch.prune, fetch.pruneTags and remote.origin.prune set, beside a local tag the remote has not, writes refs/tags/v1 alone and no FETCH_HEAD; the fetch's argv holds --no-tags, --refmap=, --no-prune, --no-prune-tags and --no-write-fetch-head | TestFetchTagWritesNoRefTheConfigurationMaps | verbFetchTag without `--refmap=`; without `--no-write-fetch-head`; without `--no-tags`; without `--no-prune`; without `--no-prune-tags` | `FetchTag of v1: git fetch failed: git exited 1: "error: trying to write non-commit object ... to branch 'refs/heads/x/v1'`; `FETCH_HEAD after FetchTag: <nil>, want none`; `refs after FetchTag: [... refs/tags/v10 ... refs/tags/x/refs/tags/v1], want [...]`; `the fetch's argv [...] lacks --no-prune`, and `lacks --no-prune-tags` (git 2.56 prunes nothing for one exact refspec, so the argv is what goes red) |
| FetchTag of v1 where the local v1 is at another object is an error matching fs.ErrExist naming both objects, the local v1 unmoved, and no fetch | TestFetchTagNeverMovesATag | the comparison left out; and with it, the refspec given a + | `FetchTag over a local v1 at ...: git fetch failed: git exited 1: "From file:///..."` and `ran [... "fetch-tag"], want no fetch`; with the +, `<nil>, want fs.ErrExist naming it and ...` and `the local v1 after FetchTag: <remote's>, want <local>` |
| FetchTag of v9, which the remote has not, and of v1/x below its v1, is an error matching fs.ErrNotExist naming the remote and the tag, and no fetch | TestFetchTagOfATagTheRemoteHasNot | an empty TagRef answer taken as nil | `FetchTag of v9: <nil>, want fs.ErrNotExist naming origin and the tag` |
| FetchTag where the repository's configuration, or the account's, sets fetch.bundleURI is a `*NotReady`, BundleConfig, Found fetch.bundleuri, and starts no ls-remote and no fetch | TestFetchTagRefusesABundleURI | noBundle's read left out | `FetchTag with a local fetch.bundleURI: <nil>, want a *NotReady, BundleConfig, naming the key` and `ran [... "ls-remote-tag" ... "fetch-tag"], want no ls-remote and no fetch` |
| FetchTag of an empty remote, a dashed one, a URL, a path or a name with no url is ErrValue; of a full ref, a dashed tag, a refspec, a pattern or HEAD ErrBadRev; with no home ErrSlots; none fetches | TestFetchTagOfAnythingButARemoteAndATagStartsNothing | RemoteURL's fs.ErrNotExist passed on as it is (FetchTag's own TagName check left out stays green: tagRef, RemoteRefs' TagRef and the refspec's kind each refuse the same names before any fetch) | `FetchTag of a remote with no url: remote url upstream: file does not exist, want gitrun: not a value of its kind` |
| TagMessage of an annotated tag is its message as stored; of a PGP- or SSH-signed one, the message without the signature, cut at the last line that starts one, so a message quoting a signature's first line keeps it; of a tag of a tag the named tag's own | TestTagMessageReadsTheMessageAsStored | the signature kept; and, apart, the cut at the first such line | `TagMessage("pgp"): "v2\n\nbody\n-----BEGIN PGP SIGNATURE-----...", want "v2\n\nbody\n"`; `TagMessage("quoted"): "v3\n\nquotes\n", want "v3\n\nquotes\n-----BEGIN PGP SIGNATURE-----\nin its body\n"` |
| TagMessage of a lightweight tag, of a commit or a tree, is ErrNotAnnotated; of v1, with only v1/x among the tags, and of a tag not there, a `*Missing`; of a name TagName refuses ErrBadRev, with nothing run | TestTagMessageOfNoAnnotatedTag | the object's type left unchecked; and, apart, parseTagRef matching a ref by its prefix | `TagMessage("light"): "", git cat-file printed what it does not print: ... does not head the tag ..., want ErrNotAnnotated`; `TagMessage("v1"): <nil>, want a *Missing naming refs/tags/v1` |
| TagMessage of a tag whose header names Latin-1, or whose message holds a NUL, is ErrHidden naming the tag; one whose header names UTF-8 is its message | TestTagMessageThatCannotBeReadWhole | stored left out | `TagMessage("latin"): "object ...", <nil>, want ErrHidden naming it` |
| CommitTreeAs with who writes a commit whose author and committer are who; with a zero who, user.name and user.email from config, not the process's GIT_AUTHOR_* and GIT_COMMITTER_*; with none in config a `*NotReady`, NoIdentity; a half empty or holding `<`, `>`, a newline or a NUL ErrValue; CommitTree's still gitrun's | TestCommitTreeAsIsWho | identPins ignores who | `<commit>'s author is not Rel Ease <rel@example.com>:`; `<commit>'s committer is not Con Fig <config@example.com>:` |
| TreeOf of a folder of files below folders, a file its owner may run, a link and an empty folder is the tree a repository committing the same files writes, written into root, and root's index, HEAD and status are as they were | TestTreeOfIsTheTreeGitCommits | a file its owner may run stored as 100644; and, apart, TreeOf's index root's own | `TreeOf: 8eaabef6..., want 080415ee...`; `root's index after TreeOf changed (<nil>)` and `status after TreeOf: "AD a.txt ...` |
| TreeOf of a folder whose .gitignore ignores everything and whose .gitattributes asks for CRLF and a filter, into a root whose .gitattributes asks for LF, holds every file as its bytes are | TestTreeOfHoldsEveryFileAsItsBytesAre | hash-object without --no-filters | `TreeOf's tree: [... "a.txt=814f4a42..." ...], want [... "a.txt=4e349b59..." ...]` |
| TreeOf of a folder holding .git or .GIT at any depth, or a link named .gitmodules, is ErrGitPath and runs nothing; .gitmodules as a file and .gitx are a tree; a folder not absolute, a file, `..` or none ErrValue, with nothing run | TestTreeOfRefusesWhatGitReadsAsDotGit | the walk's dotGitLink check left out | `TreeOf with a link named .gitmodules: <nil>, want ErrGitPath` |
| TreeOf of a folder holding a file named `a\.git`, or a link named `a\.gitmodules`, is ErrGitPath and runs nothing; a file `a\b` is a tree; on Linux and macOS, whose names may hold a backslash | TestTreeOfRefusesAPieceAfterABackslashGitReadsAsDotGit | anyPiece checks the whole name alone | `TreeOf of map[a.txt:a] and links map[a\.gitmodules:a.txt]: <nil>, ran ["version" "tree-blobs" ... "write-tree"], want ErrGitPath with nothing run` |
| TreeOf of a folder whose a.txt has another regular file renamed over it after the walk is ErrValue naming the file and runs nothing; a folder nobody changes is a tree | TestTreeOfRefusesAFileSwappedDuringTheWalk | copySeen's os.SameFile left out | `TreeOf with a.txt, after the walk, another regular file renamed over it: <nil>, ran ["version" "tree-blobs" ... "write-tree"], want ErrValue naming it with nothing run` |
| TreeOf of a folder whose a.txt is swapped for a link to a file outside after the walk, or whose sub is swapped for a link to a folder outside holding the same b.txt, is ErrValue naming the file and runs nothing | TestTreeOfRefusesAFileSwappedDuringTheWalk | copySeen's confine.Open made an os.Open of the joined path, and its os.SameFile left out (each alone refuses both links) | `TreeOf with sub/b.txt, after the walk, its folder a link to a folder outside: <nil>, ran ["version" "tree-blobs" ... "write-tree"], want ErrValue naming it with nothing run` |
| Excluded reads a text as an ignore file standing in the folder | TestExcludedAnswersWhatAnIgnoreFileLeavesOut | the paths handed to git from root, not from the folder | `Excluded("rules", "/a.yaml\n", fold false): []string{}, want []string{"rules/a.yaml"}` |
| Excluded never answers a submodule | TestExcludedAnswersWhatAnIgnoreFileLeavesOut | submodules kept in the files | `Excluded("", "sub\nsub/\nleft.txt\n", fold false): []string{"sub"}, want []string{}` |
| Excluded without fold is exact, whatever core.ignoreCase says | TestExcludedByExactCaseIsExactWhateverIgnoreCaseSays | the match's configuration says ignorecase = true | `Excluded("readme\n") by exact case under core.ignoreCase=true: ["README"], want []` |
| Excluded with fold folds the letters of a set, a negated one among them | TestExcludedFoldsAsciiLettersInEveryPattern | foldSet leaves a letter as it is | `Excluded("[^R]EADME", fold true): {Files:[README readme] Unwritable:false}, want {Files:[] Unwritable:false}` |
| A `[` after a backslash opens no set | TestExcludedFoldsAsciiLettersInEveryPattern | foldLine passes no backslash over | `Excluded("\\[A-z]", fold true): {Files:[] Unwritable:true}, want {Files:[] Unwritable:false}` |
| `[:upper:]` with no outer bracket is a set of its characters | TestExcludedFoldsAsciiLettersInEveryPattern | foldText rewrites `[:upper:]` wherever it stands | `Excluded("[:upper:]", fold true): {Files:[l] Unwritable:false}, want {Files:[p u] Unwritable:false}` |
| A class name stays as written, so `[[:UPPER:]]` matches nothing | TestExcludedFoldsAsciiLettersInEveryPattern | foldSet makes the name small | `Excluded("[[:UPPER:]]", fold true): {Files:[a l p u z] Unwritable:false}, want {Files:[] Unwritable:false}` |
| A range that mixes capitals with anything else is Unwritable, `[a-Z]` among them | TestExcludedFoldsAsciiLettersInEveryPattern | rangeFolds takes a range that ends at a capital | `Excluded("[a-Z]", fold true): {Files:[a l p u z] Unwritable:false}, want {Files:[] Unwritable:true}` |
| A `[` that ends nowhere with a `]` after it is Unwritable | TestExcludedFoldsAsciiLettersInEveryPattern | foldSet answers true at the end of the line | `Excluded("[]A", fold true): {Files:[] Unwritable:false}, want {Files:[] Unwritable:true}` |
| A comment is no pattern | TestExcludedFoldsAsciiLettersInEveryPattern | foldText folds a line that starts with # | `Excluded("# [A-z]", fold true): {Files:[] Unwritable:true}, want {Files:[] Unwritable:false}` |
| With fold, a file and a folder of one spelling are an ErrValue | TestExcludedRefusesWhatItCannotAsk | matchIndex lets the two through | `Excluded of docs beside Docs/x, folded: [], git took 1 of the paths into no index, the first "Docs/x", want nil and an ErrValue` |
| A folder that is no path of a tree is ErrBadPath | TestExcludedRefusesWhatItCannotAsk | checkTreePath's answer dropped | `Excluded below "../x": [{Files:[] Unwritable:false}], <nil>, want nil and an ErrBadPath` |
| Each text is answered by itself | TestExcludedAnswersEachTextByItself | every text matched by the first | `Excluded of five texts: [{Files:[README empty] Unwritable:false} {Files:[README empty] Unwritable:false} ...], <nil>, want [{Files:[README empty] Unwritable:false} {Files:[] Unwritable:false} ...]` |
| The index is set and listed once for any number of texts | TestExcludedMakesItsIndexOnce | the index made again for each text | `three texts: 4 runs of match-index, want 1` |
| With no file below the folder no run of the match starts | TestExcludedMakesItsIndexOnce | the return for no files left out | `no file below the folder: 3 runs of match, want 0` |
| A path git takes into no index is a `*NotTaken` | TestExcludedOfAPathGitDoesNotTakeIsNotTaken | the count of the paths not taken passed over | `Excluded of git~1 and sub/GIT~1, fold true: [{Files:[README] Unwritable:false} {Files:[] Unwritable:false}], <nil>, want nil and a *NotTaken of 2, the first git~1` |
| The account's configuration has no say in what git takes | TestExcludedOfAPathGitDoesNotTakeIsNotTaken | NoAccount left out of the match's verbs | with a home that sets core.protectNTFS=false: `Excluded of git~1 and sub/GIT~1, fold true: [{Files:[README] Unwritable:false} {Files:[] Unwritable:false}], <nil>, want nil and a *NotTaken of 2, the first git~1` |
| A repository of SHA-256 names is answered | TestExcludedInARepositoryOfSHA256 | each path set at its file's own object name | `git update-index failed: git exited 128: "fatal: malformed index info 100644 6dcdbcba...` |
| The folder the match ran in is gone, after an answer and after an error | TestExcludedLeavesNothingBehind | os.RemoveAll left out | `after an answer the folder match-init ran in, "...gitrun-match-1022615942", is there or is the repository's: <nil>` |
| Nothing is written to the project's repository | TestExcludedLeavesNothingBehind | the match run in the project's folder | `the repository after an answer is not as it was: 58 files and folders, were 58` |
| Each name git's NTFS or HFS+ rules read as .git (`.GIT`, `git~1`, `.git. `, `.git:stream`, `.g<U+200C>it`, `.<U+FEFF>git` and the rest) is dotGit's, and each a link may not have (`.gitmodules `, `gitmod~1`, `gi7eba~1`, `gitatt~1`, `gi250a~3`, `.Git<U+200D>Ignore` and the rest) dotGitLink's, on every system; `.gitx`, `git~2`, `..git`, `gitmod~5` are neither | TestDotGitReadsEverySpellingGitDoes | dotGit without the NTFS and HFS+ ports; and, apart, U+FEFF not ignorable | `dotGit("git~1") = false, want true` and the rest; `dotGit(".﻿git") = false, want true`, `dotGitLink(".gitattributes﻿") = false, want true` |
| MakeTag of a commit writes an unsigned annotated tag at refs/tags/<name> whose tagger is who and whose message TagMessage gives back with a final newline; a tag of a tree is typed tree; a second MakeTag of the name is fs.ErrExist and the tag does not move, by update-ref's zero old id even when MakeTag's own read is left out | TestMakeTagWritesATagTagMessageReads | no final newline added; and, apart, noTag never finding the tag | `TagMessage(MakeTag(...)): "v1.0.0\n\nThe notes.", <nil>, want the message with a final newline`; `MakeTag over v1.0.0: git update-ref failed: ... reference already exists, want fs.ErrExist` |
| MakeTag with a NUL in the message is ErrValue; of a name TagName refuses ErrBadRev; of no object a `*Missing`; with no identity anywhere a `*NotReady`, NoIdentity; with `<` in who ErrValue; and no tag is written | TestMakeTagRefusesWhatGitWouldNotTag | the NUL check left out | `MakeTag with a NUL: <nil>, want ErrValue`; `tags after the refusals: "nul\n", want none` |
| merge runs only with `--ff-only` | TestASubcommandOutOfItsFormStartsNothing | form takes any merge verb | `merge HEAD, Writes true: <nil>, want ErrUnknownVerb` |
| clone runs only as `... -- <repository> <Path>` | TestASubcommandOutOfItsFormStartsNothing | form takes any clone verb | `clone with no --, Writes true: ... value 1 is missing or not of its slot's kind, want ErrUnknownVerb` |
| clone's `--config`, `--recursive`, `--template` and the rest are refused, whole or cut short | TestASubcommandOutOfItsFormStartsNothing | clone's refused long options are none | `clone --config x.y=z, Writes true: <nil>, want ErrUnknownVerb` |
| fetch's `--recurse-submodules` and `--recurse-submodules-default`, and read-tree's `--recurse-submodules`, are refused, whole, cut short, negated or with `=`; fetch and read-tree without them run | TestASubcommandOutOfItsFormStartsNothing | fetch's and read-tree's refused long options are none | `fetch --recurse-submodules, Writes true: <nil>, want ErrUnknownVerb` |
| A real git's fetch, in a repository with a populated submodule and submodule.recurse set, whose remote moves the gitlink, runs, leaves no mark of the hook the submodule's own configuration names, and fetches nothing into the submodule | TestAFetchRunsNoHookASubmodulesConfigurationNames | no submodule pins and no `--no-recurse-submodules` (main 73151dc) | `fetch with a populated submodule: git exited 1: "fatal: in 'preparing' phase, update aborted by the reference-transaction hook\nErrors during submodule fetch:\n\tsub", want the run` |
| status's `--ignore-submodules` but as `=all` is refused, whole, cut short, negated, with no value, at a slot, or after `=all`; a caller's status with none, and Status's own Args, with `=all`, run | TestASubcommandOutOfItsFormStartsNothing | form takes any status verb | `status --ignore-submodules=none, Writes true: <nil>, want ErrUnknownVerb` |
| every status takes `--ignore-submodules=all` after the subcommand | TestTheArgvIsThePrefixThenTheVerb | argv adds nothing after status | `a status: git was run with [... "status" "--porcelain"], want [... "status" "--ignore-submodules=all" "--porcelain"]` |
| A real git's status, a caller's Writes verb, in a repository with a populated submodule whose own configuration and info/attributes set a clean filter on every path and whose file is stat-dirty, runs and leaves no mark, in porcelain v1, in v2 with `-uno`, and with the caller's own `--ignore-submodules=all` | TestACallersStatusRunsNoFilterASubmodulesConfigurationNames | argv adds nothing after status (main 3bf462b) | `status --porcelain with a populated submodule: the repository's program ran (".../prog \n"); the run gave <nil>` |
| a refused short letter is refused in a cluster and joined to its value (`-qs ours`, `-cx.y=z`) | TestASubcommandOutOfItsFormStartsNothing | shortIn takes a letter only alone | `merge --ff-only -qs ours, Writes true: <nil>, want ErrUnknownVerb` |
| Transports is for fetch, clone and ls-remote alone | TestASubcommandOutOfItsFormStartsNothing | transporting takes every subcommand | `a Transports cat-file, Writes true: <nil>, want ErrUnknownVerb` |
| diff-tree and blame run only as the readers' closed verbs, Changed's, Names', Patch's, PatchPaths', CommitPatch's, Changes' and Blame's | TestASubcommandOutOfItsFormStartsNothing | form takes any diff-tree or blame verb | `diff-tree, Writes true: <nil>, want ErrUnknownVerb` |
| PatchPaths' verb runs only as gitrun's own: its Args in a caller's Verb are refused | TestASubcommandOutOfItsFormStartsNothing | pathsForm takes its Args without literal | `range-patch-paths, its Args in a caller's Verb, Writes true: gitrun: the values or the input do not fit the verb: "probe": value 1 is missing or not of its slot's kind, want ErrUnknownVerb` |
| merge-tree runs only as MergeTree's own Writes verb: a caller's, in any words and in MergeTree's own, and MergeTree's words without `-z`, are refused | TestASubcommandOutOfItsFormStartsNothing | form takes any merge-tree verb | `merge-tree, gitrun's own Args, Writes true: gitrun: the values or the input do not fit the verb: "probe": value 1 is missing or not of its slot's kind, want ErrUnknownVerb` |
| MergeTree runs no merge driver or filter the repository's own configuration defines, local, behind an [include] or in a worktree's config.worktree: NotReady, and merge-tree never starts | TestMergeTreeRefusesADriverOrFilterTheRepositoryDefines | MergeTree's `defined(set, true, ...)` call drops `"merge.<driver>.driver"` | `a local merge driver: the repository's program ran` |
| stash runs only as Snapshot's own Writes verb: a caller's, in any words and in Snapshot's own, and Snapshot's words a -c pair off, are refused | TestASubcommandOutOfItsFormStartsNothing | form takes any stash verb | `stash, gitrun's own Args, Writes true: <nil>, want ErrUnknownVerb` |
| Snapshot's commit and its index commit, and CommitTree's commit, are gitrun <gitrun@invalid>'s, whatever the repository's author.*, committer.* and user.* and the process's GIT_AUTHOR_* and GIT_COMMITTER_* name | TestSnapshotRecordsTheWorkTreeAndMovesNoRef, TestSnapshotsIdentityIsNoneTheProcessSets, TestCommitTreeMakesACommitOfATree, TestCommitTreesIdentityIsNoneTheProcessSets | argv leaves out identPins | `<commit>'s author is not gitrun <gitrun@invalid>:` and `<commit>'s committer is not gitrun <gitrun@invalid>:`, in each |
| Snapshot runs no clean filter the repository's own configuration defines: NotReady, FilterConfig, and stash never starts | TestSnapshotRecordsTheWorkTreeAndMovesNoRef | Snapshot's `defined(set, true, ...)` call drops `"filter.<driver>.clean"` | `Snapshot, a local clean filter: the repository's program ran` |
| Snapshot runs no git status in a checked-out submodule: NotReady, Submodule, naming it, and stash never starts | TestSnapshotRunsNoProgramASubmoduleOrTheRepositoryNames | Snapshot leaves out noSubmoduleOut | `Snapshot, a checked-out submodule: <nil>, want a *NotReady, Submodule, whose Found is sub` |
| diff runs only as WorkDiffers' own Writes verb: a caller's, in any words and in WorkDiffers' own, and WorkDiffers' words a word off, are refused | TestASubcommandOutOfItsFormStartsNothing | form takes any diff verb | `diff, gitrun's own Args, Writes true: gitrun: the values or the input do not fit the verb: "probe": value 1 is missing or not of its slot's kind, want ErrUnknownVerb` |
| WorkDiffers runs no clean filter the repository's own configuration defines: NotReady, FilterConfig, and diff never starts | TestWorkDiffersAnswersWhetherAPathDiffers | WorkDiffers' `defined(set, true, ...)` call drops `"filter.<driver>.clean"` | `WorkDiffers, a local clean filter: the repository's program ran` |
| archive runs only as Archive's own Writes verb: a caller's, in any words and with `--remote`, and in Archive's own, and Archive's words a word off or added, are refused | TestASubcommandOutOfItsFormStartsNothing | form takes any archive verb | `archive, gitrun's own Args, Writes true: gitrun: the values or the input do not fit the verb: "probe": value 1 is missing or not of its slot's kind, want ErrUnknownVerb` |
| Archive runs no smudge or process filter of any scope git reads, the account's under WithHome among them: NotReady, FilterConfig, and archive never starts | TestArchiveWritesTheCommitsTree | Archive's `defined(set, false, ...)` call drops `"filter.<driver>.smudge"` | `Archive, a local smudge filter: the repository's program ran` |
| Archive's tar and BlobTo's blob past 64 MiB arrive whole, and no Write of either carries more than one read of git's output, 32 KiB, to a writer slow at first | TestAStreamPast64MiBArrivesWholeOneReadAtATime | streamOut.run leaves out Stream | `BlobTo to a slow writer: a Write of 53821440 bytes, want at most the 32768 of one read` |
| Archive and BlobTo have a Long verb's deadline: a writer slower than the Git's own still gets the whole stream | TestASlowWriterGetsTheWholeStream | verbArchive and verbBlobTo without Long | `BlobTo to a writer slower than the Git's deadline: git cat-file failed: gitrun: git did not end before the deadline (500ms), 98226 bytes, want nil and all 1048576` |
| Archive ends git at its writer's first error or short write, answers it, and gives the writer nothing more | TestArchiveEndsAtItsWritersFirstError | streamOut.Write does not stop the run | `Archive to a writer that fails: runs ["version" "config-programs" "work-top" "resolve-commit" "archive"], the last not an archive that was ended, with code -1` |
| A stream run whose git fails is an *Exited with git's own words, and one whose stderr is past 4 KiB is ErrPastCap | TestAStreamWhoseGitFailsNamesGitsWords | streamOut.run does not hand on what streamErr kept | `BlobTo of a git that fails: git cat-file failed: git exited 3: "", want an *Exited of 3 with "fatal: the pack is broken"` |
| BlobTo reads only a full object name, 40 or 64 lowercase hex: a revision (`HEAD:x`, `main~1`), a short name, upper case and a dash's are ErrValue and start nothing, as are a nil writer, a limit of 0 or below and one with no room for the 97 bytes beside the blob | TestBlobToRefusesAnythingButAFullObjectName | oidValue taken out; and, apart, the nil-writer check; and, apart, the limit's range | `BlobTo, HEAD:x: git cat-file printed what it does not print: the blob HEAD:x ended short, want ErrValue`; `BlobTo, a nil writer: ... the blob aaaa... ended short, want ErrValue`; `BlobTo, a cap of 0: ... ended short, want ErrValue` |
| BlobTo streams the whole blob, 5 MiB under a 6 MiB limit, to the caller's writer | TestBlobToStreamsOneBlobUnderTheCallersCap | the copy hands on only the first MiB | `BlobTo of a 5 MiB blob under 6 MiB: <nil>, 1048576 bytes, want nil and the blob's 5242880` |
| BlobTo of a blob one byte past the limit is a `*Failed` matching ErrPastCap, and the writer is given nothing | TestBlobToStreamsOneBlobUnderTheCallersCap | the header's size check taken out | `BlobTo under a cap one byte short: <nil>, 65 writes, want a *Failed matching ErrPastCap and none` |
| BlobTo of a tree's or a commit's object name is an ErrValue naming its type, and the writer is given nothing | TestBlobToStreamsOneBlobUnderTheCallersCap | the header's type check taken out | `BlobTo of a tree: <nil>, 1 writes, want an ErrValue naming "tree" and none` |
| BlobTo of an object name the repository lacks is a `*Missing` naming it | TestBlobToStreamsOneBlobUnderTheCallersCap | the header's missing line taken out | `BlobTo of abab...: git cat-file printed what it does not print: "abab..." does not head the object abab..., 0 writes, want a *Missing` |
| A writer's error part-way through ends BlobTo with that error, and a short write is io.ErrShortWrite | TestBlobToStreamsOneBlobUnderTheCallersCap | the writer's error dropped; and, apart, the short-count check | `BlobTo to a writer that fails after 64 KiB: <nil>, 65536 bytes taken, want its error after some`; `BlobTo to a writer that writes short: <nil>, want io.ErrShortWrite` |
| BlobTo runs no filter and takes no Programs refusal: with a local smudge or process filter that leaves a mark and exits 1, and `.gitattributes` giving the blob's path `filter=x`, it writes the raw bytes, answers nil, and no mark is left | TestBlobToRunsNoFilterTheRepositoryDefines | BlobTo given Archive's Programs check | `BlobTo, a local smudge filter on the blob: the repository's configuration sets "filter.x.smudge", a filter program git would run and no setting of gitrun's turns off, "", want nil and the bytes as stored, "a\n"` |
| BlobTo reads what git prints whole: a blob short of its size, no newline after it, bytes past it, another object's header, a header line of 96 bytes or more, and exit 1 after the whole blob are each a `*Failed` | TestBlobToReadsWhatGitPrintsWhole | each check taken out, apart: the end check, the newline, the bytes past, the header's object, the header's length, the run's error | `BlobTo of "cccc... blob 10\nabc", exit 0: <nil>, want a *Failed`; `... blob 3\nabcX ...`; `... blob 3\nabc\nmore ...`; `BlobTo of "dddd... blob 3\nabc\n", exit 0: <nil>, want a *Failed`; `BlobTo of "cccc... blob 1111...\nabc\n": ... "1111..." is no size, want a *Failed saying "not a line of under 96 bytes"`; `BlobTo of "cccc... blob 3\nabc\n", exit 1: <nil>, want a *Failed` (red lines from before the row's object name became abc's, f2ba...) |
| BlobTo hashes the bytes as they pass and compares the sum with the name: another blob's loose object put under a name, which cat-file serves with exit 0, is a `*Failed` with every byte written; and, of a stand-in, bytes that do not hash to a SHA-1 or a SHA-256 name | TestBlobToRefusesABlobStoredUnderAnotherName, TestBlobToReadsWhatGitPrintsWhole | the compare taken out | `BlobTo of a name whose loose object is another blob's: <nil>, "b\n", want a *Failed saying the bytes do not hash to its name, with b.txt's bytes written` |
| Under GODEBUG=fips140=only, BlobTo of a 40-digit name is an error matching errors.ErrUnsupported naming the mode, and no git starts: in a helper process, this test run again, so the mode reaches no other test | TestBlobToRefusesA40DigitNameUnderFIPSOnly | the fips140.Enforced check taken out | `the helper under GODEBUG=fips140=only: exit 2, <nil>` with `panic: crypto/sha1: use of SHA-1 is not allowed in FIPS 140-only mode` on go-proc's sink goroutine |
| Untracked leaves out a file the work tree's `.gitignore` or info/exclude ignores, and lists the untracked `.gitignore` and a file neither ignores | TestUntrackedLeavesOutAnIgnoredFile | verbUntracked drops `--exclude-standard` | `Untracked beside a.log and x.tmp ignored: [".gitignore" "a.log" "keep.txt" "x.tmp"], want [".gitignore" "keep.txt"]` |
| Untracked lists each file of a new folder by its own path, and from a folder below the top that folder's files relative to it | TestUntrackedListsAFileInANewFolder | verbUntracked takes `--directory` | `Untracked of a new folder: ["new/" "top.txt"], want ["new/deep/f.txt" "new/g.txt" "top.txt"]`; `Untracked from new/: ["./"], want ["deep/f.txt" "g.txt"]` |
| Untracked answers a name with a space, a tab, a double quote, a backslash, a letter past ASCII or (off Windows) a newline whole and unquoted | TestUntrackedGivesANameWithANewlineOrASpaceWhole | verbUntracked drops `-z` | `Untracked(...): git ls-files printed what it does not print: a record is not ended by NUL` |
| Untracked of a clean tree is a list of length 0, not nil | TestUntrackedOfACleanTreeIsAnEmptyList | parseUntracked starts from a nil list | `Untracked of a clean tree: []string(nil), want an empty list, not nil` |
| Untracked past 4 MiB is a `*Failed` matching ErrPastCap and no list; a listing past 64 KiB and within 4 MiB is answered whole; an entry not ended by NUL or empty is a `*Failed` | TestUntrackedPastTheBandIsNoShortList | verbUntracked takes maxStdout; and, apart, parseUntracked's empty-entry check taken out | `Untracked of 10923 paths past 64 KiB: 0, git ls-files failed: gitrun: git printed more than its cap, want each`; `Untracked of an empty entry: ["a.txt" ""], <nil>, want a *Failed and no list` |
| Untracked lists a nested repository as one entry, its folder and `/`, and nothing within it | TestUntrackedListsANestedRepositoryAsOneEntry | parseUntracked trims a trailing `/` | `Untracked beside a nested repository: ["sub" "z.txt"], want ["sub/" "z.txt"]` |
| Untracked takes no refusal of a filter and runs none: with a local clean and process filter that leaves a mark and exits 1, and `.gitattributes` giving the file `filter=x`, it lists the file, answers nil, and no mark is left | TestUntrackedRunsNoFilterTheRepositoryDefines | Untracked given Status's Programs check | `Untracked under a planted filter: [], the repository's configuration sets "filter.x.clean", a filter program git would run and no setting of gitrun's turns off, want [u.txt] and nil` |
| Status of a root outside the work tree git reports, under a local core.worktree naming another folder or a folder below root, or of the `.git` folder, is a `*NotReady`, OutsideWorkTree, and git status never runs | TestStatusOutsideTheWorkTreeIsNotReady | Status without its inWorkTree read | `Status under a core.worktree naming another folder: {Branch:master ... Changed:1 Untracked:1 ...}, <nil>, want a *NotReady, OutsideWorkTree` and `git status ran: ["version" "config-programs" "config-hooks" "status"]`; `Status of the .git folder: ..., git status failed: git exited 128: "fatal: this operation must be run in a work tree", want a *NotReady, OutsideWorkTree` |
| Untracked and Status under a local core.worktree naming the folder above root, where git answers that root is in a work tree, are each a `*NotReady`, OutsideWorkTree: the top git reports is not the repository's own | TestAWorkTreeAboveRootIsNotReady | inWorkTree accepts any work tree that holds root, its top compare taken out | `Untracked under a core.worktree naming the folder above root: ["a.txt" "sub/s.txt"], <nil>, want a *NotReady, OutsideWorkTree, and no list`; `Status ...: {... Changed:2 Untracked:1 ...}, <nil>, want a *NotReady, OutsideWorkTree` |
| Untracked and Status of a folder below the top of an ordinary repository's work tree are read, not refused: the folder's untracked file relative to it, and the whole tree's counts | TestARootBelowItsOwnTopIsRead | inWorkTree compares git's top with root itself, not the repository's own top | `Untracked of a folder below the top: [], the work tree git reports for the folder is not its repository's own, ..., want ["new.txt"], nil`; `Status of a folder below the top: ... want one changed path and one untracked, nil` |
| Untracked and Status of a folder below the top of a linked work tree, whose `.git` is a gitfile naming its git dir, are read: the gitfile is taken as the folder it names | TestARootBelowALinkedWorkTreesTopIsRead | ownTop takes no gitfile as naming the git dir | `Untracked of a folder below a linked work tree's top: [], the work tree git reports for the folder is not its repository's own, ..., want ["other.txt"], nil`; `Status of a folder below a linked work tree's top: {... Untracked:0 ...}, the work tree git reports ..., want one untracked path, nil` |
| ... and where the gitfile names its git dir by a relative name (`gitdir: ../<admin>`, as an absorbed submodule's and a tree added under `worktree.useRelativePaths` do): the name is read from the gitfile's folder, as git reads it | TestARootBelowARelativeGitfilesTopIsRead | isGitDir reads a relative name from the process's own folder (the join removed) | `Untracked of a folder below a relative gitfile's top: [], the work tree git reports for the folder is not its repository's own, so git would answer for another folder's files, want ["other.txt"], nil`; `Status of a folder below a relative gitfile's top: {... Untracked:0 ...}, the work tree git reports ..., want one untracked path, nil` |
| A `.git` below the top that is not the git dir git reports is walked past: with an empty sub/.git and core.worktree naming sub, Untracked and Status of sub are each a `*NotReady`, OutsideWorkTree; with no core.worktree, beside an empty sub/.git or a sub/.git that links to nothing, sub is read as a root below the top | TestADotGitThatIsNoGitDirIsWalkedPast | ownTop stops at any `.git` entry again | `Untracked of sub: ["new.txt" "s.txt"], <nil>, want a *NotReady, OutsideWorkTree, and no list`; `Status of sub: {... Changed:2 Untracked:2 ...}, <nil>, want a *NotReady, OutsideWorkTree`; `Untracked of sub: [], the work tree git reports for the folder is not its repository's own, ..., want ["new.txt"], nil` (an empty sub/.git, and a link to nothing alike) |
| Untracked of a root outside the work tree git reports, under a local core.worktree naming another folder or a folder below root, or of the `.git` folder, is a `*NotReady`, OutsideWorkTree, and no list | TestUntrackedOutsideTheWorkTreeIsNotReady | Untracked without its inWorkTree read | `Untracked under a core.worktree naming another folder: ["theirs.txt"], <nil>, want a *NotReady, OutsideWorkTree, and no list`; `... naming a folder below root: ["keep"], <nil>, ...`; `Untracked of the .git folder: [], git ls-files failed: git exited 128: "fatal: this operation must be run in a work tree", ...` |
| TopLevel of a repository's top, of a folder below it, of a linked work tree and of a folder below that is git's --show-toplevel in this system's form, which Status, Untracked and Worktrees take as their root; it starts inWorkTree's three reads, each once, and no band check | TestTopLevelIsARootEveryReadTakes | TopLevel opens its session as a read of objects | `TopLevel of the top started ["version" "work-top" "top-level" "git-dir"], want ["work-top" "top-level" "git-dir"]` |
| TopLevel outside any repository, of a bare repository's folder, of a repository of a format git does not know, and (a stand-in exiting as git does there) of one another user owns, is a `*NotReady`, NoRepository, and `""`; Untracked outside any is a `*Failed` still | TestTopLevelOfNoRepositoryIsNotReady | TopLevel without its exit 128 case | `TopLevel outside any repository: "", git rev-parse --is-inside-work-tree failed: git exited 128: "fatal: not a git repository ...", want "" and a *NotReady, NoRepository` |
| TopLevel of a repository's `.git` folder, or under a local core.worktree naming another folder, one below or the one above, is a `*NotReady`, OutsideWorkTree, and `""` | TestTopLevelOutsideTheWorkTreeIsNotReady | inWorkTree takes any answer of --is-inside-work-tree; inWorkTree without its top compare | `TopLevel of the .git folder: "", git rev-parse --show-toplevel failed: git exited 128: ..., want "" and a *NotReady, OutsideWorkTree`; `TopLevel under a core.worktree naming the folder above: "/...", <nil>, want "" and a *NotReady, OutsideWorkTree` |
| TopLevel of a repository whose configuration git cannot parse, which exits 128 as no repository does, is a `*Failed`, never NoRepository | TestTopLevelOfAConfigGitCannotParseIsFailed | every exit 128 read as NoRepository | `TopLevel of a repository whose configuration cannot be parsed: "", git read no repository's configuration at the folder: ..., want "" and a *Failed` |
| TopLevel of a top printed with no newline, or not clean, is a `*Failed` and `""`, and of a relative dir ErrBadPath with nothing started | TestTopLevelRefusesAPathGitDoesNotPrint | TopLevel answers what git printed | `TopLevel of no newline: "/...", <nil>, want "" and a *Failed` |
| ProgramFolders of the host's git is two folders that are there, one with sh.exe, and starts `--exec-path` alone (Windows) | TestProgramFoldersOfTheHostsGitHoldSh | programFolders without usr\bin | `ProgramFolders of the host's git: ["C:\\Program Files\\Git\\ucrt64\\bin"], <nil>, want two folders, nil` |
| ProgramFolders of a git started by a program in another folder is that git's folders (Windows) | TestProgramFoldersBehindAShimAreTheGitsOwn | ProgramFolders reads the folders beside New's path | `ProgramFolders behind a shim: [], git --exec-path names no program folders: GetFileAttributesEx ...\ucrt64\bin: The system cannot find the path specified., want ["C:\\Program Files\\Git\\ucrt64\\bin" "C:\\Program Files\\Git\\usr\\bin"], nil` |
| A GIT_EXEC_PATH of the caller's process that names another whole install changes nothing (Windows) | TestProgramFoldersTakeNoExecPathOfTheProcess | env adds the process's GIT_EXEC_PATH | `ProgramFolders under a planted GIT_EXEC_PATH: ["...\\001\\Git\\mingw64\\bin" "...\\001\\Git\\usr\\bin"], want ["C:\\Program Files\\Git\\ucrt64\\bin" "C:\\Program Files\\Git\\usr\\bin"]` |
| The first folder has the name git answered, one no build has among them, with either slash in the answer (Windows) | TestProgramFoldersTakeTheNameGitAnswers | programFolders with mingw64 written out | `ProgramFolders of ".../Git/ucrt64/libexec/git-core": [], git --exec-path names no program folders: GetFileAttributesEx ...\Git\mingw64\bin: The system cannot find the path specified., want ["...\\Git\\ucrt64\\bin" "...\\Git\\usr\\bin"], nil` |
| An exec path of another shape, an install at the top of its volume, a folder missing or a file in its place, and a git that fails are each a `*Failed` and no folders (Windows) | TestProgramFoldersRefuseAnotherShape | programFolders without the check each case names | `ProgramFolders of no usr\bin: ["...\\Git\\ucrt64\\bin" "...\\Git\\usr\\bin"], <nil>, want none and a *Failed saying "\\usr\\bin: "` |
| ProgramFolders on Linux and macOS is none and no error, and git is not started | TestProgramFoldersAreNoneHereAndGitIsNotStarted | hasProgramFolders true there | `ProgramFolders: [], git --exec-path names no program folders: it is not one absolute, clean path: "", want none, nil` |
| Interpreter of the host's git brings `sh`, asked for as `sh`, `/bin/sh` and `/bin/sh.exe -e`, and no program of a name no install has, each by `--exec-path` alone, and what is looked for is the `.exe` and never the path (Windows) | TestInterpreterOfTheHostsGit | look is the path as written there too; and, apart, false there as elsewhere | `Interpreter of "/bin/sh" by the host's git: {look:/bin/sh brings:true}, <nil>, want {look:sh.exe brings:true}, nil`; the second not run; by reading: `Interpreter of "sh" by the host's git: {look:sh brings:false}, <nil>, want {look:sh.exe brings:true}, nil` |
| Interpreter of a planted install finds a program of any name in either folder and none in neither, and gives the `.exe` to look for in both cases; beside `busybox.exe` it brings `sh`, as `sh.exe`, and another name is a `*Failed`, as every name is with no usr\bin, with nothing to look for (Windows) | TestInterpreterLooksInTheGitsOwnFolders | findsProgram with a fixed list of names | not run under this text; by reading: `Interpreter of "/usr/bin/a-name-no-list-has" in a planted install: {look:a-name-no-list-has.exe brings:false}, <nil>, want {look:a-name-no-list-has.exe brings:true}, nil` |
| git for Windows looks for the name with `.exe`, or as it is where it ends so in any case; every other system takes the path up to the first space; each rule is held on every system | TestWhatIsLookedForOnEachSystem | exeName adds `.exe` to a name that has it | `git for Windows looks for "/bin/SH.EXE" as "SH.EXE.exe", want "SH.EXE"` |
| A program is found in either folder by its .exe alone, whatever its name, and `sh` where busybox.exe is | TestAnInterpreterIsLookedForInTheFolders | findsProgram with a fixed list of names | `one in the first folder: false, <nil>, want true, nil` |
| A folder that is gone, or a file in its place, is a `*Failed` where the other folder has no such program, and no hindrance where it has | TestAFolderThatCannotBeLookedAtIsNoFalse | holdsFile without its listing of the folder; and, apart, findsProgram with a fixed list of names | `perl with a folder that is gone: false, <nil>, want false and a *Failed`; `perl with a folder that is gone: true, <nil>, want false and a *Failed` |
| A folder this account may enter and not list is a `*Failed`, never false (not on Windows; an account that lists it all the same, as root does, gets false) | TestAFolderThatCannotBeListedIsNoFalse | holdsFile without its listing of the folder; and, apart, findsProgram with a fixed list of names | `sh in a folder of mode 0100, listed with open .../001: permission denied: false, <nil>, want false, and a *Failed where it can't be listed`; `sh in a folder of mode 0100, listed with open .../001: permission denied: true, <nil>, want false, and a *Failed where it can't be listed` |
| The interpreter's name is what follows the last slash of the whole text, up to a space | TestInterpreterReadsTheNameAsGitDoes | interpreterName cuts at the first space before it looks for the slash | not run; by reading: `the interpreter of "/bin/sh -e /x/y": "sh", <nil>, want "y", nil` |
| A name of which nothing is left, one with a colon or backslash in what is left, and one with a control character is ErrValue with nothing to look for, and git is not started | TestInterpreterRefusesANameBeforeGitIsStarted | interpreterName without the check each name fails | not run; by reading: `Interpreter of "sh:x": "sh:x", false, <nil>, want "", false, ErrValue` |
| Interpreter on Linux and macOS gives the path as written, up to the first space, and false with no error, and git is not started | TestInterpreterIsThePathAsWrittenHereAndGitIsNotStarted | hasProgramFolders true there | not run; by reading: `Interpreter of "sh": "", false, ..., want "sh", false, nil` |
| Untracked beside a folder of mode 0 that holds a file, which ls-files leaves out with a warning and exit 0, is a `*Failed` naming the warning, and no list; an exit 0 with two lines on stderr names the first alone (not on Windows; an account that opens the folder all the same, as root does, is asked by reading it, and gets both files, nil) | TestUntrackedOfAFolderGitCannotOpenFails, TestUntrackedPastTheBandIsNoShortList | verbUntracked without quiet | `Untracked beside a folder of mode 0: ["u.txt"], <nil>, want a *Failed naming git's warning, and no list` |
| Untracked runs no fsmonitor a local core.fsmonitor names, and its run gives git `-c core.fsmonitor=false` and `-c core.untrackedCache=false` | TestUntrackedRunsNoFsmonitorAndPinsTheUntrackedCacheOff | the prefix drops `core.fsmonitor=false`; and, apart, argv drops untrackedPins | `Untracked under a planted core.fsmonitor: the repository's program ran (".../prog 2 1796798388162999000\n...")` and `the untracked run's argv [...] holds no -c core.fsmonitor=false`; `the untracked run's argv [...] holds no -c core.untrackedCache=false` |
| Every verb that writes an index (update-index, read-tree, write-tree, merge `--ff-only`, worktree add, WriteTree, Snapshot, WorkDiffers) runs no clean, smudge or process filter the repository's own configuration defines, with an entry racily clean: NotReady, FilterConfig, Found the key, the verb never starts and the index is unchanged | TestAnIndexWriteRefusesAFilterTheRepositoryDefines | start without the filtersOff read; Snapshot's and WorkDiffers' `defined` calls without `"filter.<driver>.smudge"` (the test's first commit, before the refusal) | `update-index --index-info, a process filter: the repository's program ran (".../prog \n"); the run gave <nil>` |
| worktree add runs no filter behind an include the repository's own configuration holds whose condition holds only for the new work tree (`gitdir:worktrees/`, `onbranch:` of its branch): NotReady, FilterConfig, Found the include's key, and no work tree is made | TestWorktreeAddRefusesAnIncludeTheRepositoryDefines | filtersOff without its includeKey check (the test's first commit, before the refusal) | `includeIf gitdir:worktrees/: ... want a *NotReady, FilterConfig, whose Found is includeif.gitdir:worktrees/.path` |
| WriteTree reads only an index in the repository's own git dir or below the temporary folder, out of the work tree and any `.git` folder, each read through its links, and not itself a link: one in the work tree, another repository's git dir, or reached through a link is an ErrValue, and write-tree never starts | TestWriteTreeWritesAnIndexsTrees | WriteTree drops its indexPlace call | `WriteTree, an index in the work tree: "<tree>", <nil>, want ErrValue` |
| HookKeys reads the file through no link at its name: a link is a `*Failed`, and git never starts | TestHookKeysNamesEachHookKeyOfTheFile | HookKeys reads with os.ReadFile, which follows a link, in place of readCapped | `HookKeys of a link: ["hook.a.command"], <nil>, ran ["config-hook-keys"], want a *Failed and nothing run` |
| HookKeys answers no key holding a control character, an escape sequence among them | TestHookKeysNamesEachHookKeyOfTheFile | parseHookKeys drops its control-character case | `HookKeys of a key holding an escape sequence: ["hook.a\x1b[31mb.command"], <nil>, want a *Failed` |
| HookKeys' config read runs without Writes only word for word: one word off, or `--includes`, is ErrUnknownVerb | TestAVerbThatCanWriteRunsOnlyWithWrites | isClosed takes any config verb whose first three words are HookKeys' | `"config -z --no-includes --file - --get-regexp ^(hook\|include\|includeif)\\." without Writes: <nil>, want ErrUnknownVerb` |
| FormatPretty's config read runs without Writes only word for word: one word off is ErrUnknownVerb | TestAVerbThatCanWriteRunsOnlyWithWrites | isClosed takes any config verb whose first two words are FormatPretty's | `"config -z --get-all" without Writes: <nil>, want ErrUnknownVerb` |
| FormatPretty is true for format.pretty in any scope git log reads, an include followed, and an exit past 1 is an error, never false | TestFormatPrettyIsWhetherAnyScopeSetsIt | FormatPretty answers false for every error | `FormatPretty of a configuration git cannot parse: false, <nil>, want false and an *Exited` |
| merge `--ff-only` applies no stash merge.autoStash makes | TestNoProgramTheRepositoryNamesRunsForANewSubcommand, TestTheArgvIsThePrefixThenTheVerb | no `--no-autostash` after merge | `merge --ff-only, autoStash: the program of "merge.probe.driver" ran` |
| clone copies no template's config | TestNoProgramTheRepositoryNamesRunsForANewSubcommand, TestTheArgvIsThePrefixThenTheVerb | no `--template=` after clone | `a Transports clone: git was run with [...]` and `fatal: transport 'probe' not allowed` |
| every Transports verb runs with `--upload-pack=git-upload-pack` | TestNoProgramTheRepositoryNamesRunsForANewSubcommand, TestTheArgvIsThePrefixThenTheVerb | the pin added for fetch alone | `ls-remote by url: the program of "remote.origin.uploadpack" ran` |
| a reader's revision, path or name starting with `-` is ErrValue, and nothing starts | TestAReaderHandedADashStartsNothing | dashed refuses only `-x` | `Blame -L1 a.txt: ... "-L1" starts with '-', want ErrValue` and `a reader handed a dash: git was started` |
| Blame runs no textconv | TestBlameAndChangedRunNoDiffProgram | no `--no-textconv` on blame | `Blame with diff.x.textconv: the repository's program ran` |
| Log answers each commit's author, committer and message as its object stores them: no mailmap, nothing cleaned, and never a commit a replace ref puts over it | TestLogAnswersEachCommitAsStored | `--no-replace-objects` taken out of the run's prefix | `Log(merge, odd) under a mailmap and a replace ref: [{ID:... Message:replaced\n}], <nil>, want {...Message:odd\n} as stored` |
| Log in a shallow clone is a `*NotReady`, Shallow, and no rev-list or cat-file runs | TestAShallowCloneAnswersNoHistory | Log's notShallow call taken out | `Log from "...": <nil>, want a *NotReady, Shallow` |
| Patch reads every file as text, a `-diff` one among them, and the stored objects, never a replacement; no diff program runs | TestPatchIsWhatTheRangeAddsAsText | no `--text` in patchWords | `Patch = "diff --git a/key.bin b/key.bin\n...Binary files /dev/null and b/key.bin differ\n...", want it to hold "+token=planted\n"` and `want key.bin as text` |
| Patch and CommitPatch answer a deleted file as its header lines alone, so deletions past 4 MiB are answered, and a patch of additions past 4 MiB is still ErrPastCap | TestAPatchPastTheCapIsAnsweredWhenDeletionsMakeIt | no `--irreversible-delete` in verbPatch and verbCommitPatch | `Patch of two deletions past the cap = "", gitrun: ...: past cap, want "diff --git a/a.big b/a.big\ndeleted file mode 100644\nindex ..."` |
| PatchPaths reads a range past 4 MiB in batches of its paths, each under the cap, and the read of one path past it names that path | TestPatchPathsReadsARangePastTheCapInBatches | PatchPaths runs Patch's verb, no paths; and, apart, no naming of the one path | `PatchPaths of ["one/a.big" "one/b.big"]: git diff-tree failed: gitrun: git printed more than its cap, want its patch`; `PatchPaths of one file past the cap: 0 bytes, git diff-tree failed: gitrun: git printed more than its cap, want a *Failed matching ErrPastCap that names dir/over.big` |
| PatchPaths renders each Include path after `:(literal)` and each Exclude path after `:(exclude,literal)`, so each path, a wildcard's, magic's or a dash's, and an Exclude path that looks like magic, `:(top)x`, is a name alone; and reads only from the top of the work tree | TestPatchPathsReadsEachPathAsAName | an include written after `./`; and, apart, an exclude written after `:!`; and, apart, no onTop read | `PatchPaths of "*.txt" = "diff --git a/*.txt b/*.txt\n...+star\ndiff --git a/[an].txt b/[an]...", want that file's addition alone`; `PatchPaths with :(top)x in Exclude holds :(top)x's addition: true, want false (<nil>)`; `PatchPaths below the top = "", <nil>, want a *NotReady, BelowTop` |
| PatchPaths with Exclude reads a range less those paths, Exclude alone and with Include, so a range whose one file passes the cap is read less that file | TestPatchPathsReadsARangePastTheCapInBatches | an exclude written as an include, `:(literal)` | `PatchPaths of {Include:[one] Exclude:[one/b.big]} holds one/b.big's addition: true, want false`; `PatchPaths of {Include:[] Exclude:[one]} holds c.big's addition: false, want true`; `PatchPaths with the file past the cap in Exclude = "", git diff-tree failed: gitrun: git printed more than its cap, want small.txt's addition alone` |
| PatchPaths of no paths, or of a path out of a tree, `..` among them, is ErrValue and starts nothing | TestPatchPathsRefusesAPathOutOfATree | no check of an empty list; and, apart, checkTreePath takes a `..` part | `PatchPaths of no paths: "", git rev-parse --is-shallow-repository printed what it does not print: "", want ErrValue`; `PatchPaths of a/../b: "", the folder is not the top of its git repository, want ErrValue` |
| CommitPatch and Changes read a merge against its first parent | TestCommitPatchIsAgainstTheFirstParentOrNothing | no `--diff-merges=first-parent` in verbCommitPatch and verbChanges | `CommitPatch of the merge = "", want b.txt added over its first parent, and no c.txt` |
| Changed names a rename as both its paths, as `diff --name-only --no-renames` | TestTheReadersAnswerWhatGitPrints | diff-tree takes `-M` for `--no-renames` | `Changed side <oid> = ["a.txt" "d/b2.txt"], want ["a.txt" "b.txt" "d/b2.txt"]` |
| Names under NewPaths answers no path the head lacks, and a rename by its new path | TestNamesAnswersThePathsTwoTreesDiffer | verbNames drops `--diff-filter=d` from NewPaths | `Names, NewPaths, a rename by its new path and no deletion (NewPaths) = ["d.txt" "k.txt" "n/new.txt" "r.txt" "s p.txt"], <nil>, want ["k.txt" "n/new.txt" "r.txt" "s p.txt"]` |
| RemoteURL answers the url configured, with no user name or password, not insteadOf's | TestTheReadersAnswerWhatGitPrints | RemoteURL keeps the userinfo | `RemoteURL account = "https://user:pw@example.com/a.git", want it with no user name or password` |
| ScopeHookKeys answers an include key and not the keys of the file it names; a scope no file holds, or a key off the list, is ErrValue and starts nothing | TestScopeHookKeysAnswersAnIncludeAndNotWhatItIncludes, TestAScopeReadOfNoScopeOrKeyStartsNothing | `--includes` in place of `--no-includes` (dropping `--no-includes` would not redden: an explicit scope follows no include by default) | `the local scope's hook keys: [... "hook.z.command" ...], <nil>, want ["hook.a.event" "include.path" "includeif.onbranch:main.path"]` |
| clone, ls-remote, worktree and merge run only with Writes, each in its own form | TestEveryVerbGitrunDoesNotRunStartsNothing | reads takes the four | `merge --ff-only without Writes: <nil>, want ErrUnknownVerb` |
| Find reads PATH before this system's places, and answers PATH's git | TestFindAnswersTheGitOnPathBeforeAListedOne | onPath answers no place | `find: ".../002/git", <nil>; want ".../001/git" and no error` |
| Find skips a place that holds no git and answers the first listed one that does | TestWithNoGitOnPathFindAnswersTheFirstListedOne | find stops at the first place that fails | `find: "", gitrun: found no git to start: PATH: ".../001/git": file does not exist; want ".../003/git" and no error` |
| Find's error names every place it looked, each PATH entry's git among them, and matches fs.ErrNotExist, not ErrProgram, where none was there | TestWithNoGitFindNamesEveryPlaceItLooked | noGit names its last place alone | `the error does not name "PATH": gitrun: found no git to start: ".../003/bin/git": file does not exist` |
| Find takes no git from a relative PATH entry, and names the entry with ErrProgram | TestFindTakesNoGitFromARelativePathEntry | onPath takes a relative entry | `the error does not name "\".\"": gitrun: found no git to start: PATH: "git": gitrun: not a path gitrun starts git at: "git" is not an absolute, clean path` |
| Find answers no path New refuses (relative, unclean, or holding an =), and no folder | TestFindSkipsAPathNewRefusesAndAFolder | usable skips checkProgram | `find: ".../002/a=b/git", <nil>; want ".../002/git" and no error` |
| Find skips a git its group or others may write, or below a folder others may write, on PATH or at a listed place (ErrProgram) | TestFindSkipsAGitOthersMayWrite | usable skips trust.Path | `find: ".../001/git", <nil>; want ".../004/git" and no error` |
| Find skips a git nobody may run (ErrProgram), and answers a link as found, never its target | TestFindSkipsAGitNobodyMayRunAndAnswersALinkAsFound | find answers trust.Path's link-free path | `find: ".../003/git", <nil>; want ".../004/bin/git" and no error` |
| On Windows, Find reads Git\cmd\git.exe under %ProgramFiles%, names the variable unset when it is empty, and refuses a relative value (ErrProgram) | TestFindReadsGitUnderProgramFilesAndSkipsItUnset | places answers none | `find: "", gitrun: found no git to start: PATH: "...\\002\\git.exe": file does not exist; want "...\\003\\Git\\cmd\\git.exe" and no error` |
| On Windows, Find takes no git.cmd from PATH | TestFindTakesNoGitCmdOnPath | onPath tries git.cmd after git.exe | `find with git.cmd alone on PATH: "...\\001\\git.cmd", <nil>; want an error and no path` |
| Reads are kept only where a stat gives a change time: keepsConfigs is false on Windows and true elsewhere, and the tests take their want from each system's test file (keptHere), not from the constant | TestNothingIsKeptOnWindows | configs_other.go sets keepsConfigs false | `keepsConfigs is false, want true: reads are kept only where a stat gives a change time` |
| A second Status of a work tree whose files have not changed starts status alone; the first starts the configuration reads; on Windows the second starts what the first did, but the version read | TestASecondStatusStartsOnlyStatus | keeps answers false | `the second Status started ["config-programs" "work-top" "top-level" "git-dir" "config-hooks" "status"], want ["status"] (the first started [...])` |
| A second Login fetch from a repository whose files have not changed starts the fetch alone; on Windows it starts what the first did | TestASecondLoginFetchStartsOnlyTheFetch | keeps answers false | `the second fetch started ["config-helpers" "config-hooks" "fetch"], want ["fetch"] (the first started [...])` |
| Once Status's reads are kept, an edit to the repository's config, its config.worktree, WithHome's .gitconfig, an include's file, one made after the read, one named by `~/` from the home, or an includeIf's file whose condition does not hold, has the next Status read the configuration again and answer what it now says: a clean filter of the repository's own is a `*NotReady`, FilterConfig | TestAnEditToAFileOfTheReadSetIsReadAgain | runConfig takes a kept read without its print's Moved; readSet leaves out the include files; baseSet leaves out the home's files; baseSet leaves out config.worktree | `Status after the edit started ["status"], want the configuration read again`; `Status after the edit added a filter to the repository's configuration: <nil>, want a *NotReady, FilterConfig` |
| A Status whose files were written inside fileprint.Settle keeps nothing, and starts no include read | TestAReadInsideTheSettleWindowIsNotKept | readSet starts the include read before its files are settled; every print taken as settled | `Status 1 inside the window started ["version" "config-include-set" "config-programs" ...], want no include read: it keeps nothing` |
| A Status of a folder with no .git of its own, below the top of its work tree, keeps nothing | TestNoReadIsKeptBelowTheTopOfAWorkTree | baseSet takes `<folder>/.git` for the git dir where there is none | `Status 2 of a folder below the top started ["status"], want the configuration read` |
| A folder in a work tree whose .git is an empty folder, which git passes by for the repository above, keeps nothing: a branch moved above reads again, in the same Git and in a new one made with KeepIn | TestKeptNotEmptyDotGit | isRepo answers true | `a new Git answered refs without starting git after the change` |
| A folder in a work tree whose .git holds objects/, refs/ and a HEAD that names nothing, empty or of no ref and no object name of the repository's hash, which git passes by, keeps nothing: a branch and a tag moved above read again in both Gits | TestKeptNotHeadOfNoName | isRepo takes any regular HEAD | `a new Git answered rev-parse --verify refs/tags/t without starting git after the change` |
| A HEAD of ref: and 247 blanks before refs/heads/main, whose refs/ starts past the 255 bytes git reads of HEAD, is a HEAD that names nothing: the folder keeps nothing | TestKeptNotHeadOfNoName (refs/ past 255 bytes) | isRepo judges all of HEAD | `a new Git answered rev-parse --verify refs/tags/t without starting git after the change` |
| A read kept in a nested repository reads again once its .git loses refs/ or objects/, which makes git answer from the repository above: the paths isRepo read are in the print | TestKeptAgainOnceRefsGo | baseSet leaves objects/ and refs/ out of the print | `a new Git answered Programs without starting git after the change` |
| A kept read of a name of hex digits rests on every name git looks it up as: git looks up a name that is no object name of the repository's hash as a ref, and warns of a ref named as one that is | TestKeptHexNameByEveryLookup | lookedUp takes a name of 40 or 64 hex digits for itself alone | `a new Git answered rev-parse --verify aaaa...aaaa without starting git after the change` |
| A kept read of a name of hex digits rests on its own file at the common dir's root, there or not, git's first lookup of it, read in the repository and in a linked worktree | TestKeptHexNameAtGitDirRoot | refWalk takes a name of hex digits as resting on no file; refWalk takes it at the git dir's root, which git never reads in a linked worktree | `a new Git answered rev-parse --verify aaaa...aaaa without starting git after the change`; `--- FAIL: TestKeptHexNameAtGitDirRoot/linked_worktree ... a new Git answered rev-parse --verify aaaa...aaaa without starting git after the change` (and the same Git) |
| No kept read takes a name in git describe's form, ending in -g and hex digits, which git takes for an object name where no ref has it: HasFolder and rev-parse --verify of refs/tags/v1.2-3-g<abbrev> read again once the object is fetched, in both Gits | TestKeptNotDescribeForm | describeForm answers false | `a new Git answered HasFolder of refs/tags/v1.2-3-gfdb805b5ca7c without starting git after the change` |
| An include value is a path as git reads it: after the folder of the file that names it, `~/` from the home, `:(optional)` taken off; `~user/`, `%(prefix)/`, an empty value, one from no file, and `~/` with no home are not followed, and nothing is kept | TestParseIncludeSetReadsEachPathAsGitDoes | parseIncludeSet follows `~user/` as a relative path | `parseIncludeSet("file:/etc/a\|include.path\n~other/x\|"): ["/etc/~other/x"], <nil>; want it refused` |
| An environment that names a git dir, a work tree, a common dir, a system file, an XDG folder, a GIT_CONFIG_* pair, a ceiling, or a name twice, or that lacks GIT_CONFIG_NOSYSTEM=1, has no read set | TestBaseSetKeepsNothingForAnEnvironmentItDoesNotFollow | baseSet reads envNotKept's names | `baseSet with GIT_DIR=<repo>: [...], known; want not known` |
| A pipe at the git dir's commondir is opened with no wait for a writer and is no regular file: baseSet answers at once that it cannot say the set (Linux, macOS) | TestBaseSetOpensAPipeWithoutWaiting | readSmall opens with os.Open | `baseSet with a pipe at commondir did not answer in 10s: it waits on the pipe` |
| A new Git made with KeepIn of the same folder starts no git for for-each-ref, rev-list --count, rev-parse --git-common-dir and HasFolder of an unchanged clone but git version, and answers what the first did; on Windows it starts each | TestKeptAcrossProcesses | runConfig's store Get never answers | `a new Git on the same store started ["version" "refs" "count" "common" "config-promisor" "object-types"] for an unchanged clone; want ["version"]` |
| A moved ref, a fetch that moved a ref, a checkout, a config change and an included config's change each read again in a new Git | TestKeptReadsAgain | the refs' files left out of the print | `refs after a moved ref: answered from the store, with no git started` |
| Every path of every kept print, rewritten, removed, touched or made, reads again; nothing moved reads nothing; packed-refs, shallow, alternates, reftable, HEAD, config and an include are in a print | TestKeptMissesPerPath | shallow left out of refSet | `no print holds repo/.git/shallow` |
| A read of a ref moved inside Settle is not put in the store | TestKeptNothingUnsettled | runConfig's Settled check dropped | `Put("gitrun-kept 1\x002.56.0\x00run\x00...for-each-ref...") of a print not settled` |
| An entry of the keep store put again as bytes gitrun never puts is a miss with no error | TestKeptJunkIsAMiss | decodeResult's error ignored | `refs answered "" over a junk store; want "refs/heads/master 72780e29... \n"` |
| Two Gits made with KeepIn of one folder, at once, each answer what git does | TestKeptConcurrentWriters | every run kept under one key | `HasFolder: git config failed: git config printed what it does not print: no NUL ends it` |
| Only the read shapes above are kept | TestKeptShape | keptAtom takes :short | `keptShape(["for-each-ref" "--format=%(refname:short)" "refs/heads"]) = ["refs/heads"], true; want []` |
| A read of a full name rests on every name git looks it up as: a rev-parse --verify of refs/heads/x that git answers from refs/tags/refs/heads/x, and a HasFolder of refs/heads/y answered missing, read again once that tag moves or is made, in the same Git and in a new one | TestKeptByEveryLookup | lookedUp answers the names alone | `a new Git answered rev-parse --verify refs/heads/x without starting git after the change` |
| A caller's Verb named as one of gitrun's own reads is kept by no name: its rev-parse of a branch reads again once the branch moves, in the same Git and in a new one | TestKeptNotByName | keeps and onDisk take a verb by its name | `a new Git answered a caller's git-dir without starting git after the change` |
| A Login verb's helper read stays in its process under KeepIn: a new Git on a store that a caller's kept read and a whole-configuration Login ls-remote filled reads the account's helpers live, its version read first, and its NoAccount ls-remote sends nothing of the account beyond its helper | TestAHelperOnlyLsRemoteSendsNothingElseOfTheAccount | verbHelpers marked disk | `two helper-only ls-remotes on a new Git on the same store started the account's helper read 0 times, want once: [version config-hooks ls-remote ls-remote]` |
| A reftable repository, an unknown format and an odd refStorage spelling keep nothing | TestRefsByFiles | the refstorage count check dropped | `refsByFiles("[extensions \"x\"]\n\trefStorage = files\n") = true; want false` |
| A per-worktree ref, or refs/bisect, refs/worktree or refs/rewritten as a prefix, is read in the git dir, a symbolic ref is followed, a prefix's folder is walked, a link or junk keeps nothing | TestRefFiles | perWorktree answers false | `refFiles(HEAD) = [".../002/HEAD"], true; want [".../001/HEAD" ".../002/refs/heads/a"]` |
| for-each-ref of refs/bisect, refs/worktree or refs/rewritten in a linked worktree reads again in a new Git once a ref is made in that worktree's folder | TestKeptPerWorktreeFolder | perWorktree takes only the names under the three folders, not the folders | `for-each-ref refs/rewritten answered from the store after refs/rewritten/bad was made in the worktree` |
| A store filled through a launcher whose git read one version answers a new Git that reads the same, and nothing to one that reads another: each read starts again | TestKeptByVersion | diskKey without the version | `refs answered from a store git 2.98.0 filled, through git 2.99.0` |
| decodeResult and decodePaths take what was put and nothing else | TestKeptDecode | decodeResult takes trailing bytes | `decodeResult("\x02\x03out\x00\x00") took it` |
| A store filled by every kept read (Ready, for-each-ref, rev-list --count, rev-parse, HasFolder, Programs, and a write-tree's filter read), with one credential-bearing key git documents planted at a time in the account's and the repository's configuration (an smtp password, a remote's url, pushurl and proxy, a url.<base>.insteadOf and pushInsteadOf base, an http proxy, extraHeader, cookieFile and sslCert, core.askPass, a credential helper and username, a remote named by an address with a user, a remote's url with a token in its query), holds no byte of its secret, or of a token in the write-tree's Env; a promisor remote named by an address with a user, or with a token in its query, leaves its name in no file, HasFolder refusing it, and a new Git on the store refusing it from config-promisor's one key without reading it again | TestKeptHoldsNoConfigValue | promisorForm puts nothing (`return nil, false`); config-programs put on disk whole (`disk: true` on verbPrograms); promisorForm putting git's keys as printed; onDisk keeps a run given an Env; readSet puts the set of a run not on disk | `--- FAIL: TestKeptHoldsNoConfigValue/remote_url's_query_token ... the store's e875bae1... holds the planted G-remote-url's-query-token` (and each of the other 18 keys); `--- FAIL: TestKeptHoldsNoConfigValue/promisor_remote_with_a_query_token ... the store's 1a5d77ab... holds the planted Q-TOKEN-2a7c` (and P-TOKEN-6d2e); `the store's 3c74ad6c... holds the planted E-TOKEN-4b19`; `the store's 3529f575... holds the planted E-TOKEN-4b19`; `HasFolder on a new Git on the store started ["config-promisor"]; want config-promisor's one key read from the store` |
| config-programs is kept in its process alone: a new Git on a folder a first one filled, Programs among its reads, starts config-programs again, and no file of the folder holds its key | TestProgramsNotKeptOnDisk | `disk: true` on verbPrograms | `Programs on a new Git on the store started []; want config-programs, never kept on disk`; `the store's f629b11e... holds the planted --show-scope` |
| New refuses KeepIn of a path not absolute and clean or holding a control character, and of a folder open to its group or a link (keep.ErrNotTrusted); it makes a missing folder 0700 | TestKeepInRefuses | New ignores keep.Open's error | `New(KeepIn("./004")): <nil>, want keep.ErrNotTrusted` |
| ReadArgs runs no hook, whatever folders the drive holds | TestReadArgsRunsNoHookWhateverFoldersTheDriveHolds, TestReadArgsPutGitInTheFolderAndTurnOffTheMonitorAndTheHooks | the path as it was in v0.9.0 | red not taken before the release |
| Where Windows names no system folder, or names it with a character sh reads, ReadArgs' core.hooksPath is a path no folder can be made at, and eight keys at that path fit a command line | TestWithNoSystemFolderTheHooksPathIsOneNoFolderCanHave | belowKernel32 gives an empty path for no folder; it gives a folder with a space its own path; its fallback is 5,000 characters | red not taken before the release |
| HomeOf answers the home git takes from an environment it is given: HOME, on Windows then HOMEDRIVE and HOMEPATH together where they name a folder that is there and not the system's own, then USERPROFILE; the last of a name given twice; no home, an empty HOME among it, is ErrNoHome, and a home WithHome would refuse is ErrBadHome with its reason, each with no folder | TestHomeOfIsTheHomeGitTakes | HomeOf answers an empty string where there is no home; and, apart, USERPROFILE before HOME (Windows) | `HOME empty: HomeOf(["HOME="]) = "", <nil>, want "", gitenv: the environment names no home for git`; `HOME before the share and the profile: HomeOf([...]) = "...\\005", <nil>, want "...\\003", <nil>` |
| The machine's git prints the key of the .gitconfig in the folder HomeOf names, of no other home the environment names, and of no home it names where HomeOf names none | TestHomeOfNamesTheHomeTheRealGitReads | USERPROFILE before HOME (Windows) | `HOME and USERPROFILE: HomeOf names "...\\home3917957946", and git prints "probe.home=home3117326460", <nil>, want "probe.home=home3917957946"` |
| NoProgram is ReadArgs' path of no hook folder, and on Windows an absolute path with a slash below the system's own kernel32.dll, of characters git hands to no shell | TestNoProgramIsReadArgsPathOfNoHookFolder, TestNoProgramIsAPathBelowTheSystemsOwnFile | NoProgram gives os.DevNull on Windows | red not taken before the release |
| On Windows the eight keys and three variables a run pins to no program are each a path below the system's own kernel32.dll | TestEachProgramARunPinsIsBelowTheSystemsOwnFile | prefix gives the keys os.DevNull; env gives SSH_ASKPASS os.DevNull | red not taken before the release |
| A setup helper's git has both editors at gitenv.NoProgram | TestBothEditorsOfASetupAreNoProgram | pins drops sequence.editor | red not taken before the release |
| A file at dev/null below the root of the repository's drive is read neither as the global configuration under NoGlobalConfig nor as the grafts under GIT_GRAFT_FILE at os.DevNull | TestAPlantedDevNullFileIsNoConfigurationAndNoGraft | the NoGlobalConfig case is handed the file's own path | red not taken before the release |
| A Transports fetch that would ask for a login tries to start no program at the prompt, the null device among them | TestATransportsFetchRunsNoProgramTheRepositoryNamesForItsTransport | transportResets and env give os.DevNull for core.askPass and GIT_ASKPASS | red not taken before the release |
| With WorkIn, TreeOf, Excluded, HookKeys, RemoteRefsOf, RemoteRefs and Archive make their folders in the one given, and none in the system's temporary folder, which here is missing | TestWorkInUsesNoTemporaryFolder | TreeOf's folder made by os.MkdirTemp("", ...); then each of the other four so | `TreeOf that ends in an answer: gitrun: a folder for the tree's index: stat /tmp/.../missing: no such file or directory`; the empty hooks folder: `Archive that ends in an answer: git archive failed: stat /tmp/.../missing: no such file or directory` |
| The given folder is empty again after each of those calls, after an answer and after an error | TestWorkInUsesNoTemporaryFolder | TreeOf's os.RemoveAll left out; then each of the others' so | `TreeOf that ends in an answer left ["gitrun-tree-1688379935"] in the work folder`; `HookKeys that ends in an answer left ["gitrun-config-2369792053"] in the work folder` |
| WorkIn refuses a link to a folder | TestWorkInRefusesAFolderItCannotUse | os.Stat for os.Lstat | `WorkIn of a link to a folder: &{/usr/bin/git ...}, <nil>, want no Git and an ErrValue` |
| WorkIn refuses a file | TestWorkInRefusesAFolderItCannotUse | the IsDir check left out | `WorkIn of a file: &{/usr/bin/git ...}, <nil>, want no Git and gitrun: not a value of its kind` |
| WorkIn refuses a path that is not absolute and clean | TestWorkInRefusesAFolderItCannotUse | the checkPath check left out | `WorkIn of a path not clean: &{/usr/bin/git ...}, <nil>, want no Git and gitrun: not a path gitrun hands git` |
| WorkIn refuses a folder whose path holds the character that parts a list of paths | TestWorkInRefusesAFolderItCannotUse | the check for filepath.ListSeparator left out | `WorkIn of a name that parts a list of paths: &{/usr/bin/git ...}, <nil>, want no Git and gitrun: not a value of its kind` |
| A process killed inside TreeOf leaves its copies in the given folder alone | TestWorkInHoldsWhatAKilledProcessLeaves | TreeOf's folder made by os.MkdirTemp("", ...) | `the killed process left [] in its work folder, want TreeOf's folder alone` |
| KeepIn's store is open while only the Git of WorkIn is held | TestWorkInKeepsTheStoreOpen | the cleanup hung on the Git KeepIn was given to | `a new Git on the store started ["version" "config-include-set" ... "object-types"], want ["version"]: WorkIn's Git kept nothing` |
| HookKeys looks for no repository above its folder, though the folder given is in one | TestWorkInInARepositoryAnswersTheSame | noRepo left out of HookKeys' verb | `HookKeys: git config could not read the file: git exited 128: "fatal: bad config line 10 in file .git/config"` |
| The ceiling holds where the folder is named through a link above it | TestWorkInTakesAFolderBehindALinkedParent | noRepo left out of HookKeys' verb | `HookKeys with WorkIn answers [], and ["hook.x.command"] without` |
| Excluded's git init, and the hook read before it, look for no repository above their folder | TestWorkInInARepositoryAnswersTheSame | noRepo left out of match-init; then not passed on to the hook read | each: `Excluded: git init failed: git config could not be read: git exited 128: "fatal: bad config line 10 in file .git/config"` |
| The filter read before an index write has the ceiling of the write | TestWorkInInARepositoryAnswersTheSame | noRepo not passed on to the filter read | `config-programs ran at /tmp/.../work/gitrun-match-1345593658 without GIT_CEILING_DIRECTORIES=/tmp/.../work` |
| A Git and its WorkIn read git's version once | TestWorkInRunsBesideItsGit | WorkIn gives its Git a known of its own | `a new Git ran ["version" "work-top" "resolve-commit" "tree-files"] and its WorkIn then ["version" "work-top" "resolve-commit"], want version in the first alone` |
| A Git and its WorkIn read a commit's listing once | TestWorkInRunsBesideItsGit | WorkIn gives its Git a listing cache of its own | `a new Git ran [... "tree-files"] and its WorkIn then ["work-top" "resolve-commit" "tree-files"], want tree-files in the first alone` |
