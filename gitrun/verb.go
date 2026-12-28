package gitrun

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Verb is what one run of git does: its argv after gitrun's prefix, as fixed words and typed slots,
// the cap on what it prints, and how it runs. gitrun's own verbs are Verbs too, held to the same
// rules.
//
// Run refuses a Verb, with ErrUnknownVerb and before anything starts, unless:
//   - Name is 1 to 64 bytes of a to z, 0 to 9 and -;
//   - Max is 1 to 4 MiB and 96 bytes, the room of a batch read's header;
//   - the Args before git's subcommand are only pairs of Word("-c") and a key=value, a Word or a
//     Joined("key=", kind), and each key, in any case, is one of user.name, user.email,
//     commit.gpgSign, tag.gpgSign, tag.forceSignAnnotated, transfer.fsckObjects and
//     fetch.fsckObjects, or, for a Verb with Transports, core.sshCommand, ssh.variant,
//     credential.helper, http.sslVerify, http.sslCAInfo, http.proxy, http.followRedirects,
//     http.extraHeader, http.cookieFile, http.lowSpeedLimit and http.lowSpeedTime. No other key:
//     not one gitrun pins (gc.auto and maintenance.auto among them), and no include.path or
//     includeIf.<condition>.path, which would set any key from a file;
//   - the subcommand is a Word, one of init, fetch, clone, ls-remote, config, version, rev-parse,
//     rev-list, merge-base, ls-tree, ls-files, cat-file, for-each-ref, hash-object, read-tree,
//     update-index, write-tree, commit-tree, update-ref, tag, status, worktree, merge, diff-tree,
//     blame, merge-tree, stash, diff, archive and mktag: git's own commands, which no alias and no git-<name> program on a search path can stand in
//     for;
//   - without Writes, the subcommand is one that writes nothing and runs no program: version,
//     rev-parse, rev-list (without --output or --show-signature), merge-base, ls-tree, ls-files
//     (without -m or --modified, which runs the clean filter the repository's attributes name to
//     compare a file with the index), cat-file (without --filters) and for-each-ref;
//     and no Word, slot's fixed text or written value holds %G, %(signature or %(*signature, which
//     verify a signature; for-each-ref's --sort is by no signature; and rev-list's --pretty and
//     --format hold no %+G, %-G or "% G", and name no format but git's own, whole and in lower case
//     (raw, medium, short, email, mboxrd, fuller, full, oneline, reference), since any other name
//     may be one the configuration defines, as a format that verifies. Every other subcommand needs
//     Writes, config among them: git takes config's action anywhere, so config -z a.b c --get sets
//     a.b. gitrun's own closed verbs (the
//     config reads, worktree list, and diff-tree's and blame's reads) run without it, each matched
//     argument for argument;
//   - diff-tree and blame run only as gitrun's own closed verbs, with Writes or without, and
//     merge-tree, stash, diff and archive only as gitrun's own Writes verbs, MergeTree's, Snapshot's,
//     WorkDiffers' and Archive's, so no
//     caller's Verb of either runs; a
//     worktree's next word is add, move or remove, and it ends in its only --, then a Path slot and
//     at most one more argument for add, two Path slots for move, or the one Path slot alone for
//     remove, which is `worktree remove -- <Path>` and no other word, never --force, and runs
//     on no Input.Index (Index): git's clean check runs status in the tree, which would read the
//     index GIT_INDEX_FILE names over the tree's own (gitrun's own RemoveWorktree is the forced
//     remove, after a read of its own); a merge's next word is --ff-only, so
//     no option takes it as its value; a clone ends in its only --, the repository and a Path slot;
//     a status has no --ignore-submodules but --ignore-submodules=all, which gitrun adds after
//     status: any other value runs git status in each populated submodule, whose own
//     configuration's clean filter runs;
//   - with Writes or without, nothing after clone can reach git as --upload-pack, --config,
//     --recurse-submodules, --recursive, --template, --separate-git-dir or --bundle-uri, nor a word
//     of one - holding u or c; nothing after ls-remote as --upload-pack or --exec; nothing after
//     merge as --ff, --strategy, --strategy-option, --autostash, --abort, --quit or --continue, nor
//     a word of one - holding s or X. Each is refused whole, cut short, negated or with =;
//   - no Word is empty or holds a NUL, and none after the subcommand is -C, --git-dir, --work-tree,
//     --exec-path, --namespace or --config-env, alone or with =;
//   - nothing after the subcommand can reach git as --help, -h, help, --man, --web or --info: git
//     turns `<subcommand> --help` into `help <subcommand>`, which starts the viewer the
//     repository's man.* or help.* configuration names;
//   - with Writes or without, nothing after cat-file can reach git as --textconv, nor after tag as
//     --trailer: each runs a program the repository's configuration names under a name of its own
//     (diff.<driver>.textconv, trailer.<key>.cmd), which no pin can stand over;
//   - every Slot and Joined names a Kind;
//   - Deadline is zero, or the verb has Writes, is not Long, and Deadline is from 10 seconds to
//     MaxDeadline;
//   - Transports is empty but for a Writes fetch, clone or ls-remote, and each name in it is a transport's: a letter,
//     then letters, digits, +, - and ., at most 32, lower case, and not ext, which runs the
//     command its address names.
//
// At a slot, the written value (the Kind's render of it) is refused with ErrValue when it is empty,
// holds a NUL, or, at a Slot, starts with -, so no value is read as an option.
//
// Every run, gitrun's own and a Writes verb's among them, takes no transport but Transports names:
// no lazy fetch from a promisor remote, and no remote-object-info line on a cat-file
// --batch-command's stdin, reaches a remote, whatever the repository's configuration says.
type Verb struct {
	Name string
	Args []Arg
	Max  int
	// Objects is a verb that reads objects: it runs only once Ready says so, and takes
	// --no-lazy-fetch on a git that has it, so a partial clone fetches no missing object.
	Objects bool
	// Stdin is a verb handed Input.Stdin; Index one that runs on Input.Index as its index
	// (GIT_INDEX_FILE).
	Stdin, Index bool
	// Writes is a verb that may write the repository or run a hook, which every subcommand off the
	// read list does: it runs with core.hooksPath at Input.Hooks, an empty folder of the caller's,
	// and hook.<event>.enabled=false for every event, so no hook in the repository's .git/hooks, in
	// a folder its own core.hooksPath names, or of the account's runs. On git 2.54 and later, whose
	// configuration may name a hook of its own (hook.<name>.command and hook.<name>.event), which
	// no pin turns off, a Writes verb whose configuration names either key is a *NotReady,
	// HookConfig, and starts nothing; on 2.56 alone, a verb whose hooks are all on events
	// its subcommand's run never fires runs (docs/gitrun.md says which, and the conditions).
	Writes bool
	// stream is gitrun's own verb whose stdout goes to Input's writer as git prints it, under a
	// cap of any size that its reader passes; a caller's Verb never has it.
	stream bool
	// noHook is gitrun's own Writes verb that fires no hook event, run without the hook read.
	noHook bool
	// own is gitrun's own Writes verb of a subcommand no caller's Verb runs (ownWrites), or its
	// own stream read (verbBlobTo); a caller's Verb never has it.
	own bool
	// keep is gitrun's own configuration read whose runs a Git keeps (keeps), and disk one of them
	// a Git made with KeepIn keeps across processes too (onDisk). A caller's Verb never has either,
	// whatever its name: a caller's read is kept only in keptShape's forms.
	keep, disk bool
	// form is what a run of gitrun's own disk read puts on disk of its stdout, where not the whole of
	// it, and false for none (promisorForm); a caller's Verb never has one.
	form func(stdout []byte) ([]byte, bool)
	// literal is gitrun's own verb whose path slots each carry gitrun's fixed pathspec magic,
	// literal among it, so git reads each path as a name alone (verbPatchPaths). A caller's Verb
	// never has it.
	literal bool
	// ident is gitrun's own verb that makes a commit, whose author and committer argv pins to
	// gitrun <gitrun@invalid> (identPins); a caller's Verb never has it.
	ident bool
	// untracked is gitrun's own verb that lists the untracked files (verbUntracked), whose argv
	// pins core.untrackedCache off (untrackedPins); a caller's Verb never has it.
	untracked bool
	// noRepo is gitrun's own verb that runs in a folder made for it, not at a root (RemoteRefsOf,
	// HookKeys, Excluded's match): its run's GIT_CEILING_DIRECTORIES is the parent of that folder, so
	// git looks for a repository there alone, and finds none but the match's own. A caller's Verb
	// never has it.
	noRepo bool
	// quiet is gitrun's own verb whose exit 0 with anything on stderr is a failure, errSpoke, not
	// its output (verbUntracked): git warns there of a folder it could not open and leaves it out.
	// A caller's Verb never has it.
	quiet bool
	// execPath is gitrun's own verb of the one word --exec-path, which is no subcommand
	// (verbExecPath). A caller's Verb never has it.
	execPath bool
	// NoAccount is a verb that reads no configuration of the account's but, with Login, its helper
	// keys (Login): GIT_CONFIG_GLOBAL is the null device. Its home stays the account's, so files a
	// transport reads there (.netrc, a store helper's .git-credentials, ~/.ssh/config) are still read.
	// NoHome, one run with Input.Home, an empty folder, as its home (gitenv.NoHome), takes them away.
	NoAccount, NoHome bool
	// Long is a verb whose deadline is twelve times the Git's, 120 seconds without WithDeadline, as
	// FetchTag's fetch, the ls-remote of RemoteRefs and RemoteRefsOf, and Archive's and BlobTo's
	// streams have.
	Long bool
	// Deadline is a Writes verb's own deadline, for a run the caller knows is slow, such as a clone
	// or a worktree add of a large repository: from 10 seconds to MaxDeadline, and shortened as
	// WithDeadline shortens every run, to Deadline times the Git's deadline over 10 seconds. Zero
	// is the Git's deadline, twelve times it for a Long verb. A run with a Deadline that is ended,
	// at its deadline or by its context, is given a grace of 5 seconds where proc holds one (on
	// Unix): git is sent SIGTERM and has that long to remove its locks, and a clone its half-made
	// folder, before it is killed. Where proc holds none (on Windows, for a run without a terminal)
	// it is killed at once, as every other run is.
	Deadline time.Duration
	// Bare is the caller saying the folder is a bare repository: the run's GIT_DIR is its folder,
	// so git never takes one from a tree's text. Without Bare, a folder holding a bare
	// repository's files is no repository to git (safe.bareRepository=explicit), and no
	// configuration of it is read.
	Bare bool
	// Transports is the transports a Writes verb may reach a remote by, as git names them (file,
	// https, ssh), set as GIT_ALLOW_PROTOCOL, which git puts over every protocol.* key of any
	// configuration; every other run's names none. A fetch, a clone or an ls-remote alone takes it.
	// gitrun pins what the repository could name for the transport: --upload-pack=git-upload-pack
	// after the subcommand, over any remote.<name or url>.uploadpack; credential.helper= (a reset), core.sshCommand=ssh and
	// core.askPass= before the verb's -c pairs, so a caller's own helper or ssh command comes after;
	// GIT_ASKPASS empty and SSH_ASKPASS gitenv.NoProgram, under GIT_TERMINAL_PROMPT=0;
	// GIT_PROXY_COMMAND empty, over core.gitProxy. It cannot pin url.<base>.insteadOf, pushInsteadOf
	// or credential.<url>.*: a Transports verb is for a repository whose config the caller wrote,
	// such as gragas' own cache, never a tree from a pull request.
	Transports []string
	// Login is a Transports verb that logs in as the account: before the run, gitrun reads the
	// account's credential.helper and credential.<url>.helper keys, its global scope alone and its
	// includes not followed, and gives each back, in order and under its own name, as a -c pair
	// after the resets and before the verb's own, so the account's helpers run and the repository's
	// stay reset. With NoAccount these pairs are all the run, and the hook read, take of the
	// account's configuration, and the home stays the account's, so a helper finds its login. A Git
	// made without WithHome, NoHome or Input.Home is ErrSlots. The observer's Ran.Argv shows each
	// pair's key with no user or password, as Programs answers it, and loginShown for its value,
	// which can hold a password; git's own stderr may still name a helper it cannot start.
	Login bool
}

