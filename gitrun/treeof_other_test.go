//go:build !windows

package gitrun

// ownerRuns is whether the system keeps a bit git reads as a file's owner's to run, and linksMayFail
// whether os.Symlink may be refused to a test: on this system, yes and no.
const ownerRuns, linksMayFail = true, false
