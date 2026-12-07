package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/birdtable/go-files/nowait"
)

// maxIncludes is the most files includedHooks reads for one verb, each include's file once; git
// itself follows includes ten deep.
const maxIncludes = 64

// optional starts a path that --type=path does not print where the file it names is not there, and
// that an include reads as it stands, from the folder of the file that names it.
const optional = ":(optional)"

// includedHooks is whether a file that an include.path or includeIf.<condition>.path of the
// configuration names, read as v's run reads it (its Bare, home and account), could name a hook
// for v's git: the file, read as though its condition held, names a hook.<name>.command or
// hook.<name>.event (the key table's UseHook rows), or an include of its own whose file does, or
// cannot be read whole. raw is what verbHooks printed, the includes among it. The read runs in
// dir, where a condition may not hold that holds for the verb's git: clone's includeIf "gitdir:"
// of the new repository, worktree add's includeIf "onbranch:" of the branch it checks out, or
// "gitdir:" of the new work tree's git dir. So no condition is judged: the verb's git may meet
// every one.
//
// Each path is as git reads it: `~` and `%(prefix)` expanded by git (--type=path), and a relative
// one put after the folder of the file that names it, as text, as git joins it. A file is read by
// gitrun through its links, a `..` after a link climbing from where the link leads, as git reads
// it on Unix, a regular file of at most 64 KiB, opened with no wait for a pipe, and handed to git
// on stdin, so no path read reaches argv; it is read with no include followed, and each include it
// names is read in turn, each file once and 64 files at most. A file that is not there names
// nothing, as git skips it. Anything else that cannot be read is true: an include from no file (a
// blob's or the command line's), a path that starts :(optional), or that --type=path does not
// print, a path that is not absolute once read (a Windows path from a drive's current folder,
// C:x, is one), a path whose `..` after a link names another file than its text does, as Windows
// reads it, a file of another kind, one past 64 KiB, one git cannot read as a configuration, or a
// 65th file.
func (r hookReader) includedHooks(ctx context.Context, raw []byte) (bool, error) {
	entries, err := parseEntries(raw)
	if err != nil {
		return false, &Failed{What: "git config printed what it does not print", Err: err}
	}
	n, opt := includes(entries)
	if opt {
		return true, nil
	}
	out, err := r.read(ctx, verbIncludes(), nil)
	if err != nil || len(out) == 0 {
		return true, nil
	}
	files, err := parseIncludes(out, r.dir)
	if errors.Is(err, errNoFile) || err == nil && len(files) != n {
		return true, nil
	}
	if err != nil {
		return false, &Failed{What: "git config printed what it does not print", Err: err}
	}
	seen := map[string]bool{}
	for len(files) > 0 {
		p := files[0]
		files = files[1:]
		if seen[p] {
			continue
		}
		if seen[p] = true; len(seen) > maxIncludes || !filepath.IsAbs(p) {
			return true, nil
		}
		hooked, more, err := r.includedFile(ctx, p)
		if err != nil || hooked {
			return hooked, err
		}
		files = append(files, more...)
	}
	return false, nil
}

// includes is how many of entries are includes, and whether a path of one starts :(optional).
func includes(entries []configEntry) (n int, opt bool) {
	for _, e := range entries {
		if isInclude(e.key) {
			n++
			opt = opt || strings.HasPrefix(e.value, optional)
		}
	}
	return n, opt
}