// Arg is one argument of a Verb: a fixed word, or a slot a Value fills.
type Arg struct {
	word string
	slot bool
	kind Kind
	pre  string
}

// Word is the fixed argument s.
func Word(s string) Arg { return Arg{word: s} }

// Slot is an argument that is a value of k, written alone.
func Slot(k Kind) Arg { return Arg{slot: true, kind: k} }

// Joined is an argument that is prefix and a value of k written after it, as -c's
// "core.sshCommand=" and the line, or "^" and an object name.
func Joined(prefix string, k Kind) Arg { return Arg{slot: true, kind: k, pre: prefix} }

// words is a fixed argument for each of ss.
func words(ss ...string) []Arg {
	out := make([]Arg, len(ss))
	for i, s := range ss {
		out[i] = Word(s)
	}
	return out
}

// Input is what a run is handed besides its slots: the bytes on its stdin, for a Stdin verb; its own
// index, for an Index verb; the empty folder it takes as its hooks, for a Writes verb; the empty
// folder it takes as its home, for a NoHome verb, which a Writes verb may also be handed and then
// runs with in place of WithHome's; and
// variables of the caller's, each NAME=value, set after gitrun's own. Index, Hooks and Home are
// values of Path. Run refuses with ErrSlots an Input the verb does not take, a verb not handed one
// it needs, and an Env entry that is not NAME=value, holds a NUL, gives a name twice, or names a
// variable gitrun sets or drops: any name that starts GIT_, HOME, USERPROFILE, HOMEDRIVE, HOMEPATH,
// XDG_CONFIG_HOME, NETRC, LC_ALL or SSH_ASKPASS, in any case.
//
// Stdin is bytes no Kind checks. To cat-file --batch-command they are commands, each line one: a
// caller that writes a line from a text it does not own hands that text's newlines to git as
// commands of their own. The one such command that reaches a remote, remote-object-info, takes no
// transport (Verb).
type Input struct {
	Stdin              []byte
	Index, Hooks, Home Value
	Env                []string
	// Access is what the run is given of its caller's own logins, for a Verb with Transports and no
	// Login that is handed an empty folder as its Home; Run refuses it with ErrSlots for any other.
	Access Access

	// branch is the home's init.defaultBranch, which Run reads before an init and argv passes to
	// it as a -c pair.
	branch string
	// login is the account's helper keys, each a key and its value, which Run reads for a Login
	// verb (homeHelpers) and argv passes after the resets.
	login [][2]string
	// who is the author and committer an ident verb's identPins name: gitrun
	// <gitrun@invalid> for the zero Identity, and CommitTreeAs's checked one otherwise.
	who Identity
	// out is the writer a stream verb's stdout goes to as git prints it, and nil for any other.
	out *streamOut
	// kept is whether a Git made with KeepIn keeps this run across processes as a read of refs
	// (keptShape, or HasFolder's own), and refs is the names it reads, whose files refSet finds.
	kept bool
	refs []string
}

