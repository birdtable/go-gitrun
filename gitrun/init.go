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
	"slices"
	"strings"
)

// isInit is whether v's subcommand is init.
func isInit(v Verb) bool {
	i, _ := configPairs(v.Args, len(v.Transports) > 0)
	return i < len(v.Args) && !v.Args[i].slot && v.Args[i].word == "init"
}

// initReady is nil when init, run in dir with words, the filled words after it, makes its
// repository in a git dir that is not there yet, or is an empty folder: init reads what it finds
// there, a config or a commondir naming another git dir's, as the new repository's, and runs a hook
// it names, which the hook read, run before there is a repository, cannot see. The git dir is a
// Bare verb's dir (its GIT_DIR), the folder the words name, or dir when they name none, with
// --bare, and that folder's .git without it, and a --separate-git-dir's folder besides. Anything
// else there, a link included, is a *NotReady, InitGitDir; words that name the folder in a way
// gitrun does not read are ErrUnknownVerb. The check and init are two steps, so what is written
// between them is not seen.
func initReady(v Verb, dir string, words []string) error {
	dirs, why := initDirs(dir, words, v.Bare)
	if why != "" {
		return fmt.Errorf("%w: %q: %s", errUnknownVerb, clip(v.Name), why)
	}
	for _, d := range dirs {
		if !initEmpty(d) {
			return &NotReady{Reason: InitGitDir, Found: d}
		}
	}
	return nil
}

// initEmpty is whether nothing is at d, or a folder, not a link, that holds nothing.
func initEmpty(d string) bool {
	fi, err := os.Lstat(d)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil || !fi.IsDir() {
		return false
	}
	f, err := os.Open(d) //nolint:gosec // a git dir init would take, opened only to ask for one name
	if err != nil {
		return false
	}
	_, err = f.Readdirnames(1)
	cerr := f.Close()
	return errors.Is(err, io.EOF) && cerr == nil
}

// initDirs is each git dir init, run in dir with words, may take, or why gitrun does not read them
// (initWords): one folder and a --separate-git-dir, each absolute or local to dir
// (filepath.IsLocal: no .., and on Windows no drive or root of its own).
func initDirs(dir string, words []string, gitDir bool) ([]string, string) {
	folders, sep, bare, why := initWords(words)
	if why != "" {
		return nil, why
	}
	if len(folders) > 1 {
		return nil, "init names more than one folder"
	}
	target := dir
	for _, f := range slices.Concat(folders, []string{sep}) {
		if f != "" && !filepath.IsAbs(f) && !filepath.IsLocal(f) {
			return nil, fmt.Sprintf("init's folder %q is neither absolute nor under the folder the run starts in", clip(f))
		}
	}
	under := func(f string) string {
		if filepath.IsAbs(f) {
			return f
		}
		return filepath.Join(dir, f)
	}
	if len(folders) == 1 && !gitDir {
		target = under(folders[0])
	}
	if bare || gitDir {
		return []string{target}, ""
	}
	if sep != "" {
		return []string{filepath.Join(target, ".git"), under(sep)}, ""
	}
	return []string{filepath.Join(target, ".git")}, ""
}

// initWords is the folders init's words name, its --separate-git-dir and its --bare, or why it
// reads none: a word but -q, --quiet, --bare, --shared, -b with its value, a whole --shared=,
// --object-format, --ref-format, --initial-branch or --separate-git-dir with its value, or a folder.
func initWords(words []string) (folders []string, sep string, bare bool, why string) {
	for k := 0; k < len(words); k++ {
		w := words[k]
		name, val, eq := strings.Cut(w, "=")
		switch {
		case w == "--" || w == "--end-of-options":
			return append(folders, words[k+1:]...), sep, bare, ""
		case w == "-" || !strings.HasPrefix(w, "-"):
			folders = append(folders, w)
		case w == "-q" || w == "--quiet" || w == "--shared":
		case w == "--bare":
			bare = true
		case w == "-b" || name == "--shared" || slices.Contains([]string{"--object-format", "--ref-format", "--initial-branch", "--separate-git-dir"}, name):
			if !eq && k+1 < len(words) {
				k++
				val = words[k]
			}
			if name == "--separate-git-dir" {
				sep = val
			}
		case strings.HasPrefix(w, "-b") && !strings.HasPrefix(w, "--"):
		default:
			return nil, "", false, fmt.Sprintf("init's %q is not one of the options by which gitrun reads the folder init makes its repository in", clip(w))
		}
	}
	return folders, sep, bare, ""
}

// homeBranch is the init.defaultBranch of the home's own configuration, its includes not followed,
// read as a Rev, or "" when it sets none: init runs with no home configuration (env), and this one
// key is what it carries over, as a -c pair argv gives. A value that is no Rev is ErrBadRev.
func (g *Git) homeBranch(ctx context.Context, path, dir string) (string, error) {
	read := verbBranch()
	rest, err := fill(read, nil)
	if err != nil {
		return "", err
	}
	out, err := g.start(ctx, path, dir, read, Input{}, argv(read, Input{}, rest, false))
	if ex, ok := errors.AsType[*Exited](err); ok && ex.Code == 1 && len(ex.Stderr) == 0 {
		return "", nil
	}
	if err != nil {
		return "", &Failed{What: "git config could not be read", Err: err}
	}
	val, ok := bytes.CutSuffix(out, []byte{0})
	if !ok || bytes.IndexByte(val, 0) >= 0 {
		return "", &Failed{What: "git config printed what it does not print", Err: errors.New("not one value ended by NUL")}
	}
	if err := checkRev(string(val)); err != nil {
		return "", fmt.Errorf("the home's init.defaultBranch: %w", err)
	}
	return string(val), nil
}

// verbBranch reads the last init.defaultBranch of the home's own configuration, NUL-ended (-z). It
// is off ownConfig, as verbHooks is, and is started as it is.
func verbBranch() Verb {
	return Verb{Name: "config-branch", Args: words("config", "--global", "-z", "--get", "init.defaultBranch"), Max: maxStdout}
}
