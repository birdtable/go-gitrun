package gitrun

// helperNames is the variables a Helper's Env may name on Windows: the two folders its programs
// keep their settings in.
func helperNames() []string { return []string{"APPDATA", "LOCALAPPDATA"} }

// helperHomes is the variables that name a Helper's Home to it on Windows: HOME, which git and what
// comes with it read, and USERPROFILE, which Windows' own programs do.
func helperHomes() []string { return []string{"HOME", "USERPROFILE"} }
