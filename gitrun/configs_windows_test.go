package gitrun

import "testing"

// keptHere is the tests' own answer to keepsConfigs: Windows' stat gives no change time, so no read
// is kept.
const keptHere = false

// volume starts the tests' absolute paths: on Windows a path is absolute only with a drive.
const volume = "C:"

// TestParseIncludeSetRefusesAPathFromTheDriveRoot: an include of a path from the current drive's
// root (\x or /x), and a home given so, is refused: filepath.IsAbs does not take it as absolute, and
// which drive git reads it on depends on the folder git runs in. Nothing is kept on Windows, so the
// refusal only says what the parse would answer.
//
// What it costs when this fails: a read set names a file on a drive git does not read.
func TestParseIncludeSetRefusesAPathFromTheDriveRoot(t *testing.T) {
	t.Parallel()
	entry := func(origin, key, val string) string { return origin + "\x00" + key + "\n" + val + "\x00" }
	for _, c := range []struct{ out, home string }{
		{entry("file:C:/etc/a", "include.path", "/x"), `C:\h`},
		{entry("file:C:/etc/a", "include.path", `\x`), `C:\h`},
		{entry("file:/etc/a", "include.path", "x"), `C:\h`},
		{entry("file:C:/etc/a", "include.path", "~/x"), `\h`},
	} {
		if got, err := parseIncludeSet([]byte(c.out), `C:\r`, c.home); err == nil {
			t.Errorf("parseIncludeSet(%q, home %q): %q, <nil>; want it refused", c.out, c.home, got)
		}
	}
}
