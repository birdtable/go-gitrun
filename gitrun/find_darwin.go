package gitrun

// places is macOS's known places of git: Homebrew's on Apple silicon and on Intel, then the system's.
func places(func(string) string) []place {
	return []place{{path: "/opt/homebrew/bin/git"}, {path: "/usr/local/bin/git"}, {path: "/usr/bin/git"}}
}
