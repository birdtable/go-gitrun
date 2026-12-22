package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/fileprint"
	"github.com/birdtable/go-files/nowait"
	"github.com/birdtable/go-proc/proc"
)

// maxConfigs is how many configuration reads a Git keeps, and how many read sets: a Status keeps
// five reads for its root, a fetch two, each under the run's environment.
const maxConfigs = 256

// maxGitFile is the most of a .git file or a commondir file read: each holds one path.
const maxGitFile = 4 << 10

// keptRun is what a configuration read's run gave, as proc gave it, and the print of the files it
// was read from.
type keptRun struct {
	res   proc.Result
	print fileprint.Print
}

// keptSet is the files a configuration read in a folder reads, and the print they were found by.
type keptSet struct {
	paths []string
	print fileprint.Print
}

// configs is the configuration reads a Git keeps, and the read sets they rest on. Each locks
// itself.
type configs struct {
	runs *cache[keptRun]
	sets *cache[keptSet]
}

func newConfigs() *configs {
	return &configs{runs: newCache[keptRun](maxConfigs), sets: newCache[keptSet](maxConfigs)}
}

// keeps is whether a run of v may be kept: gitrun keeps configuration reads only on a system whose
// file stats show a rewrite in place by its change time (keepsConfigs), and only its own reads
// marked keep, each of which prints what the configuration files of its folder, its run's
// environment and its stdin say, and nothing else: Programs' list, the work-tree reads of Status,
// Untracked and TopLevel, the hook read and the include reads of hooksOff, a Login verb's home
// helper read, and HasFolder's promisor read. The mark, not the name, says it: a caller's Verb may take any name.
func keeps(v Verb) bool {
	return keepsConfigs && !v.Writes && v.keep
}

// runConfig runs c, a run of v, a configuration read, or answers the run kept for the same git,
// folder, arguments, environment and stdin while no file of its read set has moved; ran is false
// for a run kept, which started nothing. A run is kept where every one of these holds: the folder's
// read set is known (readSet); its print, begun just before the run and taken just after, is
// settled; and git exited 0, or 1 with nothing on stderr (no key matched). Anything else is answered
// as it ran and not kept.
//
// A Git made with KeepIn also answers, for a run of its own marked disk or a caller's kept read
// (Input.kept), a run another process kept in its store while no file of its set has moved, and
// puts each run it keeps there too. A caller's kept read's set holds the files its refs rest on
// (refsOf), found again after the run, which must find the same.
func (g *Git) runConfig(ctx context.Context, c proc.Cmd, v Verb, in Input) (res proc.Result, ran bool, err error) {
	key := runKey(c, in.Stdin)
	if k, ok := g.configs.runs.get(key); ok {
		if _, moved := k.print.Moved(); !moved {
			res = k.res
			res.Stdout = bytes.Clone(k.res.Stdout)
			return res, false, nil
		}
	}
	on := g.onDisk(v, in)
	disk := g.diskKey(on, c.Path, "run", key)
	if disk != "" {
		if b, ok := g.disk.Get(disk); ok {
			if kept, err := decodeResult(b); err == nil {
				return kept, false, nil
			}
		}
	}
	set, known := g.readSet(ctx, c, on)
	var refs []string
	if known && in.kept {
		refs, known = refsOf(c.Dir, in.refs)
	}
	if !known {
		res, err = proc.Run(ctx, c)
		return res, true, err //nolint:wrapcheck // start reads proc's error as proc gave it (result, proc.Ended), as from its own proc.Run
	}
	look := fileprint.Begin(slices.Concat(set, refs)...)
	res, err = proc.Run(ctx, c)
	print := look.Take()
	again, same := refs, true
	if in.kept {
		again, same = refsOf(c.Dir, in.refs)
	}
	if err == nil && same && slices.Equal(again, refs) && print.Settled() && (res.Code == 0 || res.Code == 1 && len(res.Stderr) == 0) {
		kept := proc.Result{Code: res.Code, Stdout: bytes.Clone(res.Stdout), Stderr: bytes.Clone(res.Stderr)}
		g.configs.runs.put(key, keptRun{res: kept, print: print})
		if put, ok := diskForm(v, kept); disk != "" && ok && len(put.Stdout)+len(put.Stderr) <= maxKeptResult {
			_ = g.disk.Put(disk, encodeResult(put), print) //nolint:errcheck // a Put that fails keeps nothing: the read was answered, and the next process reads it again
		}
	}
	return res, true, err //nolint:wrapcheck // start reads proc's error as proc gave it (result, proc.Ended), as from its own proc.Run
}

// refsOf is the files the refs a caller's kept read names rest on, in the repository at dir
// (refSet), and false where gitrun cannot say them.
func refsOf(dir string, names []string) ([]string, bool) {
	_, gitDir, common, ok := gitDirs(dir)
	if !ok {
		return nil, false
	}
	return refSet(gitDir, common, names)
}

