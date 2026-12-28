package gitrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/go-files/confine"
)

// TreeOf answers the full name of the tree of every file under folder, written into root's
// object store: a regular file as 100644, or 100755 where its owner may run it, and a link as a
// link, its target as os.Readlink reads it, with / for each separator. folder's own name is not
// in the tree. A folder holding no file is in no tree, as in git. On Windows every regular file is
// 100644: the system keeps no bit git reads.
//
// Every file is in the tree, whatever an ignore rule or an attribute says: each is hashed as its
// bytes are, by git hash-object -w --no-filters, so no end-of-line conversion, clean filter or LFS
// program runs. git hashes a copy TreeOf makes below os.TempDir(), or in WorkIn's folder, of each
// regular file, read through a handle that opens no link, and of each link's target. A file that is
// not, when TreeOf reads it, the regular file its walk saw, as when it or a folder above it was
// swapped for a link, is an ErrValue. The tree is written by git update-index --index-info and git
// write-tree into a temporary index of TreeOf's own beside the copies, removed afterwards with them,
// so root's index, work tree, HEAD and refs are as they were. update-index and write-tree fire
// post-index-change, so they run as gitrun's own Writes verbs with an empty hooks folder and the
// hook read; as every index write, they are a *NotReady, FilterConfig, when the repository's own
// configuration defines a clean, smudge or process filter.
//
// A name git reads as .git on any system, by its NTFS or its HFS+ rules, anywhere under folder, is
// ErrGitPath, and so is a link named as git reads .gitmodules, .gitattributes or .gitignore: .GIT,
// git~1, ".git. " and .g<U+200C>it among them, on Linux, macOS and Windows alike, and each piece
// of a name after a backslash too, a\.git among them, as git's fsck reads them. TreeOf reads the
// names itself, by git's rules (dotGit, dotGitLink), because git's own check, core.protectHFS, is
// on by default only on macOS. A folder that is not an absolute, clean path of a folder, not itself
// a link, is an ErrValue, as is anything under it that is neither a folder, a regular file nor a
// link. Each of these starts nothing.
func (g *Git) TreeOf(ctx context.Context, root, folder string) (_ string, err error) {
	if err := checkPath(folder); err != nil {
		return "", fmt.Errorf("%w: the folder: %w", errValue, err)
	}
	fi, err := os.Lstat(folder)
	if err != nil {
		return "", fmt.Errorf("%w: the folder: %w", errValue, err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%w: %q is not a folder: %v", errValue, clip(folder), fi.Mode().Type())
	}
	files, err := treeFiles(folder)
	if err != nil {
		return "", err
	}
	if g.walked != nil {
		g.walked(folder)
	}
	tmp, err := g.tempDir("gitrun-tree-")
	if err != nil {
		return "", fmt.Errorf("gitrun: a folder for the tree's index: %w", err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
	srcs, err := treeCopies(tmp, folder, files)
	if err != nil {
		return "", err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return "", err
	}
	ids, err := s.treeBlobs(ctx, srcs)
	if err != nil {
		return "", err
	}
	index, err := Path().Value(filepath.Join(tmp, "index"))
	if err != nil {
		return "", err
	}
	var info strings.Builder
	for i, f := range files {
		info.WriteString(f.mode + " " + ids[i].text + "\t" + cQuote(f.path) + "\n")
	}
	if _, err := s.withHooks(ctx, verbIndexInfo(), Input{Stdin: []byte(info.String()), Index: index}); err != nil {
		return "", answer("git update-index failed", err)
	}
	out, err := s.withHooks(ctx, verbWriteTree(true), Input{Index: index})
	if err != nil {
		return "", answer("git write-tree failed", err)
	}
	id, err := parseOIDLine(out)
	if err != nil {
		return "", &Failed{What: "git write-tree printed what it does not print", Err: err}
	}
	return id.text, nil
}

// treeCopies writes into tmp a copy of the bytes of each of files, a link's target as the walk read
// it, and answers the copies' paths in files' order. A regular file is opened by its name below
// folder through go-files' confine.Open, which follows no link at any part of the name and never
// waits on a FIFO, and its handle is held to the file the walk saw: one that is a link now, under a
// folder that is one now, no regular file, or another file than the walk's, as when another file
// was renamed over it, is an ErrValue.
func treeCopies(tmp, folder string, files []treeFile) (_ []string, err error) {
	from, err := os.OpenRoot(folder)
	if err != nil {
		return nil, fmt.Errorf("%w: the folder: %w", errValue, err)
	}
	defer func() { err = errors.Join(err, from.Close()) }()
	to, err := os.OpenRoot(tmp)
	if err != nil {
		return nil, fmt.Errorf("gitrun: the copies' folder: %w", err)
	}
	defer func() { err = errors.Join(err, to.Close()) }()
	srcs := make([]string, len(files))
	for i, f := range files {
		name := "blob" + strconv.Itoa(i)
		srcs[i] = filepath.Join(tmp, name)
		if f.mode == "120000" {
			if err := to.WriteFile(name, []byte(f.link), 0o600); err != nil {
				return nil, fmt.Errorf("gitrun: a copy of a link's target: %w", err)
			}
			continue
		}
		if err := copySeen(to, name, from, f); err != nil {
			return nil, err
		}
	}
	return srcs, nil
}

// copySeen copies the bytes of f, a regular file of the walk's, from its name in from to name in to,
// through a handle held to the file the walk saw.
func copySeen(to *os.Root, name string, from *os.Root, f treeFile) (err error) {
	in, err := confine.Open(from, filepath.FromSlash(f.path), os.O_RDONLY, 0)
	if err != nil {
		return fmt.Errorf("%w: %q, which the folder held: %w", errValue, clip(f.path), err)
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	fi, err := in.Stat()
	if err != nil {
		return fmt.Errorf("%w: %q: %w", errValue, clip(f.path), err)
	}
	if !fi.Mode().IsRegular() || !os.SameFile(fi, f.seen) {
		return fmt.Errorf("%w: %q is not the regular file the folder held when TreeOf read it", errValue, clip(f.path))
	}
	out, err := to.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("gitrun: a copy of a file: %w", err)
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err != nil {
		return fmt.Errorf("gitrun: a copy of %q: %w", clip(f.path), err)
	}
	return nil
}

// treeBlobs writes the bytes of each file of srcs, TreeOf's copies, into the object store by git
// hash-object, and answers their names in srcs' order.
func (s *session) treeBlobs(ctx context.Context, srcs []string) ([]Value, error) {
	if len(srcs) == 0 {
		return nil, nil
	}
	var names strings.Builder
	for _, src := range srcs {
		names.WriteString(cQuote(src) + "\n")
	}
	raw, err := s.withHooks(ctx, verbTreeBlobs(), Input{Stdin: []byte(names.String())})
	if err != nil {
		return nil, answer("git hash-object failed", err)
	}
	ids, err := parseWork(raw, len(srcs))
	if err != nil {
		return nil, &Failed{What: "git hash-object printed what it does not print", Err: err}
	}
	return ids, nil
}

// treeFile is one file of TreeOf's: its path below the folder, with /, its mode, and for a regular
// file what the walk saw of it, or for a link its target.
type treeFile struct {
	path, mode, link string
	seen             fs.FileInfo
}

// treeFiles is every regular file and link under folder, TreeOf's: ErrGitPath for a name dotGit
// reads as .git, or a link's that dotGitLink does, and an ErrValue for anything else that is not a
// folder.
func treeFiles(folder string) ([]treeFile, error) {
	var files []treeFile
	var bad error
	walked := filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			bad = fmt.Errorf("%w: the folder: %w", errValue, err)
			return fs.SkipAll
		}
		if p == folder {
			return nil
		}
		f, err := treeEntry(folder, p, d)
		if err != nil {
			bad = err
			return fs.SkipAll
		}
		if f.mode != "" {
			files = append(files, f)
		}
		return nil
	})
	if bad == nil && walked != nil {
		bad = fmt.Errorf("%w: the folder: %w", errValue, walked)
	}
	return files, bad
}

// treeEntry is treeFiles' reading of p, one name under folder: its treeFile, with no mode for a
// folder, or its refusal.
func treeEntry(folder, p string, d fs.DirEntry) (treeFile, error) {
	rel, err := filepath.Rel(folder, p)
	if err != nil {
		return treeFile{}, fmt.Errorf("%w: the folder: %w", errValue, err)
	}
	rel = filepath.ToSlash(rel)
	if anyPiece(d.Name(), dotGit) {
		return treeFile{}, fmt.Errorf("%w: %q", errGitPath, clip(rel))
	}
	switch t := d.Type(); {
	case t.IsDir():
		return treeFile{}, nil
	case t&fs.ModeSymlink != 0:
		if anyPiece(d.Name(), dotGitLink) {
			return treeFile{}, fmt.Errorf("%w: %q is a link", errGitPath, clip(rel))
		}
		target, err := os.Readlink(p)
		if err != nil {
			return treeFile{}, fmt.Errorf("%w: %q: %w", errValue, clip(rel), err)
		}
		return treeFile{path: rel, mode: "120000", link: filepath.ToSlash(target)}, nil
	case t.IsRegular():
		fi, err := d.Info()
		if err != nil {
			return treeFile{}, fmt.Errorf("%w: %q: %w", errValue, clip(rel), err)
		}
		// On Windows a FileInfo of a listing may read the file's identity by its path only when
		// it is first compared; comparing it here reads it during the walk.
		os.SameFile(fi, fi)
		return treeFile{path: rel, mode: blobMode(fi), seen: fi}, nil
	}
	return treeFile{}, fmt.Errorf("%w: %q is a %v, which a tree does not hold", errValue, clip(rel), d.Type())
}

// anyPiece is whether is holds for name or for any piece of it split at a backslash, as git's
// fsck_tree reads a tree entry's name, since NTFS reads a backslash as a separator: a\.git is
// .git below a there.
func anyPiece(name string, is func(string) bool) bool {
	if is(name) {
		return true
	}
	for piece := range strings.SplitSeq(name, `\`) {
		if is(piece) {
			return true
		}
	}
	return false
}

// dotGit is whether git reads name, one component of a path, as .git on some system: by its own
// check (verify_dotfile, any case), by NTFS's rules (is_ntfs_dotgit: .git or git~1, then spaces
// and periods, to the end, a separator or a colon) or by HFS+'s (is_hfs_dotgit: .git in any case
// with the code points HFS+ ignores anywhere in it).
func dotGit(name string) bool {
	return strings.EqualFold(name, ".git") || ntfsDotGit(name) || hfsDot(name, "git")
}

// dotGitLink is whether git refuses name as a link's, one component of a path: a name NTFS's or
// HFS+'s rules read as .gitmodules, .gitattributes or .gitignore (is_ntfs_dotgitmodules and the
// rest), whose link git would follow out of the work tree.
func dotGitLink(name string) bool {
	for _, n := range []struct{ name, short string }{
		{"gitmodules", "gi7eba"}, {"gitattributes", "gi7d29"}, {"gitignore", "gi250a"},
	} {
		if hfsDot(name, n.name) || ntfsDot(name, n.name, n.short) {
			return true
		}
	}
	return false
}

// byteAt is s[i], or 0 past its end, as C reads a string's NUL.
func byteAt(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return 0
}

// ntfsDotGit is git's is_ntfs_dotgit: .git or git~1, in any case, followed by nothing, a / or \,
// or a colon, after any spaces and periods.
func ntfsDotGit(name string) bool {
	var i int
	switch {
	case len(name) >= 4 && name[0] == '.' && strings.EqualFold(name[1:4], "git"):
		i = 4
	case len(name) >= 5 && strings.EqualFold(name[:3], "git") && name[3:5] == "~1":
		i = 5
	default:
		return false
	}
	for ; ; i++ {
		switch c := byteAt(name, i); {
		case c == 0 || c == '/' || c == '\\' || c == ':':
			return true
		case c != '.' && c != ' ':
			return false
		}
	}
}

// ntfsDot is git's is_ntfs_dot_generic for dotgit, a name with no dot, and short, its 8.3 short
// name's six-character prefix: "."+dotgit, its first six characters and ~1 to ~4, or a short name
// of short's, each in any case and followed by nothing or a colon after any spaces and periods.
func ntfsDot(name, dotgit, short string) bool {
	if len(name) > len(dotgit) && name[0] == '.' && strings.EqualFold(name[1:1+len(dotgit)], dotgit) {
		return ntfsRest(name, len(dotgit)+1)
	}
	if len(name) >= 8 && strings.EqualFold(name[:6], dotgit[:6]) && name[6] == '~' && name[7] >= '1' && name[7] <= '4' {
		return ntfsRest(name, 8)
	}
	i, ok := ntfsShort(name, short)
	return ok && ntfsRest(name, i)
}

// ntfsRest is whether name from its byte i on is nothing or a colon, after any spaces and periods.
func ntfsRest(name string, i int) bool {
	for ; ; i++ {
		switch c := byteAt(name, i); {
		case c == 0 || c == ':':
			return true
		case c != ' ' && c != '.':
			return false
		}
	}
}

// ntfsShort is whether name's first eight bytes are a short name of short's, as is_ntfs_dot_generic
// reads one: up to six of short's characters in any case, then ~ and a digit from 1, then digits;
// and the index past them.
func ntfsShort(name, short string) (int, bool) {
	tilde := false
	i := 0
	for ; i < 8; i++ {
		c := byteAt(name, i)
		switch {
		case c == 0:
			return i, false
		case tilde:
			if c < '0' || c > '9' {
				return i, false
			}
		case c == '~':
			i++
			if c := byteAt(name, i); c < '1' || c > '9' {
				return i, false
			}
			tilde = true
		case i >= 6, c&0x80 != 0:
			return i, false
		case lower(c) != short[i]:
			return i, false
		}
	}
	return i, true
}

// lower is c in lower case, for ASCII.
func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// hfsDot is git's is_hfs_dot_generic: "."+needle, needle ASCII in lower case, read as HFS+ reads
// it, each character in any case and the code points it ignores (hfsIgnored) skipped anywhere, then
// nothing or a separator. A sequence that is not UTF-8 ends the name, as it does git's reading.
func hfsDot(name, needle string) bool {
	next := func() rune {
		for {
			if name == "" {
				return 0
			}
			r, n := utf8.DecodeRuneInString(name)
			if r == utf8.RuneError && n <= 1 {
				name = ""
				return 0
			}
			name = name[n:]
			if !hfsIgnored(r) {
				return r
			}
		}
	}
	if next() != '.' {
		return false
	}
	for i := 0; i < len(needle); i++ {
		r := next()
		if r > 127 || unicode.ToLower(r) != rune(needle[i]) {
			return false
		}
	}
	r := next()
	return r == 0 || r == '/' || r == '\\'
}

// hfsIgnored is whether HFS+ ignores r in a name, as git's next_hfs_char lists them.
func hfsIgnored(r rune) bool {
	return (r >= 0x200c && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x206a && r <= 0x206f) || r == 0xfeff
}

// cQuote is s in double quotes as git's unquote_c_style reads it back: a double quote and a
// backslash after a backslash, and every other byte below a space, and DEL, as a backslash and
// three octal digits; any other byte, UTF-8's among them, as it is.
func cQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < ' ' || c == 0x7f:
			fmt.Fprintf(&b, "\\%03o", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}
