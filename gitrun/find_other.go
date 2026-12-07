//go:build !darwin && !linux && !windows

package gitrun

// places is a system with no known places of git, where Find reads PATH alone.
func places(func(string) string) []place { return nil }
