//go:build !windows

package gitrun

import (
	"io/fs"
	"os"
	"syscall"
)

// blobMode is the mode TreeOf gives a regular file: 100755 where its owner may run it, 100644
// otherwise.
func blobMode(fi fs.FileInfo) string {
	if fi.Mode().Perm()&0o100 != 0 {
		return "100755"
	}
	return "100644"
}

// openNoLink opens p to read, failing where p is a link, O_NOFOLLOW's, and without waiting where p
// is a FIFO, O_NONBLOCK's, which changes nothing for a regular file.
func openNoLink(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}
