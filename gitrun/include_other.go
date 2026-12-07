//go:build !windows

package gitrun

import (
	"fmt"
	"path/filepath"
)

// resolve is the file git reads at p, an included path as git joins it, with each link followed and
// each `..` climbing from where the link before it leads, as the system reads p, nothing cleaned
// first. One that is not there matches fs.ErrNotExist.
func resolve(p string) (string, error) {
	at, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", fmt.Errorf("an included file: %w", err)
	}
	return at, nil
}
