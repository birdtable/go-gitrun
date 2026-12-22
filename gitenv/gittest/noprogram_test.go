package gittest

import (
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
)

// TestBothEditorsOfASetupAreNoProgram: each setup helper's git has core.editor and sequence.editor at
// gitenv.NoProgram, which gitenv's own tests hold to a path that names nothing on this system.
//
// What it costs when this fails: a setup helper's git could open an editor and
// wait on a terminal.
func TestBothEditorsOfASetupAreNoProgram(t *testing.T) {
	t.Parallel()
	checked := 0
	for _, s := range pins(t.TempDir()) {
		if s.key != "core.editor" && s.key != "sequence.editor" {
			continue
		}
		checked++
		if s.value != gitenv.NoProgram() {
			t.Errorf("%s is %q, want %q", s.key, s.value, gitenv.NoProgram())
		}
	}
	if checked != 2 {
		t.Errorf("%d editors are pinned, want 2", checked)
	}
}