// subcommands is the git commands a Verb may run.
func subcommands() []string {
	return []string{
		"init", "fetch", "clone", "ls-remote", "config", "version", "rev-parse", "rev-list", "merge-base",
		"ls-tree", "ls-files", "cat-file", "for-each-ref", "hash-object", "read-tree", "update-index",
		"write-tree", "commit-tree", "update-ref", "tag", "status", "worktree", "merge", "diff-tree", "blame",
		"merge-tree", "stash", "diff", "archive", "mktag",
	}
}

// transporting is the subcommands a Verb with Transports runs: each reaches a remote.
func transporting() []string { return []string{"fetch", "clone", "ls-remote"} }

// hookRows is the hook events a Writes verb's run can fire, by its subcommand, or for worktree,
// merge and stash by the subcommand and its first word, as githooks(5) and
// Documentation/config/hook.adoc name them at git v2.55.0 and v2.56.0. A row may name an event
// its run fires in some case and not in another (fetch's and merge's pre-auto-gc, which gc.auto=0
// keeps off; status's post-index-change, which --no-optional-locks keeps off), never leave out one
// it fires: TestEachHookRowNamesEveryEventItsRunFires runs each row's verb on the git each system's
// tests run, with a hook on every event, and fails when an event off its row fires. hooksOff runs
// a verb whose configuration names a hook only on an event off its row, on 2.56 alone
// (hookExempt).
func hookRows() map[string][]string {
	const ref, index, checkout = "reference-transaction", "post-index-change", "post-checkout"
	return map[string][]string{
		"init":            {ref},
		"config":          nil,
		"hash-object":     nil,
		"commit-tree":     nil,
		"ls-remote":       nil,
		"update-ref":      {ref},
		"tag":             {ref},
		"read-tree":       {index},
		"update-index":    {index},
		"write-tree":      {index},
		"status":          {index},
		"diff":            {index},
		"stash create":    {index},
		"fetch":           {ref, "pre-auto-gc"},
		"merge --ff-only": {ref, index, "post-merge", "pre-auto-gc"},
		"clone":           {ref, checkout, index},
		"worktree add":    {ref, checkout, index},
		"worktree move":   nil,
		"worktree remove": {index},
	}
}

// hookUnrowed is the subcommands with no row of hookRows, where a Writes verb whose configuration
// names a hook is refused on every git from 2.54: the reads, which a caller's Verb runs without
// Writes; diff-tree and blame, gitrun's closed verbs; merge-tree, archive and mktag, gitrun's own noHook
// verbs, which no hook read precedes; and worktree, merge and stash out of the forms hookRows has.
func hookUnrowed() []string {
	return append(reads(), "diff-tree", "blame", "merge-tree", "archive", "mktag", "worktree", "merge", "stash")
}

