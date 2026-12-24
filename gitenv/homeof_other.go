//go:build !windows

package gitenv

// homeIn is the home git takes from environ, as it is written there, and whether there is one.
func homeIn(environ []string) (string, bool) { return valueOf(environ, "HOME") }

// foldName is a variable's name as it is compared here, where its case counts.
func foldName(name string) string { return name }
