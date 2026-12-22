package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-proc/proc"
)

// Run runs v in dir, an absolute, clean path of this system, with each slot of v filled, in order,
// by vals, and in handed to it, and answers what git printed on stdout.
//
// Before anything starts it refuses a Verb that breaks a rule Verb names (ErrUnknownVerb), a dir
// that is no Path (ErrBadPath), an Input the verb does not take or values that do not fit its slots
// (ErrSlots), and a value its slot does not take (ErrValue); a WithCheck error is answered as the
// check gave it. An Objects verb runs only once Ready is nil in dir, and answers Ready's error
// otherwise. A verb whose Transports names file runs only on a git with the fix for a local fetch
// or clone, read by its version first, and is a *NotReady, FileTransport, on any other, having run
// nothing else. A Writes verb on git 2.54 or later whose configuration, read as its run reads it,
// names any hook.<name>.command or hook.<name>.event is a *NotReady, HookConfig, and starts
// nothing: that git runs such a hook beside the hooks folder, and no -c takes a command back. On
// 2.56, a verb whose hooks are all on events its subcommand's run never fires runs
// (docs/gitrun.md says which, and the conditions). A
// verb that writes an index (update-index, read-tree, write-tree, merge, worktree add) whose
// repository's own configuration (local or worktree scope), read after the hook read as its run
// reads it, defines a clean, smudge or process filter is a *NotReady, FilterConfig, and starts
// nothing: git reads a racily clean entry's file again through its filter when it writes an
// index, and no setting turns that off. worktree add is one too where that configuration holds an
// include.path or includeIf.<condition>.path: its checkout reads the configuration under the new
// work tree's git dir and branch, which the read's conditions are not judged for. A caller's
// worktree remove, whose clean check runs status in the tree, has the same read at dir and once
// more started in the tree it names, when that is a folder, so the tree's own configuration, its
// config.worktree among it, is read as that status reads it. What is written
// between a read and the verb is not held. An
// init whose git dir is already there, and no empty folder, is a *NotReady, InitGitDir, and one whose words name
// its folder in a way gitrun does not read is ErrUnknownVerb, both before anything starts
// (initReady); under WithHome, Run reads the home's init.defaultBranch before an init, and one that
// is no Rev is ErrBadRev.
//
// The run is git at the checked path, with a Transports verb's resets (argv says them), v's -c
// pairs, then the prefix (--no-replace-objects, core.commitGraph=false, --no-optional-locks,
// core.fsmonitor=false, advice.graftFileDeprecated=false, protocol.allow=never,
// safe.bareRepository=explicit, gc.auto=0, maintenance.auto=false, and the editor, signature and
// alternate-refs programs gitenv.NoProgram), --no-lazy-fetch first for an
// Objects verb on git 2.44 or later, and, for a Writes verb, core.hooksPath at Input.Hooks and
// every hook event off, before the rest of v, with --upload-pack=git-upload-pack after a Transports
// verb's fetch and --template= after init. Its environment is gitenv.Env of the system's part alone
// (proc.SystemEnv), with GIT_GRAFT_FILE the null device, LC_ALL=C, GIT_ALLOW_PROTOCOL v.Transports
// or none, GIT_NO_LAZY_FETCH=1, GIT_EDITOR and GIT_SEQUENCE_EDITOR gitenv.NoProgram, a Transports
// verb's prompt and proxy pins and its Access's socket, the home, the index, a Bare verb's GIT_DIR
// (dir), and Input.Env; init reads no home configuration, and takes the home's init.defaultBranch
// as a -c pair.
// It runs in a process tree of its own, killed whole at its end.
//
// A run that ends at its deadline is ErrDeadline, one that prints past v.Max on stdout or past 4 KiB
// on stderr ErrPastCap, one whose output a process outside its tree still held ErrEscaped, and one
// that exits with a code other than 0 an *Exited. A cancelled ctx is ctx's error.
func (g *Git) Run(ctx context.Context, dir string, v Verb, in Input, vals ...Value) ([]byte, error) {
	if err := held(v); err != nil {
		return nil, err
	}
	if err := checkPath(dir); err != nil {
		return nil, fmt.Errorf("the folder: %w", err)
	}
	if err := fits(v, in); err != nil {
		return nil, err
	}
	if err := homeEmpty(v, in); err != nil {
		return nil, err
	}
	if v.Login && g.home == nil {
		return nil, fmt.Errorf("%w: %q: Login logs in as the account, and a Git made without WithHome has none", errSlots, v.Name)
	}
	rest, err := fill(v, vals)
	if err != nil {
		return nil, err
	}
	i, _ := configPairs(v.Args, len(v.Transports) > 0)
	if g.disk != nil && !in.kept && i == 0 && len(in.Env) == 0 && in.Index == (Value{}) && in.Hooks == (Value{}) && in.Home == (Value{}) {
		in.refs, in.kept = keptShape(v, rest)
	}
	if rest[i] == "init" {
		if err := initReady(v, dir, rest[i+1:]); err != nil {
			return nil, err
		}
	}
	path, err := g.program(ctx)
	if err != nil {
		return nil, err
	}
	if err := g.fileReady(ctx, path, dir, v); err != nil {
		return nil, err
	}
	if rest[i] == "init" && g.home != nil && !v.NoAccount && !v.NoHome && in.Home == (Value{}) {
		if in.branch, err = g.homeBranch(ctx, path, dir); err != nil {
			return nil, err
		}
	}
	if v.Login {
		if in.login, err = g.homeHelpers(ctx, path, dir, v); err != nil {
			return nil, err
		}
	}
	noLazy, err := g.noLazyFetch(ctx, path, dir, v)
	if err != nil {
		return nil, err
	}
	return g.start(ctx, path, dir, v, in, argv(v, in, rest, noLazy))
}