// hookRow is v's row of hookRows, and whether it has one: by its subcommand, and for worktree,
// merge and stash by the word after it too. A subcommand or that word at a slot has none.
func hookRow(v Verb) ([]string, bool) {
	i, _ := configPairs(v.Args, len(v.Transports) > 0)
	if i >= len(v.Args) || v.Args[i].slot {
		return nil, false
	}
	sub := v.Args[i].word
	switch sub {
	case "worktree", "merge", "stash":
		if i+1 == len(v.Args) || v.Args[i+1].slot {
			return nil, false
		}
		sub += " " + v.Args[i+1].word
	}
	row, ok := hookRows()[sub]
	return row, ok
}

// reads is the subcommands a caller's Verb runs without Writes: each writes nothing of the
// repository and runs no hook or program, whatever its arguments, but the options writers names,
// which held refuses, and a signature's check, whose program the prefix pins to none.
//   - version prints git's version and build options, and reads no repository.
//   - rev-parse prints names, object ids and paths it works out; no option of it writes.
//   - rev-list prints commits and objects; --output, which writes a file, --show-signature, which
//     checks one, and a --pretty or --format that checks one or that the configuration may define
//     are refused.
//   - merge-base prints the common ancestors of commits; --fork-point reads the reflog, never
//     writes it.
//   - ls-tree prints a tree's entries; no option of it writes.
//   - ls-files prints the index's entries, and under --no-optional-locks, in every run's prefix, it
//     does not write a refreshed index back; -m and --modified, which run the clean filter the
//     repository's attributes name on a file whose time changed, are refused.
//   - cat-file prints objects; --filters, which runs the filters the repository's attributes name,
//     is refused, and --textconv is refused for every verb (repoPrograms).
//   - for-each-ref prints refs as its --format says; no option of it writes, and a --format or
//     --sort that checks a signature is refused.
//
// config is not one. git takes its action anywhere among its arguments, so config -z a.b c --get
// sets a.b, and no check of where its options stand can tell a read from a write; a config without
// Writes runs only as one of gitrun's own closed verbs, word for word.
func reads() []string {
	return []string{"version", "rev-parse", "rev-list", "merge-base", "ls-tree", "ls-files", "cat-file", "for-each-ref"}
}

// writers is the long options of sub, a subcommand on reads, that write a file or run a program,
// which no Verb without Writes carries.
func writers(sub string) []string {
	switch sub {
	case "rev-list":
		return []string{"--output", "--show-signature"}
	case "ls-files":
		return []string{"--modified"}
	case "cat-file":
		return []string{"--filters"}
	}
	return nil
}

// repoPrograms is the long options of sub that run a program the repository's configuration names
// under a name of its own, a textconv driver's or a trailer key's, which no Verb carries, with
// Writes or without: no pin stands over a key whose name the repository picks. init's --template
// is here too: its folder's config, hooks among it, is the new repository's, and git takes the last
// --template, so a caller's would win over the empty one argv gives; so is --no-template, which
// sets it back to none, and init then copies the folder init.templateDir or git's own names.
func repoPrograms(sub string) []string {
	switch sub {
	case "cat-file":
		return []string{"--textconv"}
	case "tag":
		return []string{"--trailer"}
	case "init":
		return []string{"--template", "--no-template"}
	}
	return nil
}

// refusedOptions is the long options of sub that gitrun refuses with Writes or without, whole, cut short,
// negated (--no-) or with =, and the short options it refuses anywhere in a word of one -, since
// one that takes a value takes the rest of its word:
//   - clone's --upload-pack (-u), run for the remote's end in place of gitrun's pin; --config (-c),
//     which sets any key of the new repository; --recurse-submodules and --recursive, which clone
//     and check out each submodule .gitmodules names; --template, whose folder's config and hooks
//     become the new repository's; --separate-git-dir, a git dir no Path slot holds; and
//     --bundle-uri, an address the repository argument is not;
//   - fetch's --recurse-submodules, which fetches into each submodule, whose own configuration
//     hooksOff's read never sees, over the pins of argv, and --recurse-submodules-default;
//   - read-tree's --recurse-submodules, which checks out each submodule, as clone's does;
//   - ls-remote's --upload-pack and --exec, its other name;
//   - merge's --ff, whose --no-ff, after --ff-only, makes a merge commit by a strategy; --strategy
//     (-s), which runs git-merge-<strategy> from a search path; --strategy-option (-X); --autostash,
//     whose stash, applied back, merges content; and --abort, --quit and --continue, which run
//     another step than the fast-forward.
func refusedOptions(sub string) (long []string, short string) {
	switch sub {
	case "clone":
		return []string{"--upload-pack", "--config", "--recurse-submodules", "--recursive", "--template", "--separate-git-dir", "--bundle-uri"}, "uc"
	case "fetch":
		return []string{"--recurse-submodules", "--recurse-submodules-default"}, ""
	case "read-tree":
		return []string{"--recurse-submodules"}, ""
	case "ls-remote":
		return []string{"--upload-pack", "--exec"}, ""
	case "merge":
		return []string{"--ff", "--strategy", "--strategy-option", "--autostash", "--abort", "--quit", "--continue"}, "sX"
	}
	return nil, ""
}

