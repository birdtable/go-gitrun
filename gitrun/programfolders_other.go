//go:build !windows

package gitrun

// hasProgramFolders is false where git runs the system's own sh and programs.
const hasProgramFolders = false