// noLazyFetch says whether a run of v at dir takes --no-lazy-fetch: v reads objects and ready finds
// the git at path in bandNoLazy. A verb that reads objects runs only once ready allows it; one that
// reads none asks ready nothing.
func (g *Git) noLazyFetch(ctx context.Context, path, dir string, v Verb) (bool, error) {
	if !v.Objects {
		return false, nil
	}
	b, err := g.ready(ctx, path, dir, v.Bare)
	if err != nil {
		return false, err
	}
	return b == bandNoLazy, nil
}

// own runs one of gitrun's own verbs, which take no value, no input and read no object, at path,
// held to Verb's rules as a caller's verb is.
func (g *Git) own(ctx context.Context, path, dir string, v Verb) ([]byte, error) {
	if err := held(v); err != nil {
		return nil, err
	}
	rest, err := fill(v, nil)
	if err != nil {
		return nil, err
	}
	return g.start(ctx, path, dir, v, Input{}, argv(v, Input{}, rest, false))
}

// argv is every argument of a run of v after git's path: a Transports verb's resets, then v's -c
// pairs, then the prefix, after them so that no pair sets a key the
// prefix pins (git takes the last value a -c gives a key), then a Writes verb's hooks pins, then
// init.defaultBranch for an init handed the home's (homeBranch), an ident verb's identPins, an
// untracked verb's untrackedPins, or a caller's worktree remove's removePins, after the verb's own pairs so that they stand over them, then the subcommand,
// --upload-pack=git-upload-pack for a Transports verb, --template= for init and clone,
// --no-autostash for merge or --ignore-submodules=all for status, and the rest of rest, v's filled
// arguments.
//
// An empty --template= copies no template into the repository init or clone makes, over
// GIT_TEMPLATE_DIR, init.templateDir and git's own folder: a template's config is the new
// repository's, and hooksOff reads before init, so a hook it names would run on git 2.54 and later.
// --no-autostash stands over merge.autoStash: a stash applied back after a fast-forward merges
// content, which runs the merge driver the repository's attributes name. --ignore-submodules=all
// stands over submodule.<name>.ignore and diff.ignoreSubmodules, and form refuses a caller's status
// any other value after it: else status runs git status in each populated submodule, which reads
// the submodule's own configuration and attributes, which no read before the verb sees, and runs
// the clean filter they name on a stat-dirty file there.
//
// A Writes verb's hooks pins are core.hooksPath at Input.Hooks and hook.<event>.enabled=false
// for each of hookEvents, which git 2.55 and later read as an event's switch, a second guard
// behind hooksOff's read: an event whose name a configuration also gives a hook of its own is no
// event's switch to git, and an older git ignores the key it does not know. They go on with
// submodule.recurse=false and fetch.recurseSubmodules=false, and fetch takes --no-recurse-submodules
// after it over its on-demand default: a git run in a submodule reads that submodule's own
// configuration, which hooksOff's read never sees, so a hook it names would run there.
//
// The resets come first so that a caller's own credential.helper or core.sshCommand follows them:
// credential.helper= empties git's list of helpers, core.sshCommand=ssh and core.askPass= stand over
// the repository's, and an Access's ssh line or Helper follows them. --upload-pack is fetch's own option
// because a -c of remote.<name>.uploadpack would not win: git takes the first uploadpack it is
// given, the repository's.
func argv(v Verb, in Input, rest []string, noLazy bool) []string {
	var hooks, resets, after []string
	if v.Writes {
		hooks = []string{"-c", "core.hooksPath=" + in.Hooks.text}
		for _, e := range hookEvents() {
			hooks = append(hooks, "-c", "hook."+e+".enabled=false")
		}
		hooks = append(hooks, "-c", "submodule.recurse=false", "-c", "fetch.recurseSubmodules=false")
	}
	if len(v.Transports) > 0 {
		resets = append(transportResets(), in.Access.resets()...)
		if in.Access.Helper != nil {
			resets = resets[2:]
		}
		after = []string{"--upload-pack=git-upload-pack"}
	}
	var login []string
	if v.Login {
		login = loginPairs(in)
		login = append([]string{"-c", "gitrun.break=1"}, login...)
	}
	i, _ := configPairs(v.Args, len(v.Transports) > 0)
	var branch []string
	if v.ident {
		branch = identPins(in.who)
	}
	if v.untracked {
		branch = untrackedPins()
	}
	if removesWorktree(v) {
		branch = removePins()
	}
	switch rest[i] {
	case "init":
		after = []string{"--template="}
		if in.branch != "" {
			branch = []string{"-c", "init.defaultBranch=" + in.branch}
		}
	case "fetch":
		after = append(after, "--no-recurse-submodules")
	case "clone":
		after = append(after, "--template=")
	case "merge":
		after = []string{"--no-autostash"}
	case "status":
		after = []string{"--ignore-submodules=all"}
	}
	return slices.Concat(resets, login, rest[:i], prefix(noLazy), hooks, branch, rest[i:i+1], after, rest[i+1:])
}