// form is why v, whose subcommand is at i, is in no form a caller's Verb of its subcommand runs
// in, or "" when it is: diff-tree and blame run only as gitrun's own closed verbs, and merge-tree,
// stash, diff, archive and worktree remove only as gitrun's own Writes verbs (ownWrite), so no caller's Verb of them
// runs; a caller's worktree's
// next word is add, move or remove, and it ends in its only --, then a Path slot and at most one
// more argument for add, two Path slots for move, or the Path slot alone for remove, which runs on
// no Input.Index; a merge's next word is --ff-only, so no option
// before it takes it as its value; a clone ends in its only --, the repository and a Path slot; a
// status has no --ignore-submodules but --ignore-submodules=all, gitrun's pin (otherIgnore).
func form(v Verb, i int) string {
	sub, rest := v.Args[i].word, v.Args[i+1:]
	n, path := len(rest), Slot(Path())
	dashes := func(j int) bool { return j >= 0 && slices.Index(rest, Word("--")) == j }
	first := func(w string) bool { return n > 0 && rest[0] == Word(w) }
	// Each form reads rest only past a -- found at an index of it, so no index is out of range.
	add := first("add") && (dashes(n-2) && rest[n-1] == path || dashes(n-3) && rest[n-2] == path)
	move := first("move") && dashes(n-3) && rest[n-2] == path && rest[n-1] == path
	remove := first("remove") && n == 3 && dashes(1) && rest[2] == path
	clone := dashes(n-3) && rest[n-1] == path
	switch {
	case ownWrite(v):
	case sub == "merge-tree", sub == "stash", sub == "diff", sub == "archive", sub == "mktag":
		if !ownWrite(v) {
			return sub + " runs only as gitrun's own Writes verb, after the read that refuses a program the repository defines for it"
		}
	case isClosed(v):
	case sub == "diff-tree", sub == "blame":
		return sub + " runs only as one of gitrun's own closed verbs"
	case sub == "worktree" && !add && !move && !remove:
		return "a worktree is add -- <Path> [<commit>], move -- <Path> <Path> or remove -- <Path>"
	case sub == "worktree" && v.Index && remove:
		return "a worktree remove runs status in the tree, which would read Input.Index over the tree's own index"
	case sub == "merge" && !first("--ff-only"):
		return "a merge is --ff-only, its first word"
	case sub == "clone" && !clone:
		return "a clone ends in --, the repository and a Path slot"
	case sub == "status" && slices.ContainsFunc(rest, otherIgnore):
		return "a status's --ignore-submodules is =all, gitrun's pin, alone: any other runs status in each populated submodule, whose own configuration's filter runs"
	}
	return ""
}

// otherIgnore is whether a can reach git as status's --ignore-submodules with another value than
// all, gitrun's pin, which a value given after it would stand over: whole, cut short, negated, with
// no value (which a later version could read as another than all) or at a slot. Only the Word
// --ignore-submodules=all is not, as Status's own Args have it.
func otherIgnore(a Arg) bool {
	if a == Word("--ignore-submodules=all") {
		return false
	}
	return mayBe(a, "--ignore-submodules") || mayBe(a, "--no-ignore-submodules")
}

// shortIn is whether a can reach git as a word of one - holding any of letters: a Word of one -,
// or a slot whose fixed text is one - and more, which a value could go on to complete.
func shortIn(a Arg, letters string) bool {
	t := a.word
	if a.slot {
		t = a.pre
	}
	if letters == "" || t == "" || t[0] != '-' || strings.HasPrefix(t, "--") {
		return false
	}
	return a.slot || strings.ContainsAny(t[1:], letters)
}

// shortWriters is the short options of sub, a subcommand on reads, that run a program, which no
// Verb without Writes carries alone or in a cluster: ls-files -m and -dm alike.
func shortWriters(sub string) string {
	if sub == "ls-files" {
		return "m"
	}
	return ""
}

// verifiers is the format text that has git check a signature (rev-list's %G, for-each-ref's
// %(signature) and %(*signature)); the guard is the gpg programs' pins, this the forms it names.
func verifiers() []string { return []string{"%G", "%(signature", "%(*signature"} }

// spacedVerifiers is %G with the one character git takes between a commit format's % and its letter
// (format_commit_item in its pretty.c). Any other text may hold one, a path with "50% Growth" say, so
// only rev-list's format is held to them.
func spacedVerifiers() []string { return []string{"%+G", "%-G", "% G"} }

// ownFormats is the names of git's own commit formats, none of which checks a signature. git takes
// the shortest name that starts with what it is given, its own first, and a pretty.<name> with one
// of these names is not read, so only a whole one is sure to be git's; git 2.38 matches with case.
func ownFormats() []string {
	return []string{"raw", "medium", "short", "email", "mboxrd", "fuller", "full", "oneline", "reference"}
}

// helpers is the long option that starts git's help after a subcommand, and git help's own, which
// no Verb carries; helps adds -h and help.
func helpers() []string { return []string{"--help", "--man", "--web", "--info"} }

// closed is the Args of gitrun's own verbs that run without Writes though their subcommand is off
// reads: the config reads, worktree list, and the reads of diff-tree and blame, which no caller's
// Verb runs otherwise (form). A Verb is one only when its Args are one's, argument for argument,
// each slot's kind and fixed text among them.
func closed() [][]Arg {
	return append([][]Arg{
		verbPromisor().Args, verbWho().Args, verbPrograms().Args, verbRemoteURLs().Args, verbWorktrees().Args,
		verbChanged().Args, verbBlame().Args, verbPatch().Args, verbCommitPatch().Args, verbChanges().Args,
		verbNames(NoRenames).Args, verbNames(NewPaths).Args,
		verbHookKeys().Args, verbHooksPaths().Args, verbFormatPretty().Args,
	}, scopeVerbs()...)
}

// ownWrites is the Args of gitrun's own Writes verbs in a form no caller's Verb runs, with Writes or
// without: merge-tree's, which runs a merge driver or a filter of the repository's configuration
// that only MergeTree's read before the run refuses, worktree remove --force's, which only
// RemoveWorktree's read before the run holds to a linked work tree (a caller's remove is never
// forced, form), stash create's, which runs
// a filter of the repository's configuration and git status in a submodule that only Snapshot's
// read before the run refuses, diff's, which runs a filter of the repository's configuration
// that only WorkDiffers' read before the run refuses, and archive's, which runs a smudge filter
// that only Archive's read before the run refuses, and mktag's, which writes a tag object no ref names
// that only MakeTag makes, of an object whose type MakeTag reads before the run.
func ownWrites() [][]Arg {
	return [][]Arg{verbMergeTree().Args, verbRemoveWorktree().Args, verbSnapshot().Args, verbWorkDiffers().Args, verbArchive(1).Args, verbMakeTag().Args}
}

// ownWrite is whether v is one of ownWrites as gitrun makes it: its own mark, which no caller's
// Verb has, Writes, and its Args, argument for argument.
func ownWrite(v Verb) bool {
	return v.own && v.Writes && slices.ContainsFunc(ownWrites(), func(a []Arg) bool { return slices.Equal(v.Args, a) })
}

