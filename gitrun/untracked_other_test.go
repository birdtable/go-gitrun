//go:build !windows

package gitrun

// untrackedNames are the names TestUntrackedGivesANameWithANewlineOrASpaceWhole writes on this
// system: a space, a double quote, a backslash, a tab, a letter past ASCII and a newline.
func untrackedNames() []string {
	return []string{"a b.txt", "q\"t.txt", "s\\b.txt", "t\tb.txt", "é.txt", "c\nd.txt"}
}
