package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// maxSymrefs is how many symbolic refs refFiles follows from a name, as git's own resolve does
// (SYMREF_MAXDEPTH); one more is no keep.
const maxSymrefs = 5

// maxRepoConfig is the most of a common dir's config refsByFiles reads; a larger one keeps nothing.
const maxRepoConfig = 1 << 20

// keptShape is the refs a caller's read of rest names, and whether a Git made with KeepIn keeps it
// across processes. Only these reads, of these words alone, are kept; any other word, a short name
// git would look up six ways, a range of another form, a pathspec or a -c pair runs live:
//   - for-each-ref with at most one --format whose atoms read refs and objects alone
//     (keptFormat), and one or more full ref names (refs/...);
//   - rev-list --count, with --left-right or not, of revisions each HEAD, a full ref name or an
//     object name, alone, with ^ before it, or as A..B or A...B;
//   - rev-parse --show-toplevel, --git-common-dir, --git-dir or --absolute-git-dir alone, and
//     rev-parse --symbolic-full-name or --verify of one revision as above.
//
// v reads no stdin, no index, no bare git dir, and neither writes nor reaches a remote. The refs
// are for-each-ref's names as given, and each name every other read looks up as (lookedUp);
// refFiles finds the files each rests on.
func keptShape(v Verb, rest []string) ([]string, bool) {
	if v.Writes || v.Stdin || v.Index || v.Bare || v.Login || len(v.Transports) > 0 || v.NoHome || len(rest) == 0 {
		return nil, false
	}
	args := rest[1:]
	switch rest[0] {
	case "for-each-ref":
		return keptForEachRef(args)
	case "rev-list":
		return keptRevList(args)
	case "rev-parse":
		return keptRevParse(args)
	}
	return nil, false
}

func keptForEachRef(args []string) ([]string, bool) {
	refs := []string{}
	format := false
	for _, a := range args {
		if f, ok := strings.CutPrefix(a, "--format="); ok {
			if format || !keptFormat(f) {
				return nil, false
			}
			format = true
			continue
		}
		if !strings.HasPrefix(a, "refs/") || !fullRef(a) {
			return nil, false
		}
		refs = append(refs, a)
	}
	return refs, len(refs) > 0
}

func keptRevList(args []string) ([]string, bool) {
	refs := []string{}
	count, sides := false, false
	for _, a := range args {
		switch {
		case a == "--count" && !count:
			count = true
		case a == "--left-right" && !sides:
			sides = true
		case strings.HasPrefix(a, "-"):
			return nil, false
		default:
			names, ok := revisionNames(a)
			if !ok {
				return nil, false
			}
			refs = append(refs, lookedUp(names)...)
		}
	}
	return refs, count && len(args) > 1
}

func keptRevParse(args []string) ([]string, bool) {
	switch {
	case len(args) == 1 && slices.Contains([]string{"--show-toplevel", "--git-common-dir", "--git-dir", "--absolute-git-dir"}, args[0]):
		return []string{}, true
	case len(args) == 2 && (args[0] == "--symbolic-full-name" || args[0] == "--verify") && keptName(args[1]):
		return lookedUp(args[1:]), true
	}
	return nil, false
}

// keptFolders is HasFolder's in, kept across processes where r is HEAD or a full ref name: the tree
// and folders a commit holds never change, so what cat-file answers rests on the ref alone. A
// short name, which git looks up six ways, and an object name, which may be fetched later, run
// live.
func keptFolders(r Value, in Input) Input {
	if fullRef(r.text) && !describeForm(r.text) {
		in.kept, in.refs = true, lookedUp([]string{r.text})
	}
	return in
}

// lookedUp is the names git looks each revision of names up as (gitrevisions): the name, and the
// name under refs/, refs/tags/, refs/heads/, refs/remotes/, and refs/remotes/ with /HEAD after.
// git finds refs/heads/x as refs/tags/refs/heads/x too, where there is no x, and warns of the
// name on stderr where there are both, so a read rests on all six. A name of hex digits does too:
// git looks up as a ref one that is no object name of the repository's hash, and warns on stderr of
// a ref named as one that is.
func lookedUp(names []string) []string {
	var refs []string
	for _, n := range names {
		refs = append(refs, n, "refs/"+n, "refs/tags/"+n, "refs/heads/"+n, "refs/remotes/"+n, "refs/remotes/"+n+"/HEAD")
	}
	return refs
}

// revisionNames is the names a rev-list revision holds: one name, ^ and a name, or two names
// around .. or ...; false for any other form.
func revisionNames(a string) ([]string, bool) {
	if name, ok := strings.CutPrefix(a, "^"); ok {
		return []string{name}, keptName(name)
	}
	for _, sep := range []string{"...", ".."} {
		if l, r, ok := strings.Cut(a, sep); ok {
			return []string{l, r}, keptName(l) && keptName(r)
		}
	}
	return []string{a}, keptName(a)
}