// identPins is the -c pairs that make who, or gitrun <gitrun@invalid> for the zero Identity, the
// author and committer of a commit gitrun's own ident verb makes (argv): git takes author.* and
// committer.* over user.*, so the verb's own user.name and user.email pairs alone would yield to a
// repository's author.email. No GIT_AUTHOR_ or GIT_COMMITTER_ variable, which would win over both,
// reaches git (env). A who other than the zero one is CommitTreeAs's, checked by checkWho: a -c
// value is taken whole, to the end of its argument.
func identPins(who Identity) []string {
	if who == (Identity{}) {
		who = Identity{Name: "gitrun", Email: "gitrun@invalid"}
	}
	var p []string
	for _, role := range []string{"author", "committer"} {
		p = append(p, "-c", role+".name="+who.Name, "-c", role+".email="+who.Email)
	}
	return p
}

// untrackedPins is the -c pair that holds the untracked cache off in gitrun's own untracked verb
// (argv): git takes the last value a -c gives, so it stands over the repository's
// core.untrackedCache, and git answers from the folders it reads, never from a cache the
// repository wrote into its index. The prefix's core.fsmonitor=false already holds the monitor off.
func untrackedPins() []string { return []string{"-c", "core.untrackedCache=false"} }

// removePins is the -c pairs a caller's worktree remove runs with (argv), so that git's clean check
// lists a tree's untracked files: the status it runs in the tree passes no --untracked-files, so
// a status.showUntrackedFiles=no in the repository's, the tree's config.worktree or the account's
// configuration would list none, and git would remove the tree and the files with it; and the
// untracked cache is off, as untrackedPins holds it, so that status reads each folder, and never
// answers a folder whose stat data has not moved from a list the index holds, which would leave
// out a file added since. The pairs reach that status through GIT_CONFIG_PARAMETERS, the command
// scope, over every file.
func removePins() []string {
	return []string{"-c", "status.showUntrackedFiles=normal", "-c", "core.untrackedCache=false"}
}

