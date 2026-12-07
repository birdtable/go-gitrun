package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
)

// band is what a git's version allows a verb that reads objects.
type band int

const (
	// bandOld is a git before 2.38, which has no ls-files --format: no verb that reads objects runs.
	bandOld band = iota + 1
	// bandPartial is a git from 2.38 to 2.43, which has no --no-lazy-fetch: a verb that reads
	// objects runs only in a repository that names no promisor remote.
	bandPartial
	// bandNoLazy is a git from 2.44 on: every verb that reads objects runs with --no-lazy-fetch.
	bandNoLazy
)

// version is a git's version as it prints it.
type version struct {
	major, minor, patch int
	text                string
}

func (v version) atLeast(major, minor int) bool {
	return v.major > major || v.major == major && v.minor >= minor
}

// bandOf is the band of v.
func bandOf(v version) band {
	switch {
	case !v.atLeast(2, 38):
		return bandOld
	case !v.atLeast(2, 44):
		return bandPartial
	}
	return bandNoLazy
}

// versionLine is the whole of what `git version` prints: three numbers, none with a leading zero,
// and only the suffixes of a release candidate, a Windows build or Apple's.
var versionLine = regexp.MustCompile(`^git version (0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})((?:\.rc[0-9]{1,3})?(?:\.windows\.[0-9]{1,4})?(?: \(Apple Git-[0-9]{1,6}\))?)\n$`)

// parseVersion reads what `git version` prints, strictly: anything else is an error.
func parseVersion(out []byte) (version, error) {
	m := versionLine.FindSubmatch(out)
	if m == nil {
		return version{}, fmt.Errorf("git version printed %q, which is no version", clip(string(out)))
	}
	var n [3]int
	for i := range n {
		v, err := strconv.Atoi(string(m[i+1]))
		if err != nil {
			return version{}, err
		}
		n[i] = v
	}
	return version{major: n[0], minor: n[1], patch: n[2], text: fmt.Sprintf("%d.%d.%d%s", n[0], n[1], n[2], m[4])}, nil
}

// Ready is nil when a verb that reads objects may run in root, an absolute, clean path of this
// system: not on a git before 2.38 (a *NotReady, TooOld), and on one before 2.44 not in a
// repository whose configuration or the account's names a promisor remote, since such a git would
// fetch a missing object from it (a *NotReady, PartialClone). Ready reads root as a verb without
// Bare does, so a bare repository's configuration is not read there; Run's own check for a Bare
// verb reads it with GIT_DIR at the folder, and answers PartialClone for a promisor it names. The
// version is kept for the path and its file, read again when the file changes; a Writes verb's
// hook read keeps none (Run). A run that fails is a *Failed; a WithCheck error is answered as it
// is.
func (g *Git) Ready(ctx context.Context, root string) error {
	if err := checkPath(root); err != nil {
		return fmt.Errorf("the root: %w", err)
	}
	path, err := g.program(ctx)
	if err != nil {
		return err
	}
	_, err = g.ready(ctx, path, root, false)
	return err
}

// hooksOff is nil when the git at path runs no hook a configuration names for v, a Writes verb
// run in dir with in: the configuration, read every time as v's run reads it (its Bare, home and
// account), names no hook.<name>.command or hook.<name>.event, a name or none, of any value (the
// key table's UseHook rows, programKeys, which Programs answers from); or the git, by a version
// read then and not kept (a launcher's file stays as the git it starts changes), is before 2.54.
// The same read lists the configuration's include.path and includeIf.<condition>.path keys; where
// there is one, on 2.54 and later, the file of each, read as though its condition held, names no
// hook and can be read (includedHooks), or the verb is refused as for a hook key. Nothing read
// reaches argv. The reads are off closed, so each is started as it is and no caller's verb of
// their words runs without Writes.
func (g *Git) hooksOff(ctx context.Context, path, dir string, v Verb, in Input) error {
	r := hookReader{g: g, path: path, dir: dir, v: v, in: in}
	raw, err := r.read(ctx, verbHooks(), nil)
	keys, err := configKeys(raw, err)
	if err != nil {
		return err
	}
	hooked, includes := false, false
	for _, key := range keys {
		hooked = hooked || hookKey(string(key))
		includes = includes || isInclude(string(key))
	}
	if !hooked && !includes {
		return nil
	}
	found, err := g.readVersion(ctx, path, dir)
	if err != nil || !found.atLeast(2, 54) {
		return err
	}
	if !hooked {
		if hooked, err = r.includedHooks(ctx, raw); err != nil || !hooked {
			return err
		}
	}
	return &NotReady{Reason: HookConfig, Found: found.text}
}

// configKeys is the key of each entry a git config -z --get-regexp read printed, out, and ended
// with err: none when git exits 1 saying nothing, as it does when no key matches.
func configKeys(out []byte, err error) ([][]byte, error) {
	if ex, ok := errors.AsType[*Exited](err); ok && ex.Code == 1 && len(ex.Stderr) == 0 {
		return nil, nil
	}
	if err != nil {
		return nil, &Failed{What: "git config could not be read", Err: err}
	}
	entries, ok := bytes.CutSuffix(out, []byte{0})
	if !ok {
		return nil, &Failed{What: "git config printed what it does not print", Err: errors.New("no NUL ends it")}
	}
	var keys [][]byte
	for e := range bytes.SplitSeq(entries, []byte{0}) {
		keys = append(keys, bytes.SplitN(e, []byte{'\n'}, 2)[0])
	}
	return keys, nil
}

