package gitrun

import "slices"

// gitrun's own verbs, which the read API runs: closed, unexported, and held to Verb's rules as a
// caller's verb is. Each read lists after --end-of-options what a value fills, so no value is read
// as an option, and none takes a path of the caller's: a file is found in a listing and read by
// its object name.

// verbWho reads user.name and user.email, NUL-separated (-z), so a value holds no line that reads
// as another key. It is one of the config verbs that run without Writes (closed).
func verbWho() Verb {
	return Verb{Name: "config-identity", Args: words("config", "-z", "--get-regexp", `^user\.(name|email)$`), Max: maxStdout}
}

// verbShallow reads whether the repository is a shallow clone.
func verbShallow() Verb {
	return Verb{Name: "is-shallow", Args: words("rev-parse", "--is-shallow-repository"), Max: maxStdout}
}

// verbWorkTop reads whether the folder is in a work tree, and where in it.
func verbWorkTop() Verb {
	return Verb{Name: "work-top", Args: words("rev-parse", "--is-inside-work-tree", "--show-prefix"), Max: maxStdout}
}

// verbResolve names the commit or the tree a revision is, written with ^{commit} or ^{tree} by its
// slot's kind, commitOf's or treeOf's; -q has it exit 1, saying nothing, for a name that names none.
func verbResolve(commit Kind) Verb {
	return Verb{
		Name:    "resolve-commit",
		Args:    append(words("rev-parse", "--verify", "-q", "--end-of-options"), Slot(commit)),
		Max:     maxStdout,
		Objects: true,
	}
}

// verbBase lists every merge base of two commits.
func verbBase() Verb {
	return Verb{
		Name:    "merge-base",
		Args:    append(words("merge-base", "--all", "--end-of-options"), Slot(OID()), Slot(OID())),
		Max:     maxStdout,
		Objects: true,
	}
}

