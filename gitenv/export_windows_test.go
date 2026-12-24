package gitenv

// BelowKernel32 is belowKernel32, for the tests of package gitenv_test, which hand it the folder a
// system that names none gives.
func BelowKernel32(sys string) string { return belowKernel32(sys) }

// SystemFolder is systemFolder, for the tests of package gitenv_test that name it as a home.
func SystemFolder() string { return systemFolder() }
