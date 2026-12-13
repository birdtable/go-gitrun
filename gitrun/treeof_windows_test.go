package gitrun

// ownerRuns is whether the system keeps a bit git reads as a file's owner's to run, and linksMayFail
// whether os.Symlink may be refused to a test: on Windows, no, and yes, without developer mode or the
// privilege to make one.
const ownerRuns, linksMayFail = false, true
