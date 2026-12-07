package gitrun

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
)

// resolve is the file git reads at p, an included path as git joins it. Windows reads each `..` of
// p before any link, as filepath.Clean does, where p's links followed in turn climb from where a
// link leads. Where the two name different files, or one is there and the other not, p is
// errTwoReads, since either may be the file git reads. One that is not there either way matches
// fs.ErrNotExist.
func resolve(p string) (string, error) {
	at, err := filepath.EvalSymlinks(p)
	text, terr := filepath.EvalSymlinks(filepath.Clean(p))
	switch {
	case errors.Is(err, fs.ErrNotExist) && errors.Is(terr, fs.ErrNotExist):
		return "", fmt.Errorf("an included file: %w", err)
	case err != nil || terr != nil || at != text:
		return "", fmt.Errorf("an included file: %s: %w", p, errTwoReads)
	}
	return at, nil
}

// errTwoReads is an included path that names different files through its links and by its text,
// or that either reading cannot resolve.
var errTwoReads = errors.New("its links and its text name different files, or either cannot be resolved")