// transportResets is the -c pairs a Transports verb's run starts with (argv).
func transportResets() []string {
	return []string{"-c", "credential.helper=", "-c", "core.sshCommand=ssh", "-c", "core.askPass="}
}

// hookEvents is every hook event githooks(5) names for git 2.56.
func hookEvents() []string {
	return []string{
		"applypatch-msg", "pre-applypatch", "post-applypatch", "pre-commit", "pre-merge-commit",
		"prepare-commit-msg", "commit-msg", "post-commit", "pre-rebase", "post-checkout", "post-merge",
		"pre-push", "pre-receive", "update", "proc-receive", "post-receive", "post-update",
		"reference-transaction", "push-to-checkout", "pre-auto-gc", "post-rewrite", "sendemail-validate",
		"fsmonitor-watchman", "p4-changelist", "p4-prepare-changelist", "p4-post-changelist",
		"p4-pre-submit", "post-index-change",
	}
}

// start is the one place git is started: through proc.Run, with args (argv's), the environment,
// the verb's cap and the deadline, once a Writes verb's git is shown to run no hook a configuration
// names (hooksOff), but for gitrun's own noHook verb. The observer sees every run handed to proc.Run.
func (g *Git) start(ctx context.Context, path, dir string, v Verb, in Input, args []string) ([]byte, error) {
	if v.Writes && !v.noHook {
		if err := g.hooksOff(ctx, path, dir, v, in); err != nil {
			return nil, err
		}
		if writesIndex(v) || removesWorktree(v) {
			if _, err := g.filtersOff(ctx, path, dir, v, in, false); err != nil {
				return nil, err
			}
		}
		if removesWorktree(v) {
			ignore, err := g.treeFiltersOff(ctx, path, args[len(args)-1], v, in)
			if err != nil {
				return nil, err
			}
			if err := g.treeBits(ctx, path, args[len(args)-1], v, in, ignore); err != nil {
				return nil, err
			}
		}
	}
	wait := g.wait
	switch {
	case v.Deadline > 0:
		wait = scaled(v.Deadline, g.wait)
	case v.Long:
		wait *= 12
	}
	env, err := g.env(v, in, dir)
	if err != nil {
		return nil, err
	}
	c := proc.Cmd{Path: path, Args: args, Dir: dir, Env: env, Timeout: wait, MaxOutput: v.Max, Drain: drain}
	if v.Deadline > 0 {
		c = graced(c)
	}
	if v.stream {
		c.Stdout = in.out
	}
	if v.Stdin {
		c.Stdin = bytes.NewReader(in.Stdin)
	}
	var res proc.Result
	ran := true
	if keeps(v) || g.onDisk(v, in) {
		res, ran, err = g.runConfig(ctx, c, v, in)
	} else {
		res, err = proc.Run(ctx, c)
	}
	if ran {
		g.observe(Ran{Verb: v.Name, Argv: append([]string{path}, shownArgs(in, args)...), Env: env, Dir: dir, Code: res.Code})
	}
	out, err := result(ctx, wait, res, err)
	if err == nil && v.quiet && len(res.Stderr) > 0 {
		line, _, _ := bytes.Cut(bytes.TrimSpace(res.Stderr), []byte("\n"))
		return nil, fmt.Errorf("%w: %q", errSpoke, line)
	}
	return out, err
}

// stopGrace is how long a Deadline verb's git has, between SIGTERM and the kill, to remove its locks.
const stopGrace = 5 * time.Second