// runKey is what a kept run is kept by: the git, the folder, every argument, the whole environment
// and stdin, each NUL-ended, with a count first so no two lists run together.
func runKey(c proc.Cmd, stdin []byte) string {
	var b strings.Builder
	add := func(ss ...string) {
		for _, s := range ss {
			b.WriteString(s)
			b.WriteByte(0)
		}
	}
	add(c.Path, c.Dir)
	add(strconv.Itoa(len(c.Args)))
	add(c.Args...)
	add(strconv.Itoa(len(c.Env)))
	add(c.Env...)
	add(string(stdin))
	return b.String()
}

// readSet is every file a configuration read run as c reads, or can read once one of them changes,
// and known; known is false where gitrun cannot say, and then nothing is kept. The files:
//   - the git at c.Path, so a git changed in place reads again;
//   - <dir>/.git where it is a file, the git dir it names (that file's "gitdir: ", or the .git
//     folder), the git dir's HEAD (an includeIf "onbranch:" reads it), config.worktree and
//     commondir, and the common dir's config. A .git folder is not in the set itself: git makes
//     and removes files in it on every write, which would move its time; one removed, renamed
//     over, or turned to a file moves the files under it, whose paths then name another file or
//     none;
//   - the global files: GIT_CONFIG_GLOBAL's, or $HOME/.gitconfig and $HOME/.config/git/config;
//     none for the null device;
//   - every file an include.path or includeIf.<condition>.path of these names, whether its
//     condition holds or not, and whether it is there or not, as includeSet finds them.
//
// A path not there is in the set as not there, so a file made there moves the print. Not known: a
// folder with no .git of its own, where git would look in the folders above; an environment that
// names a git dir, a work tree, a common dir, a system file, an XDG folder, a GIT_CONFIG_* other
// than NOSYSTEM and GLOBAL, or no GIT_CONFIG_NOSYSTEM=1, or that names any variable twice; a .git
// file or commondir file gitrun does not read; and an include includeSet cannot follow.
//
// The set is kept with a print of it too, taken across the include read, and is found again only
// where that read's set and the set found after it are the set it was begun on, so a set kept is
// one no file moved under. A Git made with KeepIn keeps it in its store too, on the same print, for a
// run kept there (on), and reads it from there for that run alone: a set's key holds the run's
// environment.
func (g *Git) readSet(ctx context.Context, c proc.Cmd, on bool) ([]string, bool) {
	key := setKey(c)
	if paths, ok := g.keptSet(c.Path, key, on); ok {
		return paths, true
	}
	paths, ok := baseSet(c.Path, c.Dir, c.Env)
	if !ok {
		return nil, false
	}
	// A file written inside fileprint's window keeps nothing, so a stat of the files says so before
	// the include read is started: it would cost one more start on each read and keep nothing.
	if !fileprint.Begin(paths...).Take().Settled() {
		return nil, false
	}
	for range 3 {
		look := fileprint.Begin(paths...)
		incl, ok := g.includeSet(ctx, c)
		print := look.Take()
		again, same := baseSet(c.Path, c.Dir, c.Env)
		if !ok || !same {
			return nil, false
		}
		got := slices.Concat(again, incl)
		slices.Sort(got)
		got = slices.Compact(got)
		if slices.Equal(got, paths) {
			if print.Settled() {
				g.configs.sets.put(key, keptSet{paths: got, print: print})
				if k := g.diskKey(on, c.Path, "set", key); k != "" && len(got) <= maxKeptPaths {
					_ = g.disk.Put(k, encodePaths(got), print) //nolint:errcheck // a Put that fails keeps nothing, as runConfig's
				}
			}
			return got, true
		}
		paths = got
	}
	return nil, false
}

// keptSet is the read set kept at key, in this Git or, for a run kept there (on), in its store, while no file
// of it moved.
func (g *Git) keptSet(path, key string, on bool) ([]string, bool) {
	if s, ok := g.configs.sets.get(key); ok {
		if _, moved := s.print.Moved(); !moved {
			return s.paths, true
		}
	}
	k := g.diskKey(on, path, "set", key)
	if k == "" {
		return nil, false
	}
	b, ok := g.disk.Get(k)
	paths, err := decodePaths(b)
	return paths, ok && err == nil
}

// setKey is what a read set is kept by: the git, the folder and the environment.
func setKey(c proc.Cmd) string {
	return runKey(proc.Cmd{Path: c.Path, Dir: c.Dir, Env: c.Env}, nil)
}

// envNotKept is the names of variables that change which files git reads, or where it finds the
// repository, in a way readSet does not follow; an environment holding one keeps nothing.
func envNotKept() []string {
	return []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_CONFIG", "GIT_CONFIG_SYSTEM", "XDG_CONFIG_HOME", "GIT_CEILING_DIRECTORIES"}
}