// isClosed is whether v's Args are those of one of gitrun's closed verbs, PatchPaths' among them
// (pathsForm).
func isClosed(v Verb) bool {
	return slices.ContainsFunc(closed(), func(own []Arg) bool { return slices.Equal(v.Args, own) }) || pathsForm(v)
}

// pathsForm is whether v is PatchPaths' closed verb, which takes one path slot or more, so closed
// cannot list it: v has literal, which no caller's Verb has, and its Args are verbPatchPaths' head
// to its --, then one path slot or more, its include slots all before its exclude slots, argument
// for argument.
func pathsForm(v Verb) bool {
	head := verbPatchPaths(0, 0).Args
	if !v.literal || len(v.Args) <= len(head) || !slices.Equal(v.Args[:len(head)], head) {
		return false
	}
	rest := v.Args[len(head):]
	in := 0
	for in < len(rest) && rest[in] == Joined(includeMagic, treePath()) {
		in++
	}
	return !slices.ContainsFunc(rest[in:], func(a Arg) bool { return a != Joined(excludeMagic, treePath()) })
}

// readOnly is why v, whose subcommand is at i, can write the repository or run a hook, or "" when it
// can do neither. Every subcommand off reads is taken to write, so one gitrun's list gains is held to
// Writes until it is shown to read.
func readOnly(v Verb, i int) string {
	sub := v.Args[i].word
	switch {
	case isClosed(v):
		return ""
	case sub == "config":
		return "config takes its action anywhere among its arguments, so it runs only with Writes"
	case !slices.Contains(reads(), sub):
		return fmt.Sprintf("%q can write the repository or run a hook, so it runs only with Writes", sub)
	}
	for j, a := range v.Args[i+1:] {
		if why := argWrites(sub, v.Args[i+j], a); why != "" {
			return why
		}
	}
	return ""
}

// argWrites is why a, an argument after sub, one of reads, writes a file or runs a program, or ""
// when it does neither; prev is the argument before a.
func argWrites(sub string, prev, a Arg) string {
	for _, opt := range writers(sub) {
		if mayBe(a, opt) {
			return fmt.Sprintf("%s %s writes a file or runs a program, so it runs only with Writes", sub, opt)
		}
	}
	for _, c := range shortWriters(sub) {
		if mayBeShort(a, c) {
			return fmt.Sprintf("%s -%c runs a program, so it runs only with Writes", sub, c)
		}
	}
	if t := a.word + a.pre; verifies(sub, prev, t, !a.slot) {
		return fmt.Sprintf("%q checks a signature, or names a format the configuration may define, so it runs only with Writes", clip(t))
	}
	return ""
}

// verifies is whether t, an argument after sub with prev before it, has git check a signature, or
// names a commit format the configuration may define. whole is whether t is all git gets, not a
// slot's fixed text, whose format's name is known only once the slot is filled.
func verifies(sub string, prev Arg, t string, whole bool) bool {
	if hasAtom(t, verifiers()) {
		return true
	}
	name, val, joined := strings.Cut(t, "=")
	opt := Word(name)
	switch {
	case sub == "rev-list" && joined && (mayBe(opt, "--pretty") || mayBe(opt, "--format")):
		return hasAtom(val, spacedVerifiers()) || whole && configured(val)
	case sub == "for-each-ref" && joined && mayBe(opt, "--sort"):
		return signatureSort(val)
	case sub == "for-each-ref":
		return mayBe(prev, "--sort") && !strings.Contains(prev.word+prev.pre, "=") && signatureSort(t)
	}
	return false
}

// hasAtom is whether t holds one of atoms.
func hasAtom(t string, atoms []string) bool {
	return slices.ContainsFunc(atoms, func(atom string) bool { return strings.Contains(t, atom) })
}

// configured is whether git looks format, the value of --pretty or --format, up among the names the
// configuration may define: it is not empty, no format text by git's own rule, and not one of
// ownFormats.
func configured(format string) bool {
	text := format == "" || strings.HasPrefix(format, "format:") || strings.HasPrefix(format, "tformat:") || strings.Contains(format, "%")
	return !text && !slices.Contains(ownFormats(), format)
}

// signatureSort is whether by, a value of for-each-ref's --sort, sorts by a signature's check: the
// atom signature, whatever follows it, after git's own -, version: or v:, and *.
func signatureSort(by string) bool {
	for _, p := range []string{"-", "version:", "v:", "*"} {
		by = strings.TrimPrefix(by, p)
	}
	return strings.HasPrefix(by, "signature")
}

// mayBeShort is whether a can reach git as a cluster of short options that holds c: a Word of one
// -, then letters among which c is, or a Joined whose fixed text is one - and letters, which a
// value could go on to c. A Slot with no fixed text cannot: its value never starts with -.
func mayBeShort(a Arg, c rune) bool {
	t := a.word
	if a.slot {
		t = a.pre
	}
	if len(t) < 1 || t[0] != '-' || strings.HasPrefix(t, "--") || strings.Contains(t, "=") {
		return false
	}
	return a.slot || strings.ContainsRune(t[1:], c)
}

// helps is whether a can reach git as one of helpers, whole or cut short, or is the Word -h or
// help. A Joined whose fixed text is - could be -h too, and mayBe finds it, since it could also be
// --help.
func helps(a Arg) bool {
	if !a.slot && (a.word == "-h" || a.word == "help") {
		return true
	}
	return slices.ContainsFunc(helpers(), func(opt string) bool { return mayBe(a, opt) })
}

// mayBe is whether a can reach git as opt, whole or cut short, as git's options may be, alone or
// with =: a Word whose name, its text before any =, is more than -- and starts opt, or a slot whose
// fixed text a value could complete to one. A Slot with no fixed text cannot: its value never starts
// with -.
func mayBe(a Arg, opt string) bool {
	t := a.word
	if a.slot {
		t = a.pre
	}
	name, _, eq := strings.Cut(t, "=")
	if a.slot && !eq {
		return t != "" && strings.HasPrefix(opt, t)
	}
	return len(name) > 2 && strings.HasPrefix(opt, name)
}