// scaled is a Deadline d shortened as WithDeadline shortens every run: d times wait over 10 seconds,
// counted in milliseconds so that MaxDeadline times a deadline stays inside a time.Duration.
func scaled(d, wait time.Duration) time.Duration {
	return d / time.Millisecond * wait / (deadline / time.Millisecond)
}

// graced is c with stopGrace where proc holds a grace for it, and c as it is where proc refuses one
// that it would run without (Windows, for a run without a terminal).
func graced(c proc.Cmd) proc.Cmd {
	g := c
	g.Grace = stopGrace
	if _, err := proc.Holds(g); errors.Is(err, proc.ErrNotHeld) {
		if _, plain := proc.Holds(c); plain == nil {
			return c
		}
	}
	return g
}

// prefix is what every run puts before its verb, after the verb's own -c pairs:
//   - replace refs never swap one object for another;
//   - the commit-graph file, whose parent lists git trusts over the objects', is never read;
//   - a read takes no optional lock;
//   - the repository's fsmonitor program is not started;
//   - the advice git prints for the graft file, which it opens even empty, is kept off stderr;
//   - no transport is taken by the configuration's leave (protocol.allow=never under the env's
//     GIT_ALLOW_PROTOCOL, which git reads first);
//   - a bare repository is read only where GIT_DIR or --git-dir names it, never one git finds in
//     the folder a run starts in (safe.bareRepository=explicit), so a tree that holds a bare
//     repository's files, a vendored one or a test's, never has its config read;
//   - no write ends in auto maintenance (gc.auto=0, maintenance.auto=false), which would run the
//     programs the repository's gc.recentObjectsHook names: that key takes several values, so no
//     pin stands over them, and no Verb may set either key;
//   - the editor and the signature programs are gitenv.NoProgram, which starts nothing, where an
//     empty name could find a program, so no edit waits on a terminal and no signature is made or
//     checked by a program the configuration names; so is the program rev-list --alternate-refs, or
//     the line on its --stdin, a fetch's negotiation, and the check of what a fetch or clone
//     brought, run through the shell to list an alternate's refs.
//
// --no-lazy-fetch, first for an Objects verb on git 2.44 or later, says again what the env's
// GIT_NO_LAZY_FETCH says for every run.
func prefix(noLazy bool) []string {
	p := []string{
		"--no-replace-objects", "-c", "core.commitGraph=false", "--no-optional-locks",
		"-c", "core.fsmonitor=false", "-c", "advice.graftFileDeprecated=false",
		"-c", "protocol.allow=never", "-c", "safe.bareRepository=explicit",
		"-c", "gc.auto=0", "-c", "maintenance.auto=false",
	}
	for _, key := range nullPrograms() {
		p = append(p, "-c", key+"="+gitenv.NoProgram())
	}
	if noLazy {
		p = append([]string{"--no-lazy-fetch"}, p...)
	}
	return p
}

// nullPrograms is the configuration naming a program that edits, makes or checks a signature, or
// lists an alternate's refs, which every run pins to gitenv.NoProgram. Each takes one value, the
// last given, so the pin stands over the repository's. docs/gitrun.md lists every key of git
// 2.56.0's configuration whose value git runs, and what holds each.
func nullPrograms() []string {
	return []string{
		"core.editor", "sequence.editor", "gpg.program", "gpg.openpgp.program", "gpg.x509.program",
		"gpg.ssh.program", "gpg.ssh.defaultKeyCommand", "core.alternateRefsCommand",
	}
}

// noTransport is a GIT_ALLOW_PROTOCOL that names no transport: no URL's scheme and no remote
// helper's name starts with -.
const noTransport = "-"

