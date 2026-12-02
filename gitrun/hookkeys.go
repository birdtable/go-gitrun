package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/go-files/confine"
)

// maxConfigFile is the cap of the configuration file HookKeys reads: a person's global file, or
// one written for a run, is a few hundred lines.
const maxConfigFile = 64 << 10

// HookKeys answers each key of the configuration file at path that names a hook git runs, or
// brings in another file that can: hook.<name>.<variable>, include.<variable> and
// includeIf.<condition>.<variable>, as git config --name-only prints them (the section and the
// variable in lower case, a subsection as written), in the file's order, once for each time the
// file sets it, and none, an empty list, for a file that sets none of them. No include is followed:
// an include key is answered, and the file it names is not read, so a file that holds one cannot
// be read whole by this read, and a caller that must know every key refuses it.
//
// gitrun reads the file itself, through a root at its folder, as a regular file of at most 64 KiB
// reached through no link at its name (go-files' confine.ReadCapped), and hands git its bytes on
// stdin (--file -): the path never reaches git's argv. git runs in an empty folder made for the
// run, so no repository is read. A path that is not absolute and clean is an error, and a missing
// file a *fs.PathError matching fs.ErrNotExist; a link, a file of another kind, one past the cap,
// or one git cannot read as a configuration, is a *Failed; so is a key holding a control character
// or one git does not print for this read.
func (g *Git) HookKeys(ctx context.Context, path string) (_ []string, err error) {
	if err := checkPath(path); err != nil {
		return nil, fmt.Errorf("the file: %w", err)
	}
	data, err := readConfigFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err != nil {
		return nil, &Failed{What: "the configuration file could not be read", Err: err}
	}
	dir, err := os.MkdirTemp("", "gitrun-config-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.Remove(dir)) }()
	s, err := g.open(ctx, dir, false)
	if err != nil {
		return nil, err
	}
	out, err := s.run(ctx, verbHookKeys(), Input{Stdin: data})
	if silent(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, answer("git config could not read the file", err)
	}
	keys, err := parseHookKeys(out)
	if err != nil {
		return nil, &Failed{What: "git config printed what it does not print", Err: err}
	}
	return keys, nil
}

// readConfigFile reads the file at p, a regular file no larger than the cap, through a root at its
// folder, so no link at its name is followed.
func readConfigFile(p string) (_ []byte, err error) {
	r, err := os.OpenRoot(filepath.Dir(p))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, r.Close()) }()
	return confine.ReadCapped(r, filepath.Base(p), maxConfigFile)
}

// hookSections is the sections whose keys HookKeys answers, each with its dot, as git prints them.
func hookSections() []string { return []string{"hook.", "include.", "includeif."} }

// verbHookKeys prints the name of each key of the configuration on stdin (--file -) whose section
// is hook, include or includeIf, NUL-ended, in the file's order, and no value (--name-only). No
// include is followed (--no-includes). It is one of the closed verbs: no caller's config runs
// without Writes but these.
func verbHookKeys() Verb {
	return Verb{
		Name:  "config-hook-keys",
		Args:  words("config", "-z", "--no-includes", "--name-only", "--file", "-", "--get-regexp", `^(hook|include|includeif)\.`),
		Max:   maxListing,
		Stdin: true,
	}
}

// parseHookKeys reads what config -z --name-only --get-regexp prints: each key ended by a NUL. A
// key that is empty, not UTF-8, holds a control character, or is of a section the read does not
// ask for, is an error, as is output not ended by a NUL.
func parseHookKeys(out []byte) ([]string, error) {
	keys := []string{}
	if len(out) == 0 {
		return keys, nil
	}
	body, ok := bytes.CutSuffix(out, []byte{0})
	if !ok {
		return nil, fmt.Errorf("a key not ended by a NUL: %q", clip(string(out)))
	}
	for k := range strings.SplitSeq(string(body), "\x00") {
		switch {
		case !utf8.ValidString(k):
			return nil, fmt.Errorf("a key that is not UTF-8: %q", clip(k))
		case strings.ContainsFunc(k, unicode.IsControl):
			return nil, fmt.Errorf("a key holding a control character: %q", clip(k))
		case !hookSection(k):
			return nil, fmt.Errorf("a key the read does not ask for: %q", clip(k))
		}
		keys = append(keys, k)
	}
	return keys, nil
}

// hookSection is whether k is of one of hookSections, with a variable or more past its dot.
func hookSection(k string) bool {
	for _, s := range hookSections() {
		if rest, ok := strings.CutPrefix(k, s); ok && rest != "" && !strings.HasSuffix(rest, ".") {
			return true
		}
	}
	return false
}
