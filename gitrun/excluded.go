package gitrun

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Match is what one text leaves out: the files, sorted by path, or Unwritable, when the text cannot
// be written without case.
type Match struct {
	// Files is the paths the text leaves out, each from root: an empty list, not nil, for none, and
	// nil when Unwritable.
	Files []string
	// Unwritable is a text Excluded was asked to match with fold and cannot write in small letters
	// alone: one with a range that mixes capitals with anything else ([A-z], [0-z], [a-Z]), or with a
	// "[" that ends nowhere though a "]" follows it on its line.
	Unwritable bool
}

// Excluded answers, for each of texts in its order, the files of root's index at or below folder
// that git leaves out by that text alone, read as an ignore file standing in folder. folder is ""
// for the whole of root, or a path of the index, with /. The files are what Files(ctx, root, "")
// answers, links among them and submodules not, tracked as they are, and its refusals stand: a
// merge in progress, a root below its top. An error is for every text, with no answer beside it.
//
// git matches, not gitrun: the paths go once, from folder, into the index of a repository of the
// run's own below os.TempDir(), or in WorkIn's folder, removed afterwards, and git ls-files
// --ignored --exclude-from lists it once a text. So nothing is written to root's repository, whose
// own ignore files, info/exclude and configuration have no say, nor has the account's, and a
// repository of SHA-1 or SHA-256 names is answered alike. With no text, or no file at or below
// folder, git matches nothing and that repository is not made; every Match is then an empty list.
//
// Without fold the case is exact, whatever core.ignoreCase says in root or on the disk. With fold an
// ASCII letter is its other case, and no other letter is: the capitals of the paths and of the texts
// are made small before git reads them. It is not git's core.ignoreCase=true, which git 2.56.0 reads
// by halves: under it [R]EADME, READM[E] and \README match neither README nor readme, and [^R]EADME
// matches both. A text that cannot be written so is Unwritable, and the others are answered. Two
// paths that small letters make a file and a folder of one name are an ErrValue.
//
// A path git takes into no index, as git~1 under core.protectNTFS, is a *NotTaken, never a file left
// out of the answer without a word. git names each on stderr, so where those lines pass 4 KiB the
// error is a *Failed matching ErrPastCap instead. A folder that is no path of a tree is ErrBadPath.
func (g *Git) Excluded(ctx context.Context, root, folder string, texts [][]byte, fold bool) ([]Match, error) {
	prefix := ""
	if folder != "" {
		if err := checkTreePath(folder); err != nil {
			return nil, fmt.Errorf("%w: %w", errBadPath, err)
		}
		prefix = folder + "/"
	}
	s, files, err := g.listing(ctx, root, "")
	if err != nil {
		return nil, err
	}
	files = slices.DeleteFunc(files, func(e Entry) bool { return e.Submodule || !strings.HasPrefix(e.Path, prefix) })
	out, written := make([]Match, len(texts)), slices.Clone(texts)
	for i, text := range texts {
		if fold {
			written[i], out[i].Unwritable = foldText(text)
		}
	}
	if len(files) == 0 {
		for i := range out {
			out[i] = Match{Files: []string{}}
		}
		return out, nil
	}
	if !slices.ContainsFunc(out, func(m Match) bool { return !m.Unwritable }) {
		return out, nil
	}
	if err := s.match(ctx, files, prefix, fold, out, written); err != nil {
		return nil, err
	}
	return out, nil
}

