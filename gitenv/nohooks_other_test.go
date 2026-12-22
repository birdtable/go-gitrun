//go:build !windows

package gitenv_test

import "testing"

// noHookFolder is the core.hooksPath ReadArgs gives on this system.
func noHookFolder(*testing.T) string { return "/dev/null" }

// driveRoot is a folder of the test's own: this system has no drives, and no test writes at its root.
func driveRoot(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}
