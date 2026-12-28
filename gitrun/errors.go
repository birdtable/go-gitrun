package gitrun

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// The refusals and failures of a run. Each refusal wraps the value its variable was built with, so
// errors.Is matches it by that variable even if a package of the binary stores another value in it.
var (
	// ErrProgram is a path gitrun will not start git at: not absolute, not clean, or holding a
	// control character or an =. New refuses it, and so does a run whose check answers one.
	ErrProgram = errors.New("gitrun: not a path gitrun starts git at")
	// ErrBadRev is a text refused as a revision (Rev) or a tag's name (TagName): one git could read
	// as an option or as more than a name.
	ErrBadRev = errors.New("gitrun: not a revision gitrun runs")
	// ErrBadPath is a text refused as a path of this system (Path): not absolute, not clean, not
	// UTF-8, or holding a control character. A run's folder, WorkIn's and its Input's paths are one.
	ErrBadPath = errors.New("gitrun: not a path gitrun hands git")
	// ErrValue is a text refused by OID, by a caller's kind, or by a slot it is written at, a
	// value New refuses for an Option: a deadline out of its range, or a nil check, a folder
	// WorkIn refuses that is a Path, and an object of another type than BlobTo reads.
	ErrValue = errors.New("gitrun: not a value of its kind")
	// ErrSlots is a run whose values or input do not fit its verb: a value of another kind, one
	// value too many or too few, an Input the verb's flags do not take, or an Input.Env entry Input
	// refuses.
	ErrSlots = errors.New("gitrun: the values or the input do not fit the verb")
	// ErrUnknownVerb is a Verb gitrun does not run: one that breaks a rule Verb names.
	ErrUnknownVerb = errors.New("gitrun: a verb gitrun does not run")
	// ErrPastCap is a run that printed past its verb's cap on stdout, or past 4 KiB on stderr. What
	// it printed is never cut and read as if it were whole.
	ErrPastCap = errors.New("gitrun: git printed more than its cap")
	// ErrDeadline is a run that did not end before its deadline, and was ended.
	ErrDeadline = errors.New("gitrun: git did not end before the deadline")
	// ErrEscaped is a run whose output a process outside git's tree still held once the tree was
	// ended: one that left the group, as setsid does.
	ErrEscaped = errors.New("gitrun: git ended, and a process outside its tree still holds its output")
	// ErrHidden is a commit whose message cannot be read whole: its header names an encoding other
	// than UTF-8, so git log would answer it re-coded, or the message holds a NUL, at which git log
	// stops. A reader of the text would read less than the object holds, so no message is answered.
	ErrHidden = errors.New("gitrun: a commit's message cannot be read whole")
	// ErrNoRev is a revision the repository holds no commit for, which *Missing matches. A path a
	// tree or the index does not hold is fs.ErrNotExist instead.
	ErrNoRev = errors.New("gitrun: the repository holds no commit by that name")
	// ErrNoBase is two commits that have not exactly one merge base, which *NoBase matches.
	ErrNoBase = errors.New("gitrun: the commits have not exactly one merge base")
	// ErrNotAnnotated is a tag TagMessage is asked for that is lightweight: its ref names a commit,
	// a tree or a blob, and no tag object, so it has no message.
	ErrNotAnnotated = errors.New("gitrun: the tag is lightweight, with no message")
	// ErrGitPath is a folder TreeOf is asked for that holds a name git reads as .git on some system,
	// or a link named as git reads .gitmodules, .gitattributes or .gitignore: a nested repository,
	// or a link git would follow, is no tree.
	ErrGitPath = errors.New("gitrun: the folder holds a name git reads as .git, or a link it refuses")
)

// The values the variables above were built with, which every refusal wraps.
var (
	errProgram, errBadRev, errBadPath, errValue = ErrProgram, ErrBadRev, ErrBadPath, ErrValue
	errSlots, errUnknownVerb                    = ErrSlots, ErrUnknownVerb
	errPastCap, errDeadline, errEscaped         = ErrPastCap, ErrDeadline, ErrEscaped
	errHidden, errNoRev, errNoBase              = ErrHidden, ErrNoRev, ErrNoBase
	errNotAnnotated, errGitPath                 = ErrNotAnnotated, ErrGitPath
)

// errSpoke is a quiet verb's exit 0 with something on stderr (Verb's quiet), wrapped with its
// first line.
var errSpoke = errors.New("git exited 0 but printed on stderr")

// Missing is a revision the repository holds no commit for: a name git resolves to nothing, or to
// an object that is not a commit and peels to none. It matches ErrNoRev, and never fs.ErrNotExist,
// which a path keeps.
type Missing struct {
	Rev string
}

