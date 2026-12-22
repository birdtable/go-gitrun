//go:build !windows

package gitrun

// helperNames is the variables a Helper's Env may name on this system: none.
func helperNames() []string { return nil }

// helperHomes is the variables that name a Helper's Home to it on this system: HOME alone.
func helperHomes() []string { return []string{"HOME"} }