// callerKeys is the configuration a Verb's -c may set, lower case: who commits, whether a commit or
// a tag is signed (its program is pinned to none), and the checks a write or a fetch does; not
// gc.auto or maintenance.auto, which gitrun pins off, since auto maintenance runs the programs the
// repository's gc.recentObjectsHook names. None names a program, a file to read, or another key. Every other key is refused,
// gitrun's pins and include.path and includeIf.<condition>.path among them.
func callerKeys() []string {
	return []string{
		"user.name", "user.email", "commit.gpgsign", "tag.gpgsign", "tag.forcesignannotated",
		"transfer.fsckobjects", "fetch.fsckobjects",
	}
}

// transportKeys is what a Verb with Transports may set besides callerKeys, lower case: the program
// and the settings of the transport it takes, each a value of the caller's own in place of the
// repository's.
func transportKeys() []string {
	return []string{
		"core.sshcommand", "ssh.variant", "credential.helper", "http.sslverify", "http.sslcainfo", "http.proxy",
		"http.followredirects", "http.extraheader", "http.cookiefile", "http.lowspeedlimit", "http.lowspeedtime",
	}
}

// transportName is whether s is a name Transports may hold: a letter, then letters, digits, +, -
// and ., as a URL's scheme is, at most 32, lower case, and not ext, which runs the command its
// address names.
func transportName(s string) bool {
	if s == "" || len(s) > 32 || s[0] < 'a' || s[0] > 'z' || s == "ext" {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '+' && r != '-' && r != '.'
	})
}

// movers is the options that name another repository, git folder, work tree, program folder,
// namespace or configuration, which no Verb carries.
func movers() []string {
	return []string{"-C", "--git-dir", "--work-tree", "--exec-path", "--namespace", "--config-env"}
}

// pinnedEnv is the variables gitrun sets or drops, upper case, besides every GIT_ name.
func pinnedEnv() []string {
	return []string{"HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "XDG_CONFIG_HOME", "NETRC", "LC_ALL", "SSH_ASKPASS"}
}

// held is nil for a Verb Run may run.
func held(v Verb) error {
	refuse := func(why string) error { return fmt.Errorf("%w: %q: %s", errUnknownVerb, clip(v.Name), why) }
	if !verbName(v.Name) {
		return refuse("the name is not 1 to 64 bytes of a-z, 0-9 and -")
	}
	limit := maxListing + blobHeader
	if v.own && v.stream {
		limit = maxStream
	}
	if v.Max < 1 || v.Max > limit {
		return refuse(fmt.Sprintf("the cap %d is outside 1 to %d", v.Max, limit))
	}
	if why := deadlineHeld(v); why != "" {
		return refuse(why)
	}
	if why := transportsHeld(v); why != "" {
		return refuse(why)
	}
	i, why := configPairs(v.Args, len(v.Transports) > 0)
	if why != "" {
		return refuse(why)
	}
	if i == len(v.Args) {
		return refuse("there is no subcommand")
	}
	if v.execPath && slices.Equal(v.Args, words("--exec-path")) {
		return nil
	}
	if sub := v.Args[i]; sub.slot || !slices.Contains(subcommands(), sub.word) {
		return refuse(fmt.Sprintf("%q is not a subcommand gitrun runs, or not the first argument after -c", clip(sub.word)))
	}
	if len(v.Transports) > 0 && !slices.Contains(transporting(), v.Args[i].word) {
		return refuse("Transports is for fetch, clone and ls-remote alone")
	}
	if why = form(v, i); why != "" {
		return refuse(why)
	}
	if why = readOnly(v, i); !v.Writes && why != "" {
		return refuse(why)
	}
	for _, a := range v.Args[i+1:] {
		if why := argHeld(v.Args[i].word, a); why != "" {
			return refuse(why)
		}
	}
	return nil
}

// MaxDeadline is the longest Deadline a Verb may have: a clone of a large repository's time.
const MaxDeadline = 15 * time.Minute

// deadlineHeld is why v's Deadline breaks Verb's rules, or "" when it does not.
func deadlineHeld(v Verb) string {
	switch {
	case v.Deadline == 0:
		return ""
	case !v.Writes:
		return "a Deadline is a Writes verb's alone"
	case v.Long:
		return "a Long verb takes no Deadline"
	case v.Deadline < deadline || v.Deadline > MaxDeadline:
		return fmt.Sprintf("the Deadline %s is outside %s to %s", v.Deadline, deadline, MaxDeadline)
	}
	return ""
}

// transportsHeld is why v's Transports break Verb's rules, or "" when they do not.
func transportsHeld(v Verb) string {
	if len(v.Transports) > 0 && !v.Writes {
		return "Transports is for a Writes verb alone"
	}
	if v.Login && len(v.Transports) == 0 {
		return "Login is for a Transports verb alone"
	}
	for _, name := range v.Transports {
		if !transportName(name) {
			return fmt.Sprintf("%q is not a transport gitrun lets a verb take", clip(name))
		}
	}
	return ""
}

// argHeld is why a, an argument after sub, breaks Verb's rules, or "" when it does not.
func argHeld(sub string, a Arg) string {
	switch {
	case a.slot && a.kind == (Kind{}):
		return "a slot names no kind"
	case a.slot && strings.IndexByte(a.pre, 0) >= 0:
		return "a slot's fixed text holds a NUL"
	case a.slot:
	case a.word == "" || strings.IndexByte(a.word, 0) >= 0:
		return "a word is empty or holds a NUL"
	case moves(a.word):
		return fmt.Sprintf("%q names another repository, folder or configuration", clip(a.word))
	}
	if helps(a) {
		return fmt.Sprintf("%q could start git's help, which runs the viewer the repository's configuration names", clip(a.word+a.pre))
	}
	for _, opt := range repoPrograms(sub) {
		if mayBe(a, opt) {
			return fmt.Sprintf("%s %s runs a program the repository's configuration names, with Writes or without", sub, opt)
		}
	}
	long, short := refusedOptions(sub)
	for _, opt := range long {
		if mayBe(a, opt) || mayBe(a, "--no-"+opt[2:]) {
			return fmt.Sprintf("%s %s is refused, with Writes or without", sub, opt)
		}
	}
	if shortIn(a, short) {
		return fmt.Sprintf("%q could be %s's -%s, refused with Writes or without", clip(a.word+a.pre), sub, short)
	}
	return ""
}

// configPairs is where git's subcommand is in args, after the pairs of -c and key=value before it,
// or why those pairs break Verb's rules. transports is whether the verb has Transports, whose keys
// it may also set.
func configPairs(args []Arg, transports bool) (int, string) {
	i := 0
	for i < len(args) && !args[i].slot && args[i].word == "-c" {
		if i+1 == len(args) {
			return i, "-c is the last argument"
		}
		key, ok := configKey(args[i+1])
		if !ok {
			return i, "a -c is not followed by key=value"
		}
		low := strings.ToLower(key)
		if !slices.Contains(callerKeys(), low) && (!transports || !slices.Contains(transportKeys(), low)) {
			return i, fmt.Sprintf("-c sets %q, which is not a key a Verb sets", key)
		}
		i += 2
	}
	return i, ""
}

// verbName is whether s is a name a Verb may have.
func verbName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' })
}