// includedFile reads the included file at p, an absolute path, as includedHooks says: whether it
// names a hook or cannot be read, and if neither, the paths of the includes it names, each after
// p's folder. A file that is not there, or is empty, names nothing. Its keys are read as written,
// and its include paths a second time as git reads them, where it has any.
func (r hookReader) includedFile(ctx context.Context, p string) (hooked bool, more []string, err error) {
	data, err := readConfigFile(p)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(data) == 0 {
		return false, nil, nil
	}
	if err != nil {
		return true, nil, nil
	}
	out, err := r.read(ctx, verbIncluded(), data)
	if silent(err) {
		return false, nil, nil
	}
	if err != nil {
		return true, nil, nil
	}
	entries, err := parseEntries(out)
	if err != nil {
		return false, nil, &Failed{What: "git config printed what it does not print", Err: err}
	}
	for _, e := range entries {
		if hookKey(e.key) {
			return true, nil, nil
		}
	}
	n, opt := includes(entries)
	if n == 0 || opt {
		return opt, nil, nil
	}
	if out, err = r.read(ctx, verbIncludedPaths(), data); err != nil || len(out) == 0 {
		return true, nil, nil
	}
	if entries, err = parseEntries(out); err != nil {
		return false, nil, &Failed{What: "git config printed what it does not print", Err: err}
	}
	if len(entries) != n {
		return true, nil, nil
	}
	for _, e := range entries {
		more = append(more, from(p, e.value))
	}
	return false, more, nil
}

// hookReader is where hooksOff's reads run and as what: the git at path, in dir, reading the
// configuration as v's run with in reads it.
type hookReader struct {
	g         *Git
	path, dir string
	v         Verb
	in        Input
}

// read starts read, one of hooksOff's reads, as v's run reads the configuration: its Bare,
// NoAccount and NoHome, and in's Home and Env, with stdin on its stdin.
func (r hookReader) read(ctx context.Context, read Verb, stdin []byte) ([]byte, error) {
	read.Bare, read.NoAccount, read.NoHome = r.v.Bare, r.v.NoAccount, r.v.NoHome
	rest, err := fill(read, nil)
	if err != nil {
		return nil, err
	}
	return r.g.start(ctx, r.path, r.dir, read, Input{Home: r.in.Home, Env: r.in.Env, Stdin: stdin}, argv(read, Input{}, rest, false))
}

// hookKey is whether key, as git config prints it, is one of the key table's UseHook rows.
func hookKey(key string) bool {
	row, ok := programUse(key)
	return ok && row.use == UseHook
}

// isInclude is whether key, as git config prints it, is include.path or
// includeif.<condition>.path.
func isInclude(key string) bool {
	return key == "include.path" || strings.HasPrefix(key, "includeif.") && strings.HasSuffix(key, ".path") && len(key) > len("includeif..path")
}

// from is the path p as git reads an include's path in the file at file: p itself where git takes
// it as absolute, else p put after file's folder as text, as git joins it, with nothing cleaned, so
// a `..` after a link climbs from where the link leads when the file is opened.
func from(file, p string) string {
	if gitAbs(p) {
		return p
	}
	return file[:strings.LastIndexAny(file, separators)+1] + p
}

// separators are the characters that end a folder in a path: a slash, and on Windows a backslash.
const separators = "/" + string(filepath.Separator)

// gitAbs is whether git takes p as absolute and reads it as it stands: a path filepath.IsAbs says
// is, and on Windows one from a drive's current folder (C:x) or from the current drive's root (\x),
// which it says are not.
func gitAbs(p string) bool {
	return filepath.IsAbs(p) || filepath.VolumeName(p) != "" || p != "" && os.IsPathSeparator(p[0])
}

// errNoFile is an include git read from no file, whose relative path has no folder to start from.
var errNoFile = errors.New("an include from no file")

// parseIncludes reads what config -z --show-origin --get-regexp prints for the include keys: each
// entry an origin, NUL-ended, then the key, a newline and the value, NUL-ended; and answers each
// value as a path from its origin (from), an origin after dir as git prints the repository's own,
// from the folder it runs in. An origin that is no file is errNoFile.
func parseIncludes(out []byte, dir string) ([]string, error) {
	body, ok := bytes.CutSuffix(out, []byte{0})
	if !ok {
		return nil, errors.New("no NUL ends it")
	}
	parts := strings.Split(string(body), "\x00")
	if len(parts)%2 != 0 {
		return nil, fmt.Errorf("an origin with no entry: %q", clip(parts[len(parts)-1]))
	}
	var files []string
	for i := 0; i < len(parts); i += 2 {
		origin, ok := strings.CutPrefix(parts[i], "file:")
		if !ok {
			return nil, errNoFile
		}
		key, val, ok := strings.Cut(parts[i+1], "\n")
		if !ok || !isInclude(key) {
			return nil, fmt.Errorf("not an include: %q", clip(parts[i+1]))
		}
		if !gitAbs(origin) {
			origin = dir + string(filepath.Separator) + origin
		}
		files = append(files, from(origin, val))
	}
	return files, nil
}

