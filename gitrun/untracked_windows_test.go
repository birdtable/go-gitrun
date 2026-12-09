package gitrun

// untrackedNames are the names TestUntrackedGivesANameWithANewlineOrASpaceWhole writes on this
// system: a space and a letter past ASCII, since a name with a tab, a double quote, a backslash or
// a newline in it is no file name on Windows.
func untrackedNames() []string { return []string{"a b.txt", "é.txt"} }