func (e *Missing) Error() string {
	return fmt.Sprintf("the repository holds no commit named %q", clip(e.Rev))
}

func (e *Missing) Unwrap() error { return errNoRev }

// NoBase is two revisions, A and B as the caller named them, that have not exactly one merge base.
// Bases is how many they have: 0 when they share no commit.
type NoBase struct {
	A, B  string
	Bases int
}

func (e *NoBase) Error() string {
	if e.Bases == 0 {
		return fmt.Sprintf("%q and %q share no commit", clip(e.A), clip(e.B))
	}
	return fmt.Sprintf("%q and %q have %d merge bases, and no one is picked", clip(e.A), clip(e.B), e.Bases)
}

func (e *NoBase) Unwrap() error { return errNoBase }

// NotTaken is a question left unanswered because git took Count of the paths into no index; First is
// the first of them. git leaves such a path out and exits 0, as it does git~1 under
// core.protectNTFS, its default, on every system.
type NotTaken struct {
	Count int
	First string
}

func (e *NotTaken) Error() string {
	return fmt.Sprintf("git took %d of the paths into no index, the first %q", e.Count, clip(e.First))
}

// Exited is a run that ended with a code other than 0. Stderr is what git printed there, at most
// 4 KiB, which Error quotes.
type Exited struct {
	Code   int
	Stderr []byte
	// stdout is what git printed on stdout, under the verb's cap, for gitrun's own reader of an
	// exit that answers, merge-tree's 1; it is never shown.
	stdout []byte
}

func (e *Exited) Error() string {
	// %q: git's own words reach a log or JSON escaped, never raw
	return fmt.Sprintf("git exited %d: %q", e.Code, bytes.TrimSpace(e.Stderr))
}

// Failed is git itself failing at what a method of Git asked of it: past the deadline or the cap,
// an exit the method does not expect, or output git does not print. What says what was being done;
// Err is the cause, which Failed unwraps to.
type Failed struct {
	What string
	Err  error
}

func (e *Failed) Error() string { return e.What + ": " + e.Err.Error() }

func (e *Failed) Unwrap() error { return e.Err }

// Reason is why a repository or a git is not ready for what was asked.
type Reason int

