package gitrun

import (
	"io/fs"
	"os"
	"syscall"
)

// blobMode is the mode TreeOf gives a regular file: 100644 always, since Windows keeps no bit git
// reads as its owner's to run.
func blobMode(fs.FileInfo) string {
	return "100644"
}

// openNoLink opens p to read with FILE_FLAG_OPEN_REPARSE_POINT, so where p is a link or a junction
// the handle is the link's own, which Stat reads as no regular file, and never its target's.
func openNoLink(p string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: p, Err: err}
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil,
		syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: p, Err: err}
	}
	return os.NewFile(uintptr(h), p), nil
}
