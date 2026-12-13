package gitrun

import "io/fs"

// blobMode is the mode TreeOf gives a regular file: 100644 always, since Windows keeps no bit git
// reads as its owner's to run.
func blobMode(fs.FileInfo) string {
	return "100644"
}
