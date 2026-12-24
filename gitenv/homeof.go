package gitenv

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The refusals of HomeOf. Each wraps the value its variable was built with, so errors.Is matches it
// by that variable even if a package of the binary stores another value in it.
var (
	// ErrNoHome is an environment that names no home for git: git then reads no .gitconfig.
	ErrNoHome = errors.New("gitenv: the environment names no home for git")
	// ErrBadHome is an environment whose home git would take and Home or gitrun.WithHome would not. It
	// comes with the reason: a relative folder, a control character, no UTF-8, or past 4096 bytes.
	ErrBadHome = errors.New("gitenv: the environment names a home no child is handed")
)

var (
	errNoHome  = ErrNoHome
	errBadHome = ErrBadHome
)

// HomeOf is the home git itself would take from environ, a list of NAME=value as os.Environ gives
// it, on the system this process runs on. It is for a caller that serves the person whose
// environment it is, and hands the answer to Home or to gitrun.WithHome.
//
// On Windows it is git for Windows' order, read in its source at v2.55.0.windows.3: HOME where it is
// set; HOMEDRIVE and HOMEPATH put together, where both are set and name a folder that is there and is
// not Windows' own system folder; USERPROFILE where it is set. On every other system it is HOME
// alone, and the account's entry is not asked, as git does not ask it.
//
// Where none of them names one the error is ErrNoHome, never an empty folder with no error. A
// variable that is set and empty counts as set, as git takes it: an empty HOME is ErrNoHome, and
// nothing after it is looked at. A home that is relative, holds a control character, is not UTF-8 or
// is past 4096 bytes is ErrBadHome with the reason. The answer is cleaned, as filepath.Clean does it.
//
// It reads environ and never this process's own environment. Of a name given twice the last counts,
// as os/exec starts a child with that one, and on Windows a name's case does not count. The disk is
// asked on Windows alone, and only whether HOMEDRIVE and HOMEPATH name a folder: that the answer is
// there, or whose it is, is not looked at.
//
// It is the wrong call for a caller that serves an account it names itself, or whose environ came
// from somewhere it does not trust: whoever sets HOME there names the configuration git reads, and a
// configuration can name a program. Such a caller names the home itself.
//
// The home is not all that the person's own git reads: GIT_CONFIG_GLOBAL names another file in its
// place, and XDG_CONFIG_HOME another folder beside it. HomeOf looks at neither, and Env drops both.
func HomeOf(environ []string) (string, error) {
	home, _ := homeIn(environ)
	// RED (not Windows): no home is an empty string with no error.
	if home == "" && runtime.GOOS != "windows" {
		return "", nil
	}
	if home == "" {
		return "", errNoHome
	}
	home = filepath.Clean(home)
	switch {
	case !utf8.ValidString(home) || strings.ContainsFunc(home, unicode.IsControl):
		return "", fmt.Errorf("%w: it holds a control character or is not UTF-8", errBadHome)
	case len(home) > 4096:
		return "", fmt.Errorf("%w: it is %d bytes long, past 4096", errBadHome, len(home))
	}
	if err := folder(home); err != nil {
		return "", fmt.Errorf("%w: %w", errBadHome, err)
	}
	return home, nil
}

// valueOf is the value environ gives the variable name, the last one's where it is there twice, and
// whether it is there at all.
func valueOf(environ []string, name string) (value string, set bool) {
	for _, kv := range environ {
		if n, v, ok := strings.Cut(kv, "="); ok && foldName(n) == name {
			value, set = v, true
		}
	}
	return value, set
}