// keptName is a revision a kept read may name: HEAD, a full ref name, or an object name. A
// rev-list of an object not there fails, and keeps nothing; HasFolder takes no object name
// (keptFolders), since cat-file answers "missing" for one with exit 0, and an object fetched later
// moves no file of the set. A name in git describe's form (describeForm) is none.
func keptName(s string) bool { return !describeForm(s) && (fullRef(s) || checkOID(s) == nil) }

// describeForm is whether s ends in -g and hex digits, as git describe's -<count>-g<abbrev> does:
// where no ref has the name, git takes the digits for an object name, which a fetch may bring.
func describeForm(s string) bool {
	i := strings.LastIndex(s, "-g")
	return i >= 0 && i+2 < len(s) && strings.Trim(s[i+2:], "0123456789abcdefABCDEF") == ""
}

// fullRef is HEAD or a name under refs/ that Rev takes.
func fullRef(s string) bool {
	return checkRev(s) == nil && (s == "HEAD" || strings.HasPrefix(s, "refs/") && s != "refs/")
}

// keptFormat is whether a for-each-ref format reads refs and objects alone: literal text, %% and
// %xx, and atoms of keptAtom.
func keptFormat(f string) bool {
	for i := 0; i < len(f); {
		switch {
		case f[i] != '%':
			i++
		case strings.HasPrefix(f[i:], "%%"):
			i += 2
		case i+2 < len(f) && hexDigit(f[i+1]) && hexDigit(f[i+2]):
			i += 3
		case strings.HasPrefix(f[i:], "%("):
			end := strings.IndexByte(f[i:], ')')
			if end < 0 || !keptAtom(f[i+2:i+end]) {
				return false
			}
			i += end + 1
		default:
			return false
		}
	}
	return true
}

func hexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// keptAtom is whether a for-each-ref atom reads the ref and its objects alone: refname and symref,
// bare or with lstrip= or rstrip= (never :short, which looks at every other ref), and objectname,
// objecttype, objectsize, tree, parent and numparent, bare, and * before objectname or objecttype.
// Any other, worktreepath, upstream, push, HEAD, ahead-behind and if among them, runs live.
func keptAtom(atom string) bool {
	name, mod, hasMod := strings.Cut(atom, ":")
	if deref, ok := strings.CutPrefix(name, "*"); ok {
		return !hasMod && (deref == "objectname" || deref == "objecttype")
	}
	switch name {
	case "refname", "symref":
		if !hasMod {
			return true
		}
		key, n, ok := strings.Cut(mod, "=")
		_, err := strconv.Atoi(n)
		return ok && err == nil && (key == "lstrip" || key == "rstrip")
	case "objectname", "objecttype", "objectsize", "tree", "parent", "numparent":
		return !hasMod
	}
	return false
}

// perWorktree is whether a ref or a for-each-ref prefix lives in a worktree's git dir rather than
// the common dir, as git's files backend keeps them: HEAD, and refs/worktree, refs/bisect and
// refs/rewritten, each folder itself (for-each-ref of one lists a linked worktree's own) and under it.
func perWorktree(name string) bool {
	n := name + "/"
	return name == "HEAD" || strings.HasPrefix(n, "refs/worktree/") || strings.HasPrefix(n, "refs/bisect/") || strings.HasPrefix(n, "refs/rewritten/")
}

// refSet is every file a kept read of refs in the repository of gitDir and common rests on, and
// whether gitrun can say it: the common dir's packed-refs, shallow, objects/info/alternates and
// config, and reftable, each there or not, and each name's files (refFiles). Not known: a reftable
// folder, a config that names another ref storage or a format version gitrun does not know
// (refsByFiles), or a name refFiles cannot follow.
func refSet(gitDir, common string, refs []string) ([]string, bool) {
	set := []string{
		filepath.Join(common, "packed-refs"), filepath.Join(common, "shallow"),
		filepath.Join(common, "objects", "info", "alternates"), filepath.Join(common, "config"),
		filepath.Join(common, "reftable"),
	}
	if _, err := os.Lstat(filepath.Join(common, "reftable")); !errors.Is(err, os.ErrNotExist) {
		return nil, false
	}
	if !refsByFiles(filepath.Join(common, "config")) {
		return nil, false
	}
	for _, name := range refs {
		files, ok := refFiles(gitDir, common, name)
		if !ok {
			return nil, false
		}
		set = append(set, files...)
	}
	slices.Sort(set)
	return slices.Compact(set), true
}

// maxRefFiles is the most files and folders refFiles takes for one read; a read of more runs
// live.
const maxRefFiles = 4096

