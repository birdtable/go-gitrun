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
)

// maxIncludes is the most files includedHooks reads for one verb, each include's file once; git
// itself follows includes ten deep.
const maxIncludes = 64

// includedHooks is whether a file that an include.path or includeIf.<condition>.path of the
// configuration names, read as v's run reads it (its Bare, home and account), could name a hook
// for v's git: the file, read as though its condition held, names a hook.<name>.command or
// hook.<name>.event (the key table's UseHook rows), or an include of its own whose file does, or
// cannot be read whole. The read runs in dir, where a condition may not hold that holds for the
// verb's git: clone's includeIf "gitdir:" of the new repository, worktree add's includeIf
// "onbranch:" of the branch it checks out, or "gitdir:" of the new work tree's git dir. So no
// condition is judged: the verb's git may meet every one.
//
// Each path is as git reads it: `~` and `%(prefix)` expanded by git (--type=path), and a relative
// one from the folder of the file that names it. A file is read by gitrun, through its links as
// git reads it, a regular file of at most 64 KiB, and handed to git on stdin, so no path read
// reaches argv; it is read with no include followed, and each include it names is read in turn,
// each file once and 64 files at most. A file that is not there names nothing, as git skips it.
// Anything else that cannot be read is true: an include from no file (a blob's or the command
// line's), a path that is not absolute once read, a file of another kind, one past 64 KiB, one git
// cannot read as a configuration, or a 65th file.
func (g *Git) includedHooks(ctx context.Context, path, dir string, v Verb, in Input) (bool, error) {
	out, err := g.hookRead(ctx, path, dir, verbIncludes(), v, in, nil)
	if silent(err) {
		return false, nil
	}
	if err != nil {
		return true, nil
	}
	files, err := parseIncludes(out, dir)
	if errors.Is(err, errNoFile) {
		return true, nil
	}
	if err != nil {
		return false, &Failed{What: "git config printed what it does not print", Err: err}
	}
	seen := map[string]bool{}
	for len(files) > 0 {
		p := filepath.Clean(files[0])
		files = files[1:]
		if seen[p] {
			continue
		}
		if seen[p] = true; len(seen) > maxIncludes || !filepath.IsAbs(p) {
			return true, nil
		}
		data, err := readConfigFile(p)
		if errors.Is(err, fs.ErrNotExist) || err == nil && len(data) == 0 {
			continue
		}
		if err != nil {
			return true, nil
		}
		out, err := g.hookRead(ctx, path, dir, verbIncluded(), v, in, data)
		if silent(err) {
			continue
		}
		if err != nil {
			return true, nil
		}
		entries, err := parseEntries(out)
		if err != nil {
			return false, &Failed{What: "git config printed what it does not print", Err: err}
		}
		for _, e := range entries {
			if hookKey(e.key) {
				return true, nil
			}
			if isInclude(e.key) {
				files = append(files, from(filepath.Dir(p), e.value))
			}
		}
	}
	return false, nil
}

// hookRead starts read, one of hooksOff's reads, as v's run reads the configuration: its Bare,
// NoAccount and NoHome, and in's Home and Env, with stdin on its stdin.
func (g *Git) hookRead(ctx context.Context, path, dir string, read, v Verb, in Input, stdin []byte) ([]byte, error) {
	read.Bare, read.NoAccount, read.NoHome = v.Bare, v.NoAccount, v.NoHome
	rest, err := fill(read, nil)
	if err != nil {
		return nil, err
	}
	return g.start(ctx, path, dir, read, Input{Home: in.Home, Env: in.Env, Stdin: stdin}, argv(read, Input{}, rest, false))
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

// from is the path p as git reads an include's path in a file of the folder dir: p itself when it
// is absolute, else p from dir.
func from(dir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(dir, p)
}

// errNoFile is an include git read from no file, whose relative path has no folder to start from.
var errNoFile = errors.New("an include from no file")

// parseIncludes reads what config -z --show-origin --get-regexp prints for the include keys: each
// entry an origin, NUL-ended, then the key, a newline and the value, NUL-ended; and answers each
// value as a path from its origin's folder (from), an origin relative to dir as git prints the
// repository's own. An origin that is no file is errNoFile.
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
		files = append(files, from(filepath.Dir(from(dir, origin)), val))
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

// readConfigFile reads the file at p as git reads an included one, through any link: a regular
// file of at most maxConfigFile bytes, or an error; one that is not there matches fs.ErrNotExist.
func readConfigFile(p string) (_ []byte, err error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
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
// its includes followed (--no-includes), each path as git reads it (--type=path), NUL-separated.
// It is off closed, as verbHooks is, and is started as it is.
func verbIncluded() Verb {
	return Verb{
		Name:  "config-included",
		Args:  words("config", "-z", "--no-includes", "--type=path", "--file", "-", "--get-regexp", `^(hook\.|include\.path$|includeif\..+\.path$)`),
		Max:   maxStdout,
		Stdin: true,
	}
}