// ready is the band of the git at path, when it allows a verb that reads objects in dir; bare is
// the verb's Bare, which the promisor read takes, so it reads a bare repository's configuration.
func (g *Git) ready(ctx context.Context, path, dir string, bare bool) (band, error) {
	v, err := g.version(ctx, path, dir)
	if err != nil {
		return 0, err
	}
	switch b := bandOf(v); b {
	case bandOld:
		return b, &NotReady{Reason: TooOld, Found: v.text}
	case bandPartial:
		return b, g.noPromisor(ctx, path, dir, v, bare)
	case bandNoLazy:
		// --no-lazy-fetch holds a promisor off, so the configuration is not read.
	}
	return bandNoLazy, nil
}

// fileFixes is the first release of each line of git from 2.39 to 2.45 with the fix FileTransport
// needs, as git's Documentation/RelNotes for that release gives it, and fileFixedIn reads it so.
// 2.46 and later have it from their first release, and 2.38 in none.
const fileFixes = "2.39.4, 2.40.2, 2.41.1, 2.42.2, 2.43.4, 2.44.1, 2.45.1"

// fileFixedIn is whether v has the fix FileTransport needs.
func fileFixedIn(v version) bool {
	if v.major != 2 || v.minor >= 46 {
		return v.major >= 2
	}
	switch v.minor {
	case 39, 43:
		return v.patch >= 4
	case 40, 42:
		return v.patch >= 2
	case 41, 44, 45:
		return v.patch >= 1
	}
	return false
}

// fileReady is nil unless v's Transports names file, which lets git fetch from a repository on
// this system, and the git at path, by its version as Ready keeps it, lacks the fix for such a
// fetch: then a *NotReady, FileTransport. It keys on the transport, not on the remote's words, as
// GIT_ALLOW_PROTOCOL does: a remote's name, or a url.<base>.insteadOf the repository sets, can
// make any remote a local path.
func (g *Git) fileReady(ctx context.Context, path, dir string, v Verb) error {
	if !slices.Contains(v.Transports, "file") {
		return nil
	}
	found, err := g.version(ctx, path, dir)
	if err != nil {
		return err
	}
	if !fileFixedIn(found) {
		return &NotReady{Reason: FileTransport, Found: found.text}
	}
	return nil
}

// version is the version of the git at path, read once for the path last read and its file as
// stat'ed before the read, so a git upgraded in place is read again, as is a file not stat'ed. Two
// runs that find it unread may both read it; each reads the same.
func (g *Git) version(ctx context.Context, path, dir string) (version, error) {
	file, err := os.Stat(path)
	g.mu.Lock()
	known, v := err == nil && g.bandPath == path && sameFile(file, g.bandFile), g.found
	g.mu.Unlock()
	if known {
		return v, nil
	}
	if v, err = g.readVersion(ctx, path, dir); err == nil {
		g.mu.Lock()
		g.bandPath, g.bandFile, g.found = path, file, v
		g.mu.Unlock()
	}
	return v, err
}

// readVersion reads the version of the git at path, and keeps nothing.
func (g *Git) readVersion(ctx context.Context, path, dir string) (version, error) {
	out, err := g.own(ctx, path, dir, verbVersion())
	if err != nil {
		return version{}, &Failed{What: "git version could not be read", Err: err}
	}
	v, err := parseVersion(out)
	if err != nil {
		return version{}, &Failed{What: "git version printed what it does not print", Err: err}
	}
	return v, nil
}

// sameFile is whether now and before are one file unchanged: the same file, size and modification
// time. A file not stat'ed, now or before, is never the same: os.SameFile answers false for nil.
func sameFile(now, before os.FileInfo) bool {
	return os.SameFile(now, before) && now.Size() == before.Size() && now.ModTime().Equal(before.ModTime())
}

// noPromisor is nil when the repository's configuration and the account's name no promisor remote,
// read with GIT_DIR at dir when bare:
// neither extensions.partialclone, nor any remote.<name>.promisor or remote.<name>.partialclonefilter
// (git takes a remote with a filter for a promisor), whatever its value.
func (g *Git) noPromisor(ctx context.Context, path, dir string, v version, bare bool) error {
	read := verbPromisor()
	read.Bare = bare
	keys, err := configKeys(g.own(ctx, path, dir, read))
	if err == nil && len(keys) > 0 {
		return &NotReady{Reason: PartialClone, Found: v.text}
	}
	return err
}

// verbVersion reads git's version.
func verbVersion() Verb {
	return Verb{Name: "version", Args: words("version"), Max: maxStdout}
}

// verbHooks reads every hook.* key of the configuration, and every include.path and
// includeIf.<condition>.path, NUL-separated as verbPromisor's are.
func verbHooks() Verb {
	return Verb{Name: "config-hooks", Args: words("config", "-z", "--get-regexp", `^(hook\.|include\.path$|includeif\..+\.path$)`), Max: maxStdout}
}

// verbPromisor reads whether the repository fetches a missing object from a promisor remote,
// NUL-separated (-z), so a value holds no line that reads as another key.
func verbPromisor() Verb {
	return Verb{
		Name: "config-promisor",
		Args: words("config", "-z", "--get-regexp", `^(extensions\.partialclone|remote\..+\.(promisor|partialclonefilter))$`),
		Max:  maxStdout,
	}
}