// configEntry is a key and its value as git config -z prints them.
type configEntry struct{ key, value string }

// parseEntries reads what config -z --get-regexp prints: each entry the key, a newline and the
// value, NUL-ended; a key with no value has no newline.
func parseEntries(out []byte) ([]configEntry, error) {
	body, ok := bytes.CutSuffix(out, []byte{0})
	if !ok {
		return nil, errors.New("no NUL ends it")
	}
	var entries []configEntry
	for e := range strings.SplitSeq(string(body), "\x00") {
		key, val, _ := strings.Cut(e, "\n")
		entries = append(entries, configEntry{key, val})
	}
	return entries, nil
}

// readConfigFile reads the file at p, a path as git joins it, as git reads an included one: a
// regular file of at most maxConfigFile bytes, or an error; one that is not there matches
// fs.ErrNotExist. It is opened with no wait for a pipe's other end (go-files' nowait), so a pipe is
// refused at once as no regular file, at the path p's links lead to, where each `..` climbs from
// where the link before it leads, as Unix reads p. Windows reads each `..` of p before any link, as
// filepath.Clean does: where the two name different files, or one is there and the other not, p is
// refused, since either may be the file git reads.
func readConfigFile(p string) (_ []byte, err error) {
	at, err := filepath.EvalSymlinks(p)
	text, terr := filepath.EvalSymlinks(filepath.Clean(p))
	switch {
	case errors.Is(err, fs.ErrNotExist) && errors.Is(terr, fs.ErrNotExist):
		return nil, fmt.Errorf("an included file: %w", err)
	case err != nil || terr != nil || at != text:
		return nil, fmt.Errorf("an included file: %s: %w", p, errTwoReads)
	}
	f, err := nowait.Open(at, os.O_RDONLY, 0)
	if err != nil {
		return nil, fmt.Errorf("an included file: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	fi, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("an included file: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is no regular file", p)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxConfigFile+1))
	if err == nil && len(b) > maxConfigFile {
		err = fmt.Errorf("%s is past %d bytes", p, maxConfigFile)
	}
	return b, err
}

// errTwoReads is an included path that names different files through its links and by its text,
// or that either reading cannot resolve.
var errTwoReads = errors.New("its links and its text name different files, or either cannot be resolved")

// verbIncludes reads every include.path and includeIf.<condition>.path of the configuration, the
// includes git follows followed, each with the file it is read from (--show-origin) and its path
// as git reads it (--type=path), NUL-separated. It is off closed, as verbHooks is, and is started
// as it is.
func verbIncludes() Verb {
	return Verb{
		Name: "config-includes",
		Args: words("config", "-z", "--show-origin", "--type=path", "--get-regexp", `^(include\.path|includeif\..+\.path)$`),
		Max:  maxStdout,
	}
}

// verbIncluded reads the hook keys and the include paths of the file on stdin (--file -), none of
// its includes followed (--no-includes), each value as written, NUL-separated. It is off closed, as
// verbHooks is, and is started as it is.
func verbIncluded() Verb {
	return Verb{
		Name:  "config-included",
		Args:  words("config", "-z", "--no-includes", "--file", "-", "--get-regexp", `^(hook\.|include\.path$|includeif\..+\.path$)`),
		Max:   maxStdout,
		Stdin: true,
	}
}

// verbIncludedPaths reads the include paths of the file on stdin as verbIncluded does, each as git
// reads it (--type=path). It is off closed, as verbHooks is, and is started as it is.
func verbIncludedPaths() Verb {
	return Verb{
		Name:  "config-included-paths",
		Args:  words("config", "-z", "--no-includes", "--type=path", "--file", "-", "--get-regexp", `^(include\.path|includeif\..+\.path)$`),
		Max:   maxStdout,
		Stdin: true,
	}
}
