//go:build !windows

package gitenv

// nowhere is a path that names no hook folder and no program: the null device, below which nothing
// can be made and which no system runs.
func nowhere() string { return "/dev/null" }
