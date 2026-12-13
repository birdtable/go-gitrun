//go:build !windows

package gitrun

import "io/fs"

// blobMode is the mode TreeOf gives a regular file: 100755 where its owner may run it, 100644
// otherwise.
func blobMode(fi fs.FileInfo) string {
	if fi.Mode().Perm()&0o100 != 0 {
		return "100755"
	}
	return "100644"
}
