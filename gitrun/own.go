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
	return Verb{Name: "work-top", Args: words("rev-parse", "--is-inside-work-tree", "--show-prefix"), Max: maxStdout, keep: true, disk: true}
}

// verbTopLevel reads the top of the work tree git reports, a configured core.worktree's when one is
// set; run only in a work tree, as rev-parse fails outside one.
func verbTopLevel() Verb {
	return Verb{Name: "top-level", Args: words("rev-parse", "--show-toplevel"), Max: maxStdout, keep: true, disk: true}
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

// verbBlobTo prints the one object named on stdin, headed by its name, type and size, streamed to
// BlobTo's writer (stream) under a cap of the caller's limit and blobRoom past it. It is gitrun's
// own stream read, so its cap may pass maxListing, and Long, since a slow writer slows it.
func verbBlobTo(limit int) Verb {
	return Verb{Name: "blob-stream", Args: words("cat-file", "--batch"), Max: limit, Objects: true, Stdin: true, Long: true, own: true, stream: true}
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

// verbNames is Names' diff-tree in r's form: NoRenames' --no-renames, NewPaths' -M and
// --diff-filter=d. A Renames off the list is no verb, Name "". It is one of the closed verbs:
// diff-tree runs no other way (form).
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

// verbSetHooksPath is SetHooksPath's config --replace-all of core.hooksPath in the local file, its
// options ended by --. config fires no hook event, so it is noHook, run with withHooks.
func verbSetHooksPath() Verb {
	return Verb{
		Name:   "config-set-hooks-path",
		Args:   append(words("config", "--local", "--replace-all", "--", "core.hooksPath"), Slot(folder())),
		Max:    maxStdout,
		Writes: true,
		noHook: true,
	}
}

// verbRemoveWorktree is RemoveWorktree's worktree remove. One --force skips git's clean check, and
// so the status it runs in that tree; a locked tree, which two would remove, is still refused. A
// caller's worktree remove is never forced (form), so this runs only as gitrun's own, with
// withHooks.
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
// as one (-M), a deleted file as its header lines alone (--irreversible-delete), under patchWords'
// guard. It is one of the closed verbs: diff-tree runs no other way (form).
func verbPatch() Verb {
	args := append(words("diff-tree", "-r", "-p", "-M", "--irreversible-delete"), words(patchWords()...)...)
	return Verb{
		Name:    "range-patch",
		Args:    append(append(args, Word("--end-of-options")), Slot(OID()), Slot(OID())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbPatchPaths is PatchPaths' diff-tree: verbPatch's words and two object names, then --, then
// in paths each written after includeMagic, then ex paths each written after excludeMagic. Each
// pathspec starts with :, so none is an option, and its magic is gitrun's fixed words alone: git
// reads the rest as a name (literal), with no wildcard and no magic of its own, whatever it holds.
// It is one of the closed verbs for each in and ex of 1 or more together, and only with literal
// (pathsForm).
func verbPatchPaths(in, ex int) Verb {
	args := append(words("diff-tree", "-r", "-p", "-M", "--irreversible-delete"), words(patchWords()...)...)
	args = append(append(args, Word("--end-of-options")), Slot(OID()), Slot(OID()), Word("--"))
	for range in {
		args = append(args, Joined(includeMagic, treePath()))
	}
	for range ex {
		args = append(args, Joined(excludeMagic, treePath()))
	}
	return Verb{Name: "range-patch-paths", Args: args, Max: maxListing, Objects: true, literal: true}
}

// includeMagic and excludeMagic are the pathspec magic PatchPaths writes before each path of
// Paths' Include and Exclude: a name alone, and a name alone left out.
const (
	includeMagic = ":(literal)"
	excludeMagic = ":(exclude,literal)"
)

// verbCommitPatch is CommitPatch's diff-tree of one commit, with no header line of its own
// (--no-commit-id), a deleted file as its header lines alone (--irreversible-delete), under
// patchWords' guard. It is one of the closed verbs (form).
func verbCommitPatch() Verb {
	args := append(words("diff-tree", "-r", "-p", "--irreversible-delete", "--root", "--diff-merges=first-parent", "--no-commit-id", "--no-renames"), words(patchWords()...)...)
	return Verb{
		Name:    "commit-patch",
		Args:    append(append(args, Word("--end-of-options")), Slot(OID())),
		Max:     maxListing,
		Objects: true,
	}
}

// verbChanges is Changes' diff-tree --raw of each commit named on stdin, NUL-ended, a commit that
// changes nothing as its name alone (--always). It is one of the closed verbs: diff-tree runs no
// other way (form).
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

// verbMergeTree is MergeTree's merge-tree --write-tree: the tree's name, then each conflicted path
// once, NUL-ended, and no message; it exits 1 for conflicts. It runs only as gitrun's own, with
// withHooks, and fires no hook event, so it is noHook.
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

// verbSnapshot is Snapshot's stash create: it prints a commit's name, or nothing when neither the
// work tree nor the index differs from HEAD, and moves no ref. Its -c pairs, each a key callerKeys
// holds, and argv's author.* and committer.* pins (ident) make it gitrun <gitrun@invalid>'s and
// unsigned. It runs only as gitrun's own, with withHooks and the hook read (post-index-change).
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

// verbWorkDiffers is WorkDiffers' diff --quiet of the work tree against a commit at one tree path
// after --: it exits 1 for a difference. --ignore-submodules=all reads no submodule. It runs only
// as gitrun's own, with withHooks and the hook read; a caller's diff runs in no form.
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

// verbArchive is Archive's archive --format=tar, git's built-in tar, before any
// tar.<format>.command, streamed to Archive's writer (stream) under limit. export-subst's %G?
// reads gpg.program, which the prefix pins to gitenv.NoProgram. It runs only as gitrun's own, with
// withHooks, and fires no hook event, so it is noHook. It is Long, since a slow writer slows it.
func verbArchive(limit int) Verb {
	return Verb{
		Name:    "archive",
		Args:    append(words("archive", "--format=tar", "--end-of-options"), Slot(OID())),
		Max:     limit,
		Objects: true,
		Writes:  true,
		Long:    true,
		noHook:  true,
		own:     true,
		stream:  true,
	}
}

// verbGitDir prints the repository's own git dir, absolute: a linked work tree's own, not the
// common one.
func verbGitDir() Verb {
	return Verb{Name: "git-dir", Args: words("rev-parse", "--absolute-git-dir"), Max: maxStdout, keep: true, disk: true}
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
// commit.gpgSign=false and --no-gpg-sign leave it unsigned, and the prefix pins gpg.program to
// gitenv.NoProgram besides. It fires no hook, so it is noHook.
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

// verbTreeBlobs writes a blob of each file named on stdin, its bytes as they are, and prints its
// name: TreeOf's. --no-filters reads no attribute for a path, so no end-of-line conversion and no
// clean program the repository names runs. hash-object fires no hook event, so it is noHook.
func verbTreeBlobs() Verb {
	return Verb{Name: "tree-blobs", Args: words("hash-object", "-w", "--no-filters", "--stdin-paths"), Max: maxListing, Stdin: true, Objects: true, Writes: true, noHook: true}
}

// verbIndexInfo writes the entries on stdin, each a mode, an object name and a path, into the
// index GIT_INDEX_FILE names: TreeOf's own temporary one. It reads no file of the work tree. It
// fires post-index-change, so it takes the hook read.
func verbIndexInfo() Verb {
	return Verb{Name: "tree-index", Args: words("update-index", "--index-info"), Max: maxStdout, Stdin: true, Objects: true, Writes: true, Index: true}
}