// baseSet is readSet's files but the includes', sorted, and whether gitrun can say them.
func baseSet(path, dir string, env []string) ([]string, bool) {
	vals := map[string]string{}
	for _, e := range env {
		name, val, ok := strings.Cut(e, "=")
		if _, twice := vals[name]; !ok || twice || slices.Contains(envNotKept(), name) {
			return nil, false
		}
		if strings.HasPrefix(name, "GIT_CONFIG") && name != "GIT_CONFIG_NOSYSTEM" && name != "GIT_CONFIG_GLOBAL" {
			return nil, false
		}
		vals[name] = val
	}
	if vals["GIT_CONFIG_NOSYSTEM"] != "1" {
		return nil, false
	}
	set := []string{path}
	switch global, ok := vals["GIT_CONFIG_GLOBAL"]; {
	case ok && global == os.DevNull:
	case ok:
		if !filepath.IsAbs(global) {
			return nil, false
		}
		set = append(set, global)
	default:
		home := vals["HOME"]
		if !filepath.IsAbs(home) {
			return nil, false
		}
		set = append(set, filepath.Join(home, ".gitconfig"), filepath.Join(home, ".config", "git", "config"))
	}
	dotGit, gitDir, common, ok := gitDirs(dir)
	if !ok {
		return nil, false
	}
	if gitDir != dotGit {
		set = append(set, dotGit)
	} else {
		set = append(set, filepath.Join(common, "objects"), filepath.Join(common, "refs"))
	}
	set = append(set, filepath.Join(gitDir, "HEAD"), filepath.Join(gitDir, "config.worktree"),
		filepath.Join(gitDir, "commondir"), filepath.Join(common, "config"))
	slices.Sort(set)
	return slices.Compact(set), true
}

// gitDirs is the .git of the work tree at dir, the git dir it is or names (pointed), and the
// common dir that git dir's commondir file names, or the git dir where it has none; false where
// gitrun cannot read either, or for a .git folder git takes for no repository (isRepo).
func gitDirs(dir string) (dotGit, gitDir, common string, ok bool) {
	dotGit = filepath.Join(dir, ".git")
	if gitDir, ok = pointed(dotGit, dir); !ok {
		return "", "", "", false
	}
	common = gitDir
	switch text, err := readSmall(filepath.Join(gitDir, "commondir")); {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return "", "", "", false
	default:
		if common, ok = onePath(text, gitDir); !ok {
			return "", "", "", false
		}
	}
	return dotGit, gitDir, common, gitDir != dotGit || isRepo(gitDir, common)
}

// isRepo is whether a .git folder is a repository as git takes one: HEAD a regular file in it whose
// first 255 bytes hold "ref: refs/" and a name, or an object name of the repository's hash
// (repoFormat), and objects and refs folders in its common dir. git passes any other .git folder
// by, an empty HEAD as a crash leaves it among them, and looks in the folders above, which gitrun
// does not follow, so such a folder keeps nothing. baseSet holds each of these paths in the print.
func isRepo(gitDir, common string) bool {
	if fi, err := os.Lstat(filepath.Join(gitDir, "HEAD")); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	text, err := readSmall(filepath.Join(gitDir, "HEAD"))
	text = text[:min(len(text), 255)] // git reads HEAD's first 255 bytes alone
	target, symbolic := strings.CutPrefix(strings.TrimSuffix(text, "\n"), "ref:")
	hex, _ := repoFormat(filepath.Join(common, "config"))
	named := symbolic && strings.HasPrefix(strings.TrimLeft(target, " \t"), "refs/")
	if oid := !symbolic && len(target) == hex && checkOID(target) == nil; err != nil || !named && !oid {
		return false
	}
	for _, name := range []string{"objects", "refs"} {
		if fi, err := os.Lstat(filepath.Join(common, name)); err != nil || !fi.IsDir() {
			return false
		}
	}
	return true
}

// pointed is the git dir dotGit is or names: dotGit itself where it is a folder, the path a .git
// file's one "gitdir: " line names, from dir where it is relative; and false for anything else, a
// dotGit not there among it.
func pointed(dotGit, dir string) (string, bool) {
	fi, err := os.Stat(dotGit)
	switch {
	case err != nil:
		return "", false
	case fi.IsDir():
		return dotGit, true
	case !fi.Mode().IsRegular():
		return "", false
	}
	text, err := readSmall(dotGit)
	if err != nil {
		return "", false
	}
	rest, ok := strings.CutPrefix(text, "gitdir: ")
	if !ok {
		return "", false
	}
	return onePath(rest, dir)
}