// match sets the Files of each of out that is not Unwritable: those of files, each below prefix,
// that git leaves out by the text of written in its place.
func (s *session) match(ctx context.Context, files []Entry, prefix string, fold bool, out []Match, written [][]byte) (err error) {
	info, names, err := matchIndex(files, prefix, fold)
	if err != nil {
		return err
	}
	tmp, err := s.g.tempDir("gitrun-match-")
	if err != nil {
		return fmt.Errorf("gitrun: a folder for the match: %w", err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
	m := &matching{s: &session{g: s.g, path: s.path, dir: tmp}, files: files, names: names}
	if err := m.index(ctx, info); err != nil {
		return err
	}
	for i := range out {
		if out[i].Unwritable {
			continue
		}
		if out[i].Files, err = m.matched(ctx, filepath.Join(tmp, "text"), written[i]); err != nil {
			return err
		}
	}
	return nil
}

// matchObject is the object every path of the match's index names. No object of that name is there,
// and none is read: git matches a path by its name and its mode.
const matchObject = "1111111111111111111111111111111111111111"

// matchConfig is the whole configuration of the match's repository, written over the one git init
// wrote, whose core.ignoreCase is the disk's. It turns off none of git's protections.
const matchConfig = "[core]\n\trepositoryformatversion = 0\n\tbare = false\n\tignorecase = false\n"

// matchIndex is what update-index --index-info reads to set files, each by its path from prefix,
// and those paths in files' order: in small letters with fold. An index holds no path both as a file
// and as a folder, so git would drop one of the two that fold makes alike: an ErrValue.
func matchIndex(files []Entry, prefix string, fold bool) (info []byte, names []string, err error) {
	names = make([]string, len(files))
	in := make(map[string]bool, len(files))
	var b bytes.Buffer
	for i, f := range files {
		names[i] = f.Path[len(prefix):]
		if fold {
			names[i] = small(names[i])
		}
		in[names[i]] = true
		b.WriteString("100644 " + matchObject + "\t" + cQuote(names[i]) + "\n")
	}
	for i, name := range names {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if in[dir] {
				return nil, nil, fmt.Errorf("%w: with letters of either case alike, a folder above %q is a file too", errValue, clip(files[i].Path))
			}
		}
	}
	return b.Bytes(), names, nil
}

// matching is the repository of the run's own that the texts are matched in, the files asked about,
// and the name of each in its index.
type matching struct {
	s     *session
	files []Entry
	names []string
}

// index makes the repository in its folder, with info in its index, and answers a *NotTaken unless git
// then lists every name: update-index leaves out a path it does not take, and exits 0.
func (m *matching) index(ctx context.Context, info []byte) error {
	if _, err := m.s.withHooks(ctx, verbMatchInit(), Input{}); err != nil {
		return answer("git init failed", err)
	}
	if err := os.WriteFile(filepath.Join(m.s.dir, ".git", "config"), []byte(matchConfig), 0o600); err != nil {
		return fmt.Errorf("gitrun: the match's configuration: %w", err)
	}
	if _, err := m.s.withHooks(ctx, verbMatchIndex(), Input{Stdin: info}); err != nil {
		return answer("git update-index failed", err)
	}
	taken, err := m.listed(ctx, verbMatchTaken())
	if err != nil {
		return err
	}
	var missing NotTaken
	for i, f := range m.files {
		if !taken[m.names[i]] {
			missing = NotTaken{Count: missing.Count + 1, First: cmp.Or(missing.First, f.Path)}
		}
	}
	if missing.Count > 0 {
		return &missing
	}
	return nil
}

// matched is the files git leaves out by text, which it reads from the file at name.
func (m *matching) matched(ctx context.Context, name string, text []byte) ([]string, error) {
	if err := os.WriteFile(name, text, 0o600); err != nil {
		return nil, fmt.Errorf("gitrun: a text to match by: %w", err)
	}
	from, err := Path().Value(name)
	if err != nil {
		return nil, err
	}
	left, err := m.listed(ctx, verbMatch(), from)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for i, f := range m.files {
		if left[m.names[i]] {
			out = append(out, f.Path)
		}
	}
	return out, nil
}

// listed is the paths v, a git ls-files of the match's index, prints.
func (m *matching) listed(ctx context.Context, v Verb, vals ...Value) (map[string]bool, error) {
	paths, err := parsed(ctx, m.s, v, "ls-files", parseUntracked, vals...)
	in := make(map[string]bool, len(paths))
	for _, p := range paths {
		in[p] = true
	}
	return in, err
}

// small is s, its ASCII capitals made small.
func small(s string) string {
	b := []byte(s)
	for i, c := range b {
		b[i] = lower(c)
	}
	return string(b)
}

// foldText is text, an ignore file, for paths made small, or nil and true where it cannot be written
// so (Match's Unwritable). Every line keeps its length, and a comment is left as it is.
func foldText(text []byte) (_ []byte, unwritable bool) {
	out := bytes.Clone(text)
	for line := range bytes.SplitSeq(out, []byte("\n")) {
		if !bytes.HasPrefix(line, []byte("#")) && !foldLine(line) {
			return nil, true
		}
	}
	return out, false
}

// foldLine is foldText for one line, in place.
func foldLine(line []byte) bool {
	for i := 0; i < len(line); i++ {
		if line[i] != '[' {
			// a "[" after a backslash opens no set
			if line[i] == '\\' && i+1 < len(line) {
				i++
			}
			line[i] = lower(line[i])
			continue
		}
		end, ok := foldSet(line, i+1)
		if !ok || end == 0 {
			return ok
		}
		i = end
	}
	return true
}

// foldSet makes small the set of line that begins at i, after its "[", read as git's wildmatch.c
// reads one, and answers where its "]" is, 0 for nowhere, where git matches nothing by the line. It
// is false where a range of the set cannot be written in small letters, and where the set ends
// nowhere though a "]" follows. The name of a class stays as it is written, as git knows none with a
// capital in it, but for upper, which is lower.
func foldSet(line []byte, i int) (end int, ok bool) {
	set := line[i:]
	if len(set) > 0 && strings.IndexByte("!^", set[0]) >= 0 {
		i++
	}
	prev := byte(0) // what a "-" would begin a range at; 0 for nothing
	for first := i; i < len(line); i++ {
		if line[i] == ']' && i > first {
			return i, true
		}
		if n := classLen(line[i:]); n > 0 {
			copy(line[i:], bytes.Replace(line[i:i+n], []byte("[:upper:]"), []byte("[:lower:]"), 1))
			i, prev = i+n-1, 0
			continue
		}
		ranged := line[i] == '-' && prev != 0 && i+1 < len(line) && line[i+1] != ']'
		if ranged {
			i++
		}
		if line[i] == '\\' {
			i++
		}
		if i == len(line) {
			break
		}
		if ranged && !rangeFolds(prev, line[i]) {
			return 0, false
		}
		prev, line[i] = line[i], lower(line[i])
		if ranged {
			prev = 0
		}
	}
	return 0, bytes.IndexByte(set, ']') < 0
}

// classLen is the length of the [:name:] b begins with, or 0. As git reads one, it ends at the first
// "]", with a ":" before it; anything else is a "[" of the set.
func classLen(b []byte) int {
	if !bytes.HasPrefix(b, []byte("[:")) {
		return 0
	}
	if n := bytes.IndexByte(b, ']'); n > 2 && b[n-1] == ':' {
		return n + 1
	}
	return 0
}

// rangeFolds is whether the range from lo to hi is of capitals alone or holds none.
func rangeFolds(lo, hi byte) bool {
	if lower(lo) != lo || lower(hi) != hi {
		return lower(lo) != lo && lower(hi) != hi
	}
	return lo > 'Z' || hi < 'A'
}

// The match's verbs, each with no home of the account's and in no repository but the match's own:
// init makes its repository in the folder it runs in, index sets the paths on stdin in its index,
// taken lists them, and match lists those the file at its slot leaves out, both NUL-ended. None
// reads an object.
func verbMatchInit() Verb {
	return Verb{Name: "match-init", Args: words("init", "-q"), Max: maxStdout, Writes: true, NoAccount: true, noRepo: true}
}

func verbMatchIndex() Verb {
	return Verb{Name: "match-index", Args: words("update-index", "--index-info"), Max: maxStdout, Stdin: true, Writes: true, NoAccount: true, noRepo: true}
}

func verbMatchTaken() Verb {
	return Verb{Name: "match-taken", Args: words("ls-files", "-z", "--cached"), Max: maxListing, NoAccount: true, noRepo: true}
}

func verbMatch() Verb {
	args := append(words("ls-files", "-z", "--cached", "--ignored"), Joined("--exclude-from=", Path()))
	return Verb{Name: "match", Args: args, Max: maxListing, NoAccount: true, noRepo: true}
}
