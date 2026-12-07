package gitrun

// places is Linux's known places of git: the distribution's, then one built or installed by hand.
func places(func(string) string) []place {
	return []place{{path: "/usr/bin/git"}, {path: "/usr/local/bin/git"}}
}
