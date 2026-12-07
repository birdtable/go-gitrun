package gitrun

import (
	"fmt"
	"path/filepath"
	"testing"
)

// includeRows is the row of a path from a drive's current folder, C:hooks.cfg, which git takes as
// absolute and reads from C:'s current folder, the clone's own where it runs on C:, and which
// filepath.IsAbs does not take as absolute.
func includeRows() []includeRow {
	return []includeRow{{"clone, a path from a drive's current folder", false, func(t *testing.T, f includeFixture) string {
		t.Helper()
		writeFile(t, filepath.Join(f.run, "hooks.cfg"), hookedConfig(f.prog), 0o600)
		return fmt.Sprintf("[includeIf \"gitdir:%s/\"]\n\tpath = C:hooks.cfg\n", slash(f.at))
	}, true}}
}