const (
	// TooOld is a git before 2.38, which lacks the formats gitrun reads.
	TooOld Reason = iota + 1
	// PartialClone is a git before 2.44 in a repository that names a promisor remote: such a git
	// fetches a missing object from it, and only 2.44 can be told not to.
	PartialClone
	// Shallow is a shallow clone, which may not hold a commit that was asked for.
	Shallow
	// BelowTop is a folder below the top of its repository.
	BelowTop
	// MergeInProgress is an index that holds a path at more than one stage.
	MergeInProgress
	// NoIdentity is a repository whose configuration names no one to commit as.
	NoIdentity
	// HookConfig is git 2.54 or later, for a Writes verb, in a repository whose configuration or
	// the account's names a hook of its own (hook.<name>.command or hook.<name>.event), which such
	// a git runs beside the hooks folder and no pin turns off, or includes a file, read as though
	// its condition held, that names one or cannot be read. On 2.56 a verb whose hooks are
	// all on events its run never fires, as its row of the hook table says, is no HookConfig.
	HookConfig
	// InitGitDir is a git dir init would make a repository in that is already there, and is no
	// empty folder: init reads a config or a commondir it finds there as the new repository's, and
	// runs a hook it names.
	InitGitDir
	// NoRepository is a folder where git read no repository's configuration: none is there, a
	// bare one is and was not read as Bare, or one another user owns or of a format git does not
	// know is, whose files git does not read. It does not say the folder is free to make one in.
	NoRepository
	// FilterConfig is a repository whose own configuration defines a clean or process filter
	// (filter.<driver>.clean or filter.<driver>.process), which git status runs for a path an
	// attribute names it for, and no pin can take back; for MergeTree, a smudge filter
	// (filter.<driver>.smudge) too, which a merge under merge.renormalize runs with the clean; for
	// Archive, a smudge or process filter of any scope git reads, which git archive runs for each
	// file an attribute names it for; for a verb that writes an index, and Snapshot and
	// WorkDiffers, a clean, smudge or process filter, which git runs when it reads a racily clean
	// entry's file again as it writes the index; for worktree add, an include.path or
	// includeIf.<condition>.path of the local or worktree scope too, which its checkout reads
	// under the new work tree's git dir and branch, not the read's.
	FilterConfig
	// FileTransport is a git without its fix for a local fetch or clone, for a verb whose
	// Transports names file: such a git runs upload-pack in the repository fetched from and reads
	// that repository's configuration whoever owns it, so a partial clone there can fetch lazily
	// and run its own hooks, with none of gitrun's pins. The fix is in 2.39.4, 2.40.2, 2.41.1,
	// 2.42.2, 2.43.4, 2.44.1 and 2.45.1 (git's Documentation/RelNotes for each), and in 2.46 and
	// later; 2.38 has no release with it.
	FileTransport
	// MergeDriverConfig is a repository whose own configuration defines a merge driver
	// (merge.<driver>.driver), which git merge-tree runs for a path an attribute names it for, and
	// no pin can take back.
	MergeDriverConfig
	// Submodule is a work tree with a submodule checked out, for Snapshot: git stash create runs
	// git status inside it, which reads the submodule's own configuration and runs the clean
	// filter that names, and no setting stash create reads keeps it out.
	Submodule
	// OutsideWorkTree is a root, for Untracked, Status and TopLevel, whose work tree git reports is
	// not its repository's own: a core.worktree in its configuration names another folder, above the root,
	// below it or beside it, or the root is inside a git dir, so git would answer for another
	// folder's files, or none, a tracked file among them listed as untracked or deleted.
	OutsideWorkTree
	// HiddenEntry is an entry of the index of the tree a caller's worktree remove names that hides
	// a change from git's clean check: one marked assume-unchanged, as core.ignoreStat=true marks
	// every entry when a tree is added, or one marked skip-worktree whose file is in the tree. git's
	// status skips such a file, so a change to it would not keep the tree.
	HiddenEntry
	// IgnoreCase is the tree a caller's worktree remove names, whose configuration sets
	// core.ignoreCase=true, holding a name that is not tracked at its own path, whose path differs
	// only in case from a tracked path, on disk or not, or from a folder above one, and that is
	// another file than any tracked spelling of it: a name beside its match, or beside a tracked
	// entry absent from disk. A repository made on macOS or Windows and copied to Linux carries the
	// key, and Windows can set one folder case-sensitive. git's status folds the whole path, so its
	// clean check takes that name as tracked and would remove it with the tree. A name that is the
	// same file as a tracked spelling, kept under another case by a folder that folds case, is that
	// tracked file, and is not one.
	IgnoreCase
	// BundleConfig is a repository whose configuration, of any scope, sets fetch.bundleURI, for
	// FetchTag: git fetch then fetches the bundles it names before the remote, and writes a ref
	// under refs/bundles/ for each ref a bundle holds, refs FetchTag does not write, and no option
	// of fetch turns that off. Found is the key.
	BundleConfig
	// Promisor is a repository that names a promisor remote, for HasFolder: such a clone may lack a
	// tree it names, and git answers a folder whose tree is not here as it answers no folder.
	Promisor
)

// NotReady is what must be set before git can do what was asked. Found is the version of git found,
// for TooOld, PartialClone, HookConfig and FileTransport, the path found, for InitGitDir,
// Submodule, HiddenEntry and IgnoreCase, and the key found, for FilterConfig and MergeDriverConfig; Missing is the configuration missing, for NoIdentity.
type NotReady struct {
	Reason  Reason
	Found   string
	Missing string
}

