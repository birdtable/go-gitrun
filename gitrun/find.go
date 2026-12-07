package gitrun

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/birdtable/go-files/trust"
)

// Find is the git this system holds, as a path New takes: the git on PATH, or else the first of this
// system's known places that holds one. A program a login unit starts (launchd's gui domain, systemd
// --user) gets a minimal PATH, which misses a git at /opt/homebrew/bin/git; Find looks there too.
//
// PATH is read entry by entry, in order, for a file named git, or git.exe on Windows, where PATHEXT
// is not read, so no git.cmd or git.bat is taken. An entry that is not an absolute path is skipped.
// Then, on macOS, /opt/homebrew/bin/git, /usr/local/bin/git and /usr/bin/git; on Linux,
// /usr/bin/git and /usr/local/bin/git; on Windows, Git\cmd\git.exe under %ProgramFiles%, skipped
// when the variable is unset; on any other system, PATH alone.
//
// A git found is held to New's rules for a path, and then to go-files' trust.Path as a
// trust.Program, with the zero trust.Who: every folder from the top of its volume down, and the file,
// its links followed, must be owned by root (on Windows, Administrators, SYSTEM or TrustedInstaller)
// or by the account that runs Find, and writable by no other account, by mode or access list; the
// file must be a regular file its owner may run. On a Unix other than Linux and macOS, trust refuses
// every name, so Find finds no git there. One that fails is skipped, and Find looks on. It answers
// the path as it found it, never a link's target, and checks it once: what a run later starts at
// that path is not checked again.
//
// With no git found, the error names every place Find looked and why each gave none, and matches
// ErrProgram where Find refused a file it found there. The places are fixed: a caller that knows
// where its git is hands that path to New.
func Find() (string, error) {
	return find(append(onPath(), places(os.Getenv)...))
}

// place is one place Find looks: the path of a git there, or why this system gives none. from names
// where the path came from, "PATH" or "" for a listed place.
type place struct {
	from string
	path string
	skip error
}

// onPath is a place for each entry of PATH, in order: the git file there, or, for an entry that is
// not an absolute path, why it is skipped.
func onPath() []place {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	if len(dirs) == 0 {
		return []place{{skip: errors.New("PATH: is empty")}}
	}
	at := make([]place, 0, len(dirs))
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			at = append(at, place{skip: fmt.Errorf("%w: PATH: entry %q is not an absolute path", errProgram, dir)})
			continue
		}
		at = append(at, place{from: "PATH", path: filepath.Join(dir, gitName)})
	}
	return at
}

// find is the first of at that holds a git usable takes, or noGit.
func find(at []place) (string, error) {
	why := noGit{}
	seen := make(map[string]bool)
	for _, p := range at {
		if p.skip != nil {
			why = append(why, p.skip)
			continue
		}
		if seen[p.path] {
			continue
		}
		seen[p.path] = true
		if err := usable(p.path); err != nil {
			if p.from != "" {
				err = fmt.Errorf("%s: %q: %w", p.from, p.path, err)
			} else {
				err = fmt.Errorf("%q: %w", p.path, err)
			}
			why = append(why, err)
			continue
		}
		return p.path, nil
	}
	return "", why
}

// usable is nil for a git Find answers: a path New takes, that trust.Path takes as a trust.Program
// for the zero trust.Who. A name that is not there is fs.ErrNotExist; every other refusal matches
// ErrProgram. Its error leaves the path to find, which names it whole.
func usable(path string) error {
	if err := checkProgram(path); err != nil {
		return err
	}
	_, err := trust.Path(path, trust.Program, trust.Who{})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fs.ErrNotExist
	default:
		return fmt.Errorf("%w: %w", errProgram, err)
	}
}

// noGit is Find's error: why each place gave no git, in the order Find looked.
type noGit []error

func (e noGit) Error() string {
	var b strings.Builder
	b.WriteString("gitrun: found no git to start")
	for i, err := range e {
		if i == 0 {
			b.WriteString(": ")
		} else {
			b.WriteString("; ")
		}
		b.WriteString(err.Error())
	}
	return b.String()
}

func (e noGit) Unwrap() []error { return e }