// env is a run's whole environment: gitenv.Env over the system's part alone, so nothing of this
// process's reaches git, a hook's GIT_DIR or a GIT_CONFIG_ override among it. GIT_GRAFT_FILE names
// the null device, so a repository's info/grafts never gives a commit other parents. The home is
// WithHome's, or none; a run handed Input.Home, a NoHome verb's or a Writes verb's, has
// gitenv.NoHome of it, and a NoAccount verb or an init that keeps its home reads no global configuration (gitenv.NoGlobalConfig, after Env, as gitenv says):
// a home's includeIf gitdir: holds only once init has its git dir, after the hook read.
//
// GIT_ALLOW_PROTOCOL is Transports, or noTransport, and git puts it over every protocol.* key, so
// no lazy fetch, remote helper, or remote-object-info reaches a remote the verb does not name;
// GIT_NO_LAZY_FETCH holds a lazy fetch off on git 2.44 or later besides. GIT_EDITOR and
// GIT_SEQUENCE_EDITOR, which git reads over core.editor and the caller's EDITOR and VISUAL, are
// gitenv.NoProgram. A Transports verb also has GIT_ASKPASS empty, which git reads over core.askPass
// and SSH_ASKPASS and takes as no program, so with gitenv's GIT_TERMINAL_PROMPT=0 a prompt of git's
// runs nothing. SSH_ASKPASS, which ssh starts to ask where it has a display and no terminal, or
// where SSH_ASKPASS_REQUIRE has it, is gitenv.NoProgram.
// GIT_PROXY_COMMAND is empty, which git reads first and then takes no core.gitProxy (a -c would
// lose).
// A Bare verb's GIT_DIR is dir, the folder the run starts in, and a noRepo verb's
// GIT_CEILING_DIRECTORIES the folder that holds dir.
func (g *Git) env(v Verb, in Input, dir string) ([]string, error) {
	allow := noTransport
	if len(v.Transports) > 0 {
		allow = strings.Join(v.Transports, ":")
	}
	add := []string{
		"GIT_GRAFT_FILE=" + os.DevNull, "LC_ALL=C", "GIT_ALLOW_PROTOCOL=" + allow, "GIT_NO_LAZY_FETCH=1",
		"GIT_EDITOR=" + gitenv.NoProgram(), "GIT_SEQUENCE_EDITOR=" + gitenv.NoProgram(),
	}
	if len(v.Transports) > 0 {
		add = append(add, "GIT_ASKPASS=", "SSH_ASKPASS="+gitenv.NoProgram(), "GIT_PROXY_COMMAND=")
		add = append(add, in.Access.env()...)
	}
	if v.NoHome || in.Home != (Value{}) {
		folder := in.Home.text
		if in.Access.Helper != nil {
			folder = in.Access.Helper.Home
		}
		home, err := gitenv.NoHome(folder)
		if err != nil {
			return nil, fmt.Errorf("%w: the run's home: %w", errBadPath, err)
		}
		add = append(add, home...)
	} else {
		add = append(add, g.home...)
	}
	if v.Index {
		add = append(add, "GIT_INDEX_FILE="+in.Index.text)
	}
	if v.Bare {
		add = append(add, "GIT_DIR="+dir)
	}
	if v.noRepo {
		add = append(add, "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
	}
	env := gitenv.Env(proc.SystemEnv(), append(add, in.Env...)...)
	if (v.NoAccount || isInit(v)) && !v.NoHome && in.Home == (Value{}) {
		env = append(env, gitenv.NoGlobalConfig()...)
	}
	return env, nil
}

// result is what a run that ended with err answers: an ended context, the deadline, output past a
// cap, a process outside the tree that held the output, git's own exit, or its output.
func result(ctx context.Context, wait time.Duration, res proc.Result, err error) ([]byte, error) {
	ended := func(why string) bool { return errors.Is(err, proc.Ended{Why: why}) }
	switch {
	case ended(proc.WhyCancelled) && ctx.Err() != nil:
		return nil, ctx.Err()
	case ended(proc.WhyDeadline):
		return nil, fmt.Errorf("%w (%s)", errDeadline, wait)
	case ended(proc.WhyCap) || len(res.Stderr) > maxStderr:
		return nil, errPastCap
	case ended(proc.WhyEscaped):
		return nil, fmt.Errorf("%w: %w", errEscaped, err)
	}
	// proc gives a program's own exit as Code and no error; a death by a signal not the run's stays
	// an error, answered as it is.
	if err != nil {
		return nil, err
	}
	if res.Code != 0 {
		return nil, &Exited{Code: res.Code, Stderr: res.Stderr, stdout: res.Stdout}
	}
	return res.Stdout, nil
}