// verbTree lists the files of a commit's tree, from its top whatever the folder (--full-tree),
// NUL-ended, with sizes.
func verbTree() Verb {
	return Verb{
		Name:    "tree-files",
		Args:    append(words("ls-tree", "-r", "-z", "-l", "--full-tree", "--end-of-options"), Slot(OID())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbIndex lists the files of the index, from the top of the work tree (:/), NUL-ended, with sizes
// and stages.
func verbIndex() Verb {
	return Verb{
		Name:    "index-files",
		Args:    words("ls-files", "-z", "--full-name", "--format=%(objectmode) %(objectname) %(objectsize) %(stage)%x09%(path)", "--", ":/"),
		Max:     maxListing,
		Objects: true,
	}
}

// verbBlob prints one blob's content.
func verbBlob() Verb {
	return Verb{
		Name:    "blob",
		Args:    append(words("cat-file", "blob", "--end-of-options"), Slot(OID())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbBlobs prints each object named on stdin, headed by its name, type and size. Its cap is the
// content's and a header's room past it, so a file Blob reads is one this reads, alone or with
// others: Blobs counts the headers.
func verbBlobs() Verb {
	return Verb{Name: "blob-objects", Args: words("cat-file", "--batch"), Max: maxListing + blobHeader, Objects: true, Stdin: true}
}

// verbTags lists the tags, each with its object and the object it peels to.
func verbTags() Verb {
	return Verb{
		Name:    "tags",
		Args:    words("for-each-ref", "--format=%(refname)%00%(objecttype)%00%(objectname)%00%(*objecttype)%00%(*objectname)", tagsPrefix),
		Max:     maxListing,
		Objects: true,
	}
}

// verbMergeHead is where the worktree keeps its merge state, the MERGE_HEAD file git writes when a
// merge stops before its commit. It is asked with no --path-format: absolute resolves a link at the
// name before gitrun can see it, and the default resolves nothing.
func verbMergeHead() Verb {
	return Verb{Name: "merge-head-path", Args: words("rev-parse", "--git-path", "MERGE_HEAD"), Max: maxStdout}
}

// verbCommitsBetween lists the commits reachable from one commit and not from another, each with
// its parents, every commit after its parents.
func verbCommitsBetween() Verb {
	return Verb{
		Name:    "commits-between",
		Args:    append(words("rev-list", "--topo-order", "--reverse", "--parents", "--end-of-options"), Slot(OID()), Joined("^", OID())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbCommitsFrom lists every commit reachable from one commit, each with its parents, every
// commit after its parents: verbCommitsBetween with nothing left out, for a history's first push.
func verbCommitsFrom() Verb {
	return Verb{
		Name:    "commits-from",
		Args:    append(words("rev-list", "--topo-order", "--reverse", "--parents", "--end-of-options"), Slot(OID())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbRange lists the commits of a range, one full object name a line.
func verbRange() Verb {
	return Verb{
		Name:    "range-commits",
		Args:    append(words("rev-list", "--end-of-options"), Joined("^", OID()), Slot(OID()), Word("--")),
		Max:     maxListing,
		Objects: true,
	}
}

// verbCommits prints each commit named on stdin as its object stores it: git log re-codes a message
// from the encoding its header names and cuts it at a NUL, so a message is read here, never from
// log.
func verbCommits() Verb {
	return Verb{Name: "commit-objects", Args: words("cat-file", "--batch"), Max: maxListing, Objects: true, Stdin: true}
}

// verbWork prints the object name of each work tree file named on stdin, its bytes hashed as they
// are. --no-filters reads no attribute for a path, so no end-of-line conversion and no clean
// program the repository names runs, and with no -w nothing is written. hash-object is off the
// read list, as every subcommand is until it is shown to read, so it runs with Writes, and
// WorkObjects hands it an empty hooks folder of its own: it is held to the rules of a writing verb,
// and no list grows for it. hash-object without -w fires no hook event, so it is noHook: it runs
// without the hook read, on every git Ready passes.
func verbWork() Verb {
	return Verb{Name: "work-objects", Args: words("hash-object", "--no-filters", "--stdin-paths"), Max: maxListing, Stdin: true, Writes: true, noHook: true}
}

// verbChanged lists the paths that differ between two commits' trees, every folder down (-r),
// NUL-ended, a rename as its two paths (--no-renames). --name-only prints no content, and
// --no-ext-diff and --no-textconv keep it so: no program the repository names runs. It is one of
// the closed verbs: diff-tree runs no other way (form).
func verbChanged() Verb {
	return Verb{
		Name:    "changed-paths",
		Args:    append(words("diff-tree", "-r", "--name-only", "--no-renames", "-z", "--no-ext-diff", "--no-textconv", "--end-of-options"), Slot(OID()), Slot(OID())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbNames lists the paths that differ between two trees, every folder down (-r), NUL-ended, in
// the one form r names: NoRenames' a rename as its two paths (--no-renames), NewPaths' each path
// the second tree holds that differs, a rename by its new path (-M) and no deleted path
// (--diff-filter=d). --name-only prints no content, and --no-ext-diff and --no-textconv keep it
// so: no program the repository names runs. Each is one of the closed verbs: diff-tree runs no
// other way (form). A Renames off the list is no verb, Name "".
func verbNames(r Renames) Verb {
	var name string
	var form []string
	switch r {
	case NoRenames:
		name, form = "names-no-renames", []string{"--no-renames"}
	case NewPaths:
		name, form = "names-new-paths", []string{"-M", "--diff-filter=d"}
	default:
		return Verb{}
	}
	args := slices.Concat(words("diff-tree", "-r", "-z", "--name-only"), words(form...), words("--no-ext-diff", "--no-textconv", "--end-of-options"))
	return Verb{Name: name, Args: append(args, Slot(OID()), Slot(OID())), Max: maxListing, Objects: true}
}

// verbBlame names, for each line of a file in a commit, the commit that last changed it, each line
// with its full header (--line-porcelain). --no-textconv reads the file as stored, so no program
// the repository's attributes name runs; an empty --ignore-revs-file= drops blame.ignoreRevsFile's.
// blame takes no --end-of-options before its --, so the commit is an OID slot, which no - starts,
// and the path a slot after --. It is one of the closed verbs: blame runs no other way (form).
func verbBlame() Verb {
	return Verb{
		Name:    "blame-lines",
		Args:    append(append(words("blame", "--line-porcelain", "--no-textconv", "--ignore-revs-file="), Slot(OID()), Word("--")), Slot(treePath())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbWorktrees lists the repository's work trees, NUL-ended. It is one of the closed verbs: a
// caller's worktree is add or move (form).
func verbWorktrees() Verb {
	return Verb{Name: "worktree-list", Args: words("worktree", "list", "--porcelain", "-z"), Max: maxListing}
}

// verbCommonDir reads the repository's common git dir, absolute, newline-ended: the folder every
// work tree's refs and objects are in.
func verbCommonDir() Verb {
	return Verb{Name: "common-dir", Args: words("rev-parse", "--path-format=absolute", "--git-common-dir"), Max: maxStdout}
}

// verbSetHooksPath sets core.hooksPath in the repository's own config file to a folder, every value
// it had replaced; the -- ends config's options, so no value is read as one. config fires no hook
// event, so it is noHook: it runs without the hook read, with an empty hooks folder of its own
// (withHooks), after SetHooksPath's read of the common git dir.
func verbSetHooksPath() Verb {
	return Verb{
		Name:   "config-set-hooks-path",
		Args:   append(words("config", "--local", "--replace-all", "--", "core.hooksPath"), Slot(folder())),
		Max:    maxStdout,
		Writes: true,
		noHook: true,
	}
}

// verbRemoveWorktree removes a linked work tree, its files and its admin folder. One --force skips
// git's clean check, which would run status in that tree, and so its clean filters and its fsmonitor;
// a locked tree, which two would remove, is still refused. A caller's worktree is add or move
// (form), so it runs only as this own Writes verb (ownWrite), after RemoveWorktree's read, with an
// empty hooks folder of its own (withHooks).
func verbRemoveWorktree() Verb {
	return Verb{
		Name:   "worktree-remove",
		Args:   append(words("worktree", "remove", "--force", "--"), Slot(Path())),
		Max:    maxStdout,
		Writes: true,
		own:    true,
	}
}

// verbRemoteURLs reads every remote's url, NUL-separated (-z). It is one of the config verbs that
// run without Writes (closed).
func verbRemoteURLs() Verb {
	return Verb{Name: "config-remote-urls", Args: words("config", "-z", "--get-regexp", `^remote\..+\.url$`), Max: maxStdout}
}

// verbFormatPretty reads every value of format.pretty, in every scope git reads, includes
// followed, NUL-separated (-z); FormatPretty reads only its exit. It is one of the config verbs
// that run without Writes (closed).
func verbFormatPretty() Verb {
	return Verb{Name: "config-format-pretty", Args: words("config", "-z", "--get-all", "format.pretty"), Max: maxStdout}
}

// patchWords is the guard every patch read carries: each file's lines as text (--text), whatever
// an attribute or a NUL in it says; no diff program, external or a driver's command
// (--no-ext-diff), and no textconv (--no-textconv), the repository names, runs; no color; a/ and b/
// before each path whatever diff.noprefix or diff.mnemonicPrefix say; a submodule's change as a
// change of its commit (--ignore-submodules=none); and no line of context. diff-tree is plumbing,
// and reads none of the porcelain's diff.* keys besides.
func patchWords() []string {
	return []string{"--text", "--no-ext-diff", "--no-textconv", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "--ignore-submodules=none", "--unified=0"}
}

// verbPatch prints the patch from one commit's tree to another's, every folder down, a rename found
// as one (-M), under patchWords' guard. It is one of the closed verbs: diff-tree runs no other way
// (form).
func verbPatch() Verb {
	args := append(words("diff-tree", "-r", "-p", "-M"), words(patchWords()...)...)
	return Verb{
		Name:    "range-patch",
		Args:    append(append(args, Word("--end-of-options")), Slot(OID()), Slot(OID())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbCommitPatch prints one commit's patch against its first parent (--diff-merges=first-parent),
// a root commit's against the empty tree (--root), every folder down, a rename as the path it left
// and the path it took (--no-renames), with no header line of the commit's (--no-commit-id), under
// patchWords' guard. It is one of the closed verbs: diff-tree runs no other way (form).
func verbCommitPatch() Verb {
	args := append(words("diff-tree", "-r", "-p", "--root", "--diff-merges=first-parent", "--no-commit-id", "--no-renames"), words(patchWords()...)...)
	return Verb{
		Name:    "commit-patch",
		Args:    append(append(args, Word("--end-of-options")), Slot(OID())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbChanges prints, for each commit named on stdin, its object name and each file it changes
// against its first parent (--diff-merges=first-parent), or against the empty tree for a root
// commit (--root): both modes, both objects, a status and the path, NUL-ended, every folder down,
// a rename as the path it left and the path it took (--no-renames), and a commit that changes
// nothing as its name alone (--always). --raw prints no content, and --no-ext-diff and
// --no-textconv keep it so. It is one of the closed verbs: diff-tree runs no other way (form).
func verbChanges() Verb {
	return Verb{
		Name:    "commit-changes",
		Args:    words("diff-tree", "--stdin", "-r", "-z", "--raw", "--no-renames", "--root", "--diff-merges=first-parent", "--always", "--no-ext-diff", "--no-textconv"),
		Max:     maxListing,
		Objects: true,
		Stdin:   true,
	}
}

// verbTypes prints, for each object name on stdin, the name and its object's type, or the name and
// "missing" when the repository has no object by it.
func verbTypes() Verb {
	return Verb{Name: "object-types", Args: words("cat-file", "--batch-check=%(objectname) %(objecttype)"), Max: maxListing, Objects: true, Stdin: true}
}

// verbMergeTree merges two commits as git merge would, in the object store alone: it writes the
// merged tree and its blobs, prints the tree's name, then, for a merge with conflicts, each
// conflicted path once, every one NUL-ended and none quoted, and no message (--no-messages). It
// moves no ref and writes no index or work tree. merge-tree is off the read list, since it writes
// objects and runs the merge driver an attribute names, and the filters under merge.renormalize, so
// it runs only as this own Writes verb (ownWrite), after MergeTree's read refuses a driver or filter
// of the repository's own configuration, with an empty hooks folder of its own (withHooks). It
// fires no hook event, so it is noHook: it runs without the hook read, on every git Ready passes.
// It exits 0 for a clean merge and 1 for one with conflicts.
func verbMergeTree() Verb {
	return Verb{
		Name:    "merge-tree",
		Args:    append(words("merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", "--end-of-options"), Slot(OID()), Slot(OID())),
		Max:     maxListing,
		Objects: true,
		Writes:  true,
		noHook:  true,
		own:     true,
	}
}

// verbSnapshot is git stash create, which writes a commit of the tracked work tree and the index
// over HEAD, with the index's commit its second parent, prints its name, and moves no ref: not
// refs/stash, and no reflog. It prints nothing when neither differs from HEAD. It sets user.name,
// user.email and commit.gpgSign by its own -c pairs, each a key callerKeys holds, and argv pins
// author.* and committer.* after them (ident), so the commit's identity is gitrun <gitrun@invalid>
// whatever the repository names, and it is not signed. stash is off the read list, since it
// writes the refreshed index and objects, runs the clean filter an attribute names and git status
// in a checked-out submodule, so it runs only as this own Writes verb (ownWrite), after
// Snapshot's read refuses a filter of the repository's own configuration and a checked-out
// submodule, with an empty hooks folder of its own (withHooks) and the hook read: writing the
// index can fire post-index-change.
func verbSnapshot() Verb {
	return Verb{
		Name:    "snapshot",
		Args:    words("-c", "user.name=gitrun", "-c", "user.email=gitrun@invalid", "-c", "commit.gpgSign=false", "stash", "create"),
		Max:     maxStdout,
		Objects: true,
		Writes:  true,
		own:     true,
		ident:   true,
	}
}

// verbWorkDiffers has git diff compare the work tree with a commit at one path of its tree, and
// say nothing (--quiet): it exits 0 for the same and 1 for a difference. --no-ext-diff and
// --no-textconv keep the repository's diff programs out, and --ignore-submodules=all reads no
// submodule. The path is a tree's path after --, never a pathspec's magic, which WorkDiffers
// refuses before the run. diff is off the read list, since it runs the clean filter an attribute
// names for a file whose stat changed and may write the refreshed index back, so it runs as a
// Writes verb of gitrun's own (ownWrites), after WorkDiffers' read, with an empty hooks folder
// (withHooks), the hook read and every hook event's pin; a caller's diff runs in no form.
func verbWorkDiffers() Verb {
	return Verb{
		Name:    "work-differs",
		Args:    append(append(words("diff", "--quiet", "--no-ext-diff", "--no-textconv", "--ignore-submodules=all", "--end-of-options"), Slot(OID()), Word("--")), Slot(treePath())),
		Max:     maxStdout,
		Objects: true,
		Writes:  true,
		own:     true,
	}
}

// verbArchive has git archive write a tar of a commit's tree to stdout, which goes to Archive's
// writer as git prints it (stream), under limit, a cap Archive's caller passes, up to maxStream.
// --format=tar is git's built-in tar, registered before any tar.<format>.command a configuration
// names, so no archive format runs a program; no --remote, --exec, --output or
// --worktree-attributes is in its form. archive is off the read list, since it runs the smudge
// filter an attribute names for each file, so it runs only as this own Writes verb (ownWrite),
// after Archive's read refuses a smudge or process filter of any scope git reads, with an empty
// hooks folder of its own (withHooks). It fires no hook event, so it is noHook. export-subst's
// %G? checks a signature through gpg.program, which the prefix pins to the null device.
func verbArchive(limit int) Verb {
	return Verb{
		Name:    "archive",
		Args:    append(words("archive", "--format=tar", "--end-of-options"), Slot(OID())),
		Max:     limit,
		Objects: true,
		Writes:  true,
		noHook:  true,
		own:     true,
		stream:  true,
	}
}

// verbGitDir prints the repository's own git dir, absolute: a linked work tree's own, not the
// common one.
func verbGitDir() Verb {
	return Verb{Name: "git-dir", Args: words("rev-parse", "--absolute-git-dir"), Max: maxStdout}
}

// verbWriteTree has git write-tree write the trees of an index, the repository's own or, under
// Index, the one GIT_INDEX_FILE names, and print the top tree's name. It writes the index's cache
// tree back, which fires post-index-change, so it runs as gitrun's own Writes verb with
// an empty hooks folder and the hook read (withHooks), after WriteTree's place check of the index.
func verbWriteTree(index bool) Verb {
	return Verb{Name: "write-tree", Args: words("write-tree"), Max: maxStdout, Objects: true, Writes: true, Index: index}
}

// verbCommitTree has git commit-tree write a commit of a tree, with no parent or one, its message
// on stdin, and print its name. The -c pairs and argv's identPins make gitrun <gitrun@invalid> its
// author and committer (ident) over a repository's user.*, author.* and committer.*;
// commit.gpgSign=false and --no-gpg-sign leave it unsigned, and the prefix pins gpg.program to the
// null device besides. It fires no hook, so it is noHook.
func verbCommitTree(parent bool) Verb {
	args := words("-c", "user.name=gitrun", "-c", "user.email=gitrun@invalid", "-c", "commit.gpgSign=false",
		"commit-tree", "--no-gpg-sign", "-F", "-")
	if parent {
		args = append(args, Word("-p"), Slot(OID()))
	}
	return Verb{
		Name:    "commit-tree",
		Args:    append(args, Word("--end-of-options"), Slot(OID())),
		Max:     maxStdout,
		Stdin:   true,
		Objects: true,
		Writes:  true,
		noHook:  true,
		ident:   true,
	}
}
