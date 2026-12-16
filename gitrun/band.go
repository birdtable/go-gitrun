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
	"strings"

	"github.com/birdtable/go-files/fileprint"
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
// run in dir with in. It reads the configuration every time as v's run reads it (its Bare, home
// and account): every hook.* key with its value, and every include.path and includeIf.<condition>.path.
// v runs with no more read where it names no hook.<name>.command or hook.<name>.event, a name or
// none, of any value (the key table's UseHook rows, programKeys, which Programs answers from), and
// no include; else the git's version is read, then and not kept (a launcher's file stays as the
// git it starts changes), and v runs on a git before 2.54. On 2.54 and later the file of each
// include, read as though its condition held, and of each include it names, is read too
// (includedHooks); one that cannot be read is refused. Where what is read names a hook, v is a
// *NotReady, HookConfig, unless hookExempt says no hook it names can fire for v. Nothing read
// reaches argv. The reads are off closed, so each is started as it is and no caller's verb of
// their words runs without Writes.
func (g *Git) hooksOff(ctx context.Context, path, dir string, v Verb, in Input) error {
	r := hookReader{g: g, path: path, dir: dir, v: v, in: in}
	raw, err := r.read(ctx, verbHooks(), nil)
	keys, err := configKeys(raw, err)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(keys, func(k []byte) bool { return hookKey(string(k)) || isInclude(string(k)) }) {
		return nil
	}
	found, err := g.readVersion(ctx, path, dir)
	if err != nil || !found.atLeast(2, 54) {
		return err
	}
	entries, err := parseEntries(raw)
	if err != nil {
		return &Failed{What: "git config printed what it does not print", Err: err}
	}
	refused := &NotReady{Reason: HookConfig, Found: found.text}
	hooked := slices.ContainsFunc(entries, func(e configEntry) bool { return hookKey(e.key) })
	if _, ok := hookTable(found, v); hooked && !ok {
		return refused
	}
	if slices.ContainsFunc(entries, func(e configEntry) bool { return isInclude(e.key) }) {
		more, unread, err := r.includedHooks(ctx, entries)
		switch {
		case err != nil:
			return err
		case unread:
			return refused
		}
		entries = append(entries, more...)
		hooked = hooked || slices.ContainsFunc(more, func(e configEntry) bool { return hookKey(e.key) })
	}
	if !hooked || hookExempt(found, v, entries) {
		return nil
	}
	return refused
}

// hookTable is v's row of hookRows (hookRow), and whether hookExempt may read it: only on git 2.56,
// and only where v has a row.
func hookTable(found version, v Verb) ([]string, bool) {
	if found.major != 2 || found.minor != 56 {
		return nil, false
	}
	return hookRow(v)
}

// hookExempt is whether no hook entries name can fire for v on found, where every one of these
// holds; where any does not, a verb whose configuration names a hook is refused, as on 2.54:
//   - found is 2.56, the git CI checks the table on (2.55 has the hook.<event>.enabled switch
//     too, but no CI job runs it) and the last whose githooks(5) and hook.adoc it was read from;
//     2.56 reads that switch, which argv sets false for every event, a second guard;
//   - v's subcommand, in its form, has a row of hookRows (hookRow);
//   - each hook.<name>.event value is one of hookEvents(), exactly, and none is on v's row; an empty
//     one, which empties the name's list in git, is passed over, so the events read are the most
//     git can keep;
//   - each name with a hook.<name>.command has an event;
//   - no key is hook.command or hook.event, with no name, or set with no value, and no name of a
//     key is an event's in any case: hook.<event>.enabled is the event's switch only where no hook
//     takes the event's name, so no such name may stand between the pin and the event.
//
// hook.<name>.enabled lowers no event: a hook on v's row that is switched off is still refused.
func hookExempt(found version, v Verb, entries []configEntry) bool {
	row, ok := hookTable(found, v)
	if !ok {
		return false
	}
	events := hookEvents()
	commands, evented := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		if isInclude(e.key) {
			continue
		}
		if !strings.HasPrefix(e.key, "hook.") {
			return false
		}
		name, field, named := hookName(e.key)
		field = strings.ToLower(field)
		hooks := field == "command" || field == "event"
		switch {
		case !named && hooks, hooks && !e.valued:
			return false
		case !named:
			continue
		case slices.ContainsFunc(events, func(ev string) bool { return strings.EqualFold(ev, name) }):
			return false
		case field == "command":
			commands[name] = true
		case field == "event" && e.value == "":
		case field == "event":
			if !slices.Contains(events, e.value) || slices.Contains(row, e.value) {
				return false
			}
			evented[name] = true
		}
	}
	for name := range commands {
		if !evented[name] {
			return false
		}
	}
	return true
}

// hookName is the name and the last part of key, a key git config prints as hook.*, split at
// its last dot (a name may hold one); named is false for a key of two parts, hook.<field>, and for
// an empty name.
func hookName(key string) (name, field string, named bool) {
	rest := key[len("hook."):]
	dot := strings.LastIndexByte(rest, '.')
	if dot < 0 {
		return "", rest, false
	}
	return rest[:dot], rest[dot+1:], dot > 0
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
	if v, err = g.keptVersion(ctx, path, dir); err == nil {
		g.mu.Lock()
		g.bandPath, g.bandFile, g.found = path, file, v
		g.mu.Unlock()
	}
	return v, err
}

// keptVersion is readVersion's answer, which a Git made with KeepIn keeps in its store on a print of
// the git's file, taken across the read, and answers from there while that file has not moved. The
// file is the path as given: a git that runs another (a shim) is read again when the shim's file
// moves, as the band's own stat is.
func (g *Git) keptVersion(ctx context.Context, path, dir string) (version, error) {
	if g.disk == nil || !keepsConfigs {
		return g.readVersion(ctx, path, dir)
	}
	key := diskKey("version", path)
	if b, ok := g.disk.Get(key); ok && len(b) <= maxStdout {
		if v, err := parseVersion(b); err == nil {
			return v, nil
		}
	}
	look := fileprint.Begin(path)
	out, err := g.own(ctx, path, dir, verbVersion())
	print := look.Take()
	if err != nil {
		return version{}, &Failed{What: "git version could not be read", Err: err}
	}
	v, err := parsedVersion(out)
	if err == nil && print.Settled() {
		// A Put that fails keeps nothing, as runConfig's.
		_ = g.disk.Put(key, out, print)
	}
	return v, err
}

// readVersion reads the version of the git at path, and keeps nothing.
func (g *Git) readVersion(ctx context.Context, path, dir string) (version, error) {
	out, err := g.own(ctx, path, dir, verbVersion())
	if err != nil {
		return version{}, &Failed{What: "git version could not be read", Err: err}
	}
	return parsedVersion(out)
}

// parsedVersion is parseVersion's answer to git version's out, a *Failed where it reads none.
func parsedVersion(out []byte) (version, error) {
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