// onePath is text, one line ended by a newline or not, as a path from dir where it is relative;
// false where it is empty or holds another line or a control character.
func onePath(text, dir string) (string, bool) {
	text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r")
	if text == "" || strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "", false
	}
	if !filepath.IsAbs(text) {
		text = filepath.Join(dir, text)
	}
	return filepath.Clean(text), true
}

// readSmall is the text of the regular file at p, at most maxGitFile bytes; more is an error. It
// opens p as readConfigFile does, without waiting, so a FIFO there does not hold the read.
func readSmall(p string) (_ string, err error) {
	f, err := nowait.Open(p, os.O_RDONLY, 0)
	if err != nil {
		return "", fmt.Errorf("a git file: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	fi, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("a git file: %w", err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s is no regular file", p)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxGitFile+1))
	if err != nil {
		return "", fmt.Errorf("a git file: %w", err)
	}
	if len(b) > maxGitFile {
		return "", errors.New("past the cap")
	}
	return string(b), nil
}

// includeSet is the file each include.path and includeIf.<condition>.path of the configuration
// read as c reads it names, and known; it runs verbIncludeSet with c's git, folder, environment
// and deadline. git lists the include keys of every file it reads, so of every file an include
// whose condition holds brings in; an include whose condition does not hold names its file here
// too, though git does not read it, and what that file includes in turn is not listed, since git
// reads it only once the condition holds, which a file of the set (HEAD, a config) changes first.
// Each value is read as git reads it: `~/` from the home, `:(optional)` taken off, a path git takes
// as absolute as it stands, and a relative one after the folder of the file that names it (from).
// Not known: a run that fails, an include from no file, a `~` of another account, `%(prefix)`, or
// a path that is not absolute once read.
func (g *Git) includeSet(ctx context.Context, c proc.Cmd) ([]string, bool) {
	v := verbIncludeSet()
	rest, err := fill(v, nil)
	if err != nil {
		return nil, false
	}
	run := proc.Cmd{Path: c.Path, Args: argv(v, Input{}, rest, false), Dir: c.Dir, Env: c.Env, Timeout: c.Timeout, MaxOutput: v.Max, Drain: drain}
	res, err := proc.Run(ctx, run)
	g.observe(Ran{Verb: v.Name, Argv: append([]string{run.Path}, run.Args...), Env: run.Env, Dir: run.Dir, Code: res.Code})
	out, err := result(ctx, run.Timeout, res, err)
	if silent(err) {
		return nil, true
	}
	if err != nil {
		return nil, false
	}
	home := ""
	for _, e := range c.Env {
		if val, ok := strings.CutPrefix(e, "HOME="); ok {
			home = val
		}
	}
	files, err := parseIncludeSet(out, c.Dir, home)
	return files, err == nil
}

// verbIncludeSet reads every include.path and includeIf.<condition>.path of the configuration,
// each with its origin and its value as written (no --type=path, which leaves out an optional path
// whose file is not there), NUL-separated. It is one of readSet's reads, started as it is.
func verbIncludeSet() Verb {
	return Verb{
		Name: "config-include-set",
		Args: words("config", "-z", "--show-origin", "--get-regexp", `^(include\.path|includeif\..+\.path)$`),
		Max:  maxStdout,
	}
}

// errIncludeSet is an include value includeSet cannot read as git reads it.
var errIncludeSet = errors.New("an include path gitrun does not follow")

// parseIncludeSet reads what verbIncludeSet prints, as parseIncludes reads its form, and answers
// each value as includeSet says, sorted.
func parseIncludeSet(out []byte, dir, home string) ([]string, error) {
	body, ok := bytes.CutSuffix(out, []byte{0})
	if !ok {
		return nil, errors.New("no NUL ends it")
	}
	parts := strings.Split(string(body), "\x00")
	if len(parts)%2 != 0 {
		return nil, errors.New("an origin with no entry")
	}
	var files []string
	for i := 0; i < len(parts); i += 2 {
		origin, ok := strings.CutPrefix(parts[i], "file:")
		if !ok {
			return nil, errNoFile
		}
		key, val, ok := strings.Cut(parts[i+1], "\n")
		if !ok || !isInclude(key) {
			return nil, errors.New("not an include")
		}
		if !gitAbs(origin) {
			origin = dir + string(filepath.Separator) + origin
		}
		val = strings.TrimPrefix(val, optional)
		switch {
		case strings.HasPrefix(val, "~/"):
			if !filepath.IsAbs(home) {
				return nil, errIncludeSet
			}
			val = home + val[1:]
		case strings.HasPrefix(val, "~"), strings.HasPrefix(val, "%("), val == "":
			return nil, errIncludeSet
		}
		p := from(origin, val)
		if !filepath.IsAbs(p) {
			return nil, errIncludeSet
		}
		files = append(files, p)
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}
