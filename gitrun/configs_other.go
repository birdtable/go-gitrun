//go:build !windows

package gitrun

// keepsConfigs is true where a file's stat gives its change time, which no writer but the system
// sets back, so a rewrite in place moves the file's print (go-files fileprint).
const keepsConfigs = true