func (e *NotReady) Error() string {
	switch e.Reason {
	case TooOld:
		return fmt.Sprintf("git %q is older than 2.38, which gitrun's reads need", e.Found)
	case FileTransport:
		return fmt.Sprintf("git %q lacks the fix for a local fetch or clone that a verb whose Transports names file needs, which is in %s and 2.46 or later", e.Found, fileFixes)
	case PartialClone:
		return fmt.Sprintf("the repository names a promisor remote, and git %q would fetch a missing object from it; git 2.44 or newer reads a partial clone without fetching", e.Found)
	case Shallow:
		return "the repository is a shallow clone, so a commit asked for may not be in it"
	case BelowTop:
		return "the folder is not the top of its git repository"
	case MergeInProgress:
		return "the index holds a merge in progress, so it has no one file at each path"
	case NoIdentity:
		return fmt.Sprintf("git config sets no %s, so there is no one to commit as", e.Missing)
	case HookConfig:
		return fmt.Sprintf("the configuration names a hook (hook.<name>.command or hook.<name>.event), or includes a file that names one or cannot be read, which git %q runs and no setting of gitrun's turns off", e.Found)
	case InitGitDir:
		return fmt.Sprintf("init's git dir %q is already there, and is no empty folder; init would read what it holds as the new repository's", e.Found)
	case NoRepository:
		return "git read no repository's configuration at the folder: none is there, a bare one was not read as Bare, another user owns it, or its format is one git does not know"
	case FilterConfig:
		if strings.HasPrefix(e.Found, "include") {
			return fmt.Sprintf("the repository's configuration sets %q, an include git worktree add's checkout reads under the new work tree's git dir and branch, where a filter or hook it names would run unread", e.Found)
		}
		return fmt.Sprintf("the repository's configuration sets %q, a filter program git would run and no setting of gitrun's turns off", e.Found)
	case MergeDriverConfig:
		return fmt.Sprintf("the repository's configuration sets %q, a merge driver git merge-tree would run and no setting of gitrun's turns off", e.Found)
	case Submodule:
		return fmt.Sprintf("the submodule at %q is checked out, and git stash create would run git status in it under the submodule's own configuration", e.Found)
	case OutsideWorkTree:
		return "the work tree git reports for the folder is not its repository's own, so git would answer for another folder's files"
	case IgnoreCase:
		return fmt.Sprintf("the tree's configuration sets core.ignoreCase=true and %q differs only in case from a tracked path or a folder above one, so git's clean check would take it as tracked and would remove it with the tree", e.Found)
	case HiddenEntry:
		return fmt.Sprintf("the tree's index marks %q assume-unchanged, or skip-worktree with its file in the tree, so git's clean check would not see a change to it and would remove the tree", e.Found)
	case BundleConfig:
		return fmt.Sprintf("the configuration sets %q, so git fetch would fetch the bundles it names first and write a ref under refs/bundles/ for each ref they hold, which no option of fetch turns off", e.Found)
	case Promisor:
		return "the repository names a promisor remote, so it may lack a tree, and a folder whose tree it lacks would read as no folder"
	}
	return fmt.Sprintf("not ready, for reason %d", e.Reason)
}

// Fix is a line that makes the repository or the machine ready, or for NoIdentity one for each half missing: what to install, or what to type, with no text the repository chose.
func (e *NotReady) Fix() string {
	switch e.Reason {
	case TooOld:
		return "install git 2.38 or later"
	case FileTransport:
		return "install git 2.46 or later, or the latest release of the installed git's line (" + fileFixes + ")"
	case PartialClone:
		return "install git 2.44 or later"
	case HookConfig:
		return `git config --show-origin --get-regexp '^(hook\.|include\.path$|includeif\..+\.path$)', and unset each command and event it lists, and each include whose file names one or cannot be read`
	case InitGitDir:
		return "init in a new folder, or one whose git dir is not there yet"
	case Shallow:
		return "git fetch --unshallow"
	case BelowTop:
		return "run in the top folder of the repository, or run git init in this folder"
	case MergeInProgress:
		return "git merge --continue, or git merge --abort"
	case NoRepository:
		return "run on the work tree of a repository this user owns"
	case FilterConfig:
		if strings.HasPrefix(e.Found, "include") {
			return `git config --show-scope --show-origin --get-regexp '^include(if\..*)?\.path$', and unset each local or worktree one in the file it names`
		}
		return `git config --show-scope --show-origin --get-regexp '^filter\..*\.(clean|smudge|process)$', and unset each local or worktree one, or for Archive each one, in the file it names`
	case MergeDriverConfig:
		return `git config --show-scope --show-origin --get-regexp '^merge\..*\.driver$', and unset each local or worktree one in the file it names`
	case NoIdentity:
		// One command a line, since Windows PowerShell 5.1 has no &&.
		name, email := `git config --global user.name "Your Name"`, "git config --global user.email you@example.com"
		switch e.Missing {
		case "user.name":
			return name
		case "user.email":
			return email
		}
		return name + "\n" + email
	case Submodule:
		return "git submodule deinit --all, or read the work tree from a clone without its submodules checked out"
	case OutsideWorkTree:
		return "git config --show-origin --get core.worktree, and unset it, or run in the folder it names"
	case IgnoreCase:
		return "git config core.ignoreCase false in the tree, the value git sets itself on a file system that keeps case apart, or rename the file"
	case BundleConfig:
		return `git config --show-scope --show-origin --get-all fetch.bundleURI, and unset it in the file it names`
	case Promisor:
		return "read a clone made with no --filter"
	case HiddenEntry:
		return "git ls-files -v in the tree, then git update-index --no-assume-unchanged or --no-skip-worktree for each entry with a lower-case or S tag, and git config --unset core.ignoreStat"
	}
	return ""
}