// configKey is the key a's key=value sets, when a is one: a Word of key=value, or a Joined of
// "key=" alone. A key starts with a letter, holds a dot, and no control character or space.
func configKey(a Arg) (string, bool) {
	var key string
	switch {
	case a.slot && a.kind != (Kind{}) && strings.HasSuffix(a.pre, "="):
		key = strings.TrimSuffix(a.pre, "=")
	case !a.slot:
		k, _, ok := strings.Cut(a.word, "=")
		if !ok || strings.IndexByte(a.word, 0) >= 0 {
			return "", false
		}
		key = k
	default:
		return "", false
	}
	if key == "" || !unicode.IsLetter(rune(key[0])) || !strings.Contains(key, ".") || strings.Contains(key, "=") ||
		strings.ContainsFunc(key, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
		return "", false
	}
	return key, true
}

// moves is whether w is one of movers, alone or with =.
func moves(w string) bool {
	name, _, _ := strings.Cut(w, "=")
	return slices.Contains(movers(), name)
}

// fits is nil when in fits v: every Input value given is a Path, bytes only for a Stdin verb, an
// index exactly for an Index verb, a hooks folder exactly for a Writes verb, a home for a NoHome
// verb and for no verb that neither has NoHome nor writes, an Access fitsAccess takes, and an Env
// Input takes.
func fits(v Verb, in Input) error {
	refuse := func(why string) error { return fmt.Errorf("%w: %q: %s", errSlots, v.Name, why) }
	for _, p := range []Value{in.Index, in.Hooks, in.Home} {
		if p != (Value{}) && !p.ok(Path()) {
			return refuse("Index, Hooks and Home are values of Path")
		}
	}
	index, hooks, home := in.Index != (Value{}), in.Hooks != (Value{}), in.Home != (Value{})
	switch {
	case (in.out != nil) != v.stream:
		return refuse("a writer exactly for a verb that streams")
	case in.Stdin != nil && !v.Stdin:
		return refuse("stdin for a verb that reads none")
	case v.Index != index:
		return refuse("an index exactly for a verb that runs on one")
	case v.Writes != hooks:
		return refuse("a hooks folder exactly for a verb that writes")
	case v.NoHome && !home:
		return refuse("no home for a verb with NoHome")
	case home && !v.NoHome && !v.Writes:
		return refuse("a home for a verb that neither has NoHome nor writes")
	case v.Login && (v.NoHome || home):
		return refuse("Login logs in as the account, which NoHome and a home of the run's take away")
	}
	if why := fitsAccess(v, in); why != "" {
		return refuse(why)
	}
	return checkEnv(v.Name, in.Env)
}

// checkEnv is nil for an Input.Env Input takes.
func checkEnv(name string, env []string) error {
	seen := make(map[string]bool, len(env))
	for _, kv := range env {
		n, _, ok := strings.Cut(kv, "=")
		up := strings.ToUpper(n)
		switch {
		case !ok || !envName(n) || strings.IndexByte(kv, 0) >= 0:
			return fmt.Errorf("%w: %q: an Env entry is not NAME=value", errSlots, name)
		case strings.HasPrefix(up, "GIT_") || slices.Contains(pinnedEnv(), up):
			return fmt.Errorf("%w: %q: Env names %s, which gitrun sets or drops", errSlots, name, n)
		case seen[up]:
			return fmt.Errorf("%w: %q: Env names %s twice", errSlots, name, n)
		}
		seen[up] = true
	}
	return nil
}

// envName is whether s is a variable's name: a letter or _, then letters, digits and _.
func envName(s string) bool {
	if s == "" || s[0] >= '0' && s[0] <= '9' {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_'
	})
}

// fill is v's args with each slot filled, in order, by vals, each checked again by its slot's kind.
func fill(v Verb, vals []Value) ([]string, error) {
	out := make([]string, 0, len(v.Args))
	sub, prev := "", Arg{}
	if i, _ := configPairs(v.Args, len(v.Transports) > 0); i < len(v.Args) {
		sub = v.Args[i].word
	}
	next := 0
	for _, a := range v.Args {
		if len(out) > 0 {
			prev = Word(out[len(out)-1])
		}
		if !a.slot {
			out = append(out, a.word)
			continue
		}
		if next == len(vals) || !vals[next].ok(a.kind) {
			return nil, fmt.Errorf("%w: %q: value %d is missing or not of its slot's kind", errSlots, v.Name, next+1)
		}
		w := vals[next].written()
		if w == "" || strings.IndexByte(w, 0) >= 0 || a.pre == "" && strings.HasPrefix(w, "-") || !v.Writes && verifies(sub, prev, a.pre+w, true) {
			return nil, fmt.Errorf("%w: %q: value %d is written as %q, which its slot does not take", errValue, v.Name, next+1, clip(w))
		}
		out = append(out, a.pre+w)
		next++
	}
	if next != len(vals) {
		return nil, fmt.Errorf("%w: %q: %d values for %d slots", errSlots, v.Name, len(vals), next)
	}
	return out, nil
}