// refFiles is the loose files a name rests on: its own, in the git dir for a per-worktree name
// and the common dir for the rest, there or not; for a folder, as a for-each-ref prefix names,
// every folder and file under it, so a ref made, moved or removed there moves a folder's or a
// file's print; and for each file, the file of each symbolic ref it leads to, up to maxSymrefs. A
// name of hex digits rests on its own file at the common dir's root, there or not, which git reads
// first for one that is no object name of the repository's hash, in a linked worktree too. A link,
// a file of another kind, a file holding neither an object name nor "ref: " and a full name, or
// more than maxRefFiles in all, is no keep. A name not there as a file is read from packed-refs,
// which refSet holds; the other names git looks a revision up as have their own files (lookedUp).
func refFiles(gitDir, common, name string) ([]string, bool) {
	r := refWalk{gitDir: gitDir, common: common}
	if !r.name(name, 0) {
		return nil, false
	}
	return r.files, true
}

// refWalk is refFiles' walk: the files found so far, in the repository of gitDir and common.
type refWalk struct {
	gitDir, common string
	files          []string
}

// name takes the files name rests on, depth symbolic refs from the name a read gave.
func (r *refWalk) name(name string, depth int) bool {
	if checkOID(name) == nil {
		return r.path(filepath.Join(r.common, name), depth)
	}
	if depth > maxSymrefs || !fullRef(name) {
		return false
	}
	base := r.common
	if perWorktree(name) {
		base = r.gitDir
	}
	return r.path(filepath.Join(base, filepath.FromSlash(name)), depth)
}

// path takes p, a ref's file or a folder of refs, and what it holds.
func (r *refWalk) path(p string, depth int) bool {
	if len(r.files) >= maxRefFiles {
		return false
	}
	r.files = append(r.files, p)
	fi, err := os.Lstat(p)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return true
	case err != nil:
		return false
	case fi.IsDir():
		names, err := os.ReadDir(p)
		if err != nil {
			return false
		}
		for _, e := range names {
			if !r.path(filepath.Join(p, e.Name()), depth) {
				return false
			}
		}
		return true
	case !fi.Mode().IsRegular():
		return false
	}
	text, err := readSmall(p)
	if err != nil {
		return false
	}
	text = strings.TrimSuffix(text, "\n")
	if target, symbolic := strings.CutPrefix(text, "ref: "); symbolic {
		return r.name(target, depth+1)
	}
	return checkOID(text) == nil
}

// refsByFiles is whether the repository config at p keeps refs as files (repoFormat).
func refsByFiles(p string) bool {
	_, files := repoFormat(p)
	return files
}

// repoFormat is, for the repository config at p as git reads it for the repository's format (with
// no include followed), the hex digits of the repository's object names, 64 for an
// extensions.objectFormat of "sha256" under format version 1 and 40 for none, and whether it keeps
// refs as files: a core.repositoryformatversion of 0 or 1, or none, and an extensions.refStorage of
// "files", or none. A config not there is format 0. One that cannot be read, is past
// maxRepoConfig, or names refStorage or objectFormat in a form this reading does not take is
// (0, false): a ref storage or a hash gitrun does not follow is never a kept answer.
func repoFormat(p string) (int, bool) {
	b, err := os.ReadFile(p) //nolint:gosec // G304: the common dir's config, which baseSet found and holds in the set
	switch {
	case errors.Is(err, os.ErrNotExist):
		return 40, true
	case err != nil, len(b) > maxRepoConfig:
		return 0, false
	}
	text := strings.ToLower(string(b))
	vals, section := map[string][]string{}, ""
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			end := strings.IndexByte(line, ']')
			if end < 0 {
				return 0, false
			}
			section, line = strings.TrimSpace(line[1:end]), strings.TrimSpace(line[end+1:])
		}
		key, val, _ := strings.Cut(line, "=")
		k := section + "." + strings.TrimSpace(key)
		vals[k] = append(vals[k], strings.TrimSpace(val))
	}
	return formatOf(text, vals)
}

// formatOf is repoFormat's answer from the config text and the values each section.key of it
// holds. Each refstorage and objectformat the text holds must be one read as a key: a quoted,
// continued or subsectioned spelling is not, and keeps nothing; nor does a hash format 0 does not
// take.
func formatOf(text string, vals map[string][]string) (int, bool) {
	refs, objects := vals["extensions.refstorage"], vals["extensions.objectformat"]
	ok := strings.Count(text, "refstorage") == len(refs) && strings.Count(text, "objectformat") == len(objects) &&
		!slices.ContainsFunc(refs, func(v string) bool { return v != "files" })
	hex, version := 40, "0"
	for _, v := range vals["core.repositoryformatversion"] {
		ok, version = ok && (v == "0" || v == "1"), v
	}
	for _, v := range objects {
		hex = map[string]int{"sha1": 40, "sha256": 64}[v]
		ok = ok && hex != 0
	}
	if !ok || hex != 40 && version != "1" {
		return 0, false
	}
	return hex, true
}
