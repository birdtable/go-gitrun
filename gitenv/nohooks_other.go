//go:build !windows

package gitenv

// noHooks is the core.hooksPath that names no hook folder: the null device, below which nothing can
// be made.
func noHooks() string { return "/dev/null" }
