package gitrun

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// SetHooksPath sets core.hooksPath in root's repository's own config file, its local scope, to dir,
// as given, every value the key had there replaced. dir must be absolute and clean, hold no control
// character and not start with -, or it is an ErrBadPath; and it must be a folder at or below the
// repository's common git dir, both resolved through links, or it is an ErrValue. Either way nothing
// is written. config fires no hook event, and runs with an empty hooks folder of its own.
//
// A core.hooksPath of another scope stays as it is: git takes the last value it reads, and
// HooksPaths answers each. What is moved or linked between the read and the write is not held.
func (g *Git) SetHooksPath(ctx context.Context, root, dir string) error {
	v, err := folder().Value(dir)
	if err != nil {
		return err
	}
	s, err := g.open(ctx, root, false)
	if err != nil {
		return err
	}
	common, err := s.commonDir(ctx)
	if err != nil {
		return err
	}
	if err := inGitDir(common, dir); err != nil {
		return err
	}
	if _, err := s.withHooks(ctx, verbSetHooksPath(), Input{}, v); err != nil {
		return answer("git config could not be written", err)
	}
	return nil
}

// inGitDir is nil when dir, its links resolved, is a folder at or below common, the common git dir,
// its links resolved; otherwise an ErrValue.
func inGitDir(common, dir string) error {
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("%w: %q cannot be resolved: %w", errValue, clip(dir), err)
	}
	c, err := filepath.EvalSymlinks(common)
	if err != nil {
		return fmt.Errorf("%w: the common git dir cannot be resolved: %w", errValue, err)
	}
	if !holds(c, d) {
		return fmt.Errorf("%w: %q is not at or below the common git dir", errValue, clip(dir))
	}
	if fi, err := os.Stat(d); err != nil || !fi.IsDir() {
		return fmt.Errorf("%w: %q is not a folder", errValue, clip(dir))
	}
	return nil
}
