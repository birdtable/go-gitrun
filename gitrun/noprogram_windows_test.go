package gitrun

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// belowTheSystemsFile is nil for an absolute path with a slash below
// the system's own kernel32.dll, which the test finds by the environment.
func belowTheSystemsFile(value string) error {
	if !filepath.IsAbs(value) || !strings.Contains(value, "/") {
		return fmt.Errorf("%q is no absolute path with a slash", value)
	}
	file, err := os.Stat(filepath.Dir(value))
	if err != nil {
		return fmt.Errorf("the parent of %q: %w", value, err)
	}
	want, err := os.Stat(filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll"))
	if err != nil {
		return fmt.Errorf("the system's kernel32.dll: %w", err)
	}
	if !file.Mode().IsRegular() || !os.SameFile(file, want) {
		return fmt.Errorf("%q is not below the system's kernel32.dll", value)
	}
	return nil
}

// TestEachProgramARunPinsIsBelowTheSystemsOwnFile: each key and variable a run gives a program
// that is to be none is a path below the system's own kernel32.dll: the eight keys of the prefix, and
// a Transports verb's GIT_EDITOR, GIT_SEQUENCE_EDITOR and SSH_ASKPASS. The eleven are counted, and a
// bare name is what the reader refuses.
//
// What it costs when this fails: a git told to run no editor, signature program or askpass could run
// one.
func TestEachProgramARunPinsIsBelowTheSystemsOwnFile(t *testing.T) {
	t.Parallel()
	keys := []string{
		"core.editor", "sequence.editor", "gpg.program", "gpg.openpgp.program", "gpg.x509.program",
		"gpg.ssh.program", "gpg.ssh.defaultKeyCommand", "core.alternateRefsCommand",
	}
	variables := []string{"GIT_EDITOR", "GIT_SEQUENCE_EDITOR", "SSH_ASKPASS"}
	env, err := (&Git{}).env(Verb{Transports: []string{"file"}}, Input{}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, kv := range slices.Concat(prefix(false), env) {
		name, v, _ := strings.Cut(kv, "=")
		if !slices.Contains(keys, name) && !slices.Contains(variables, name) {
			continue
		}
		checked++
		if err := belowTheSystemsFile(v); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if want := len(keys) + len(variables); checked != want {
		t.Errorf("%d values were read, want %d", checked, want)
	}
	if belowTheSystemsFile("NUL") == nil {
		t.Error("the reader takes NUL, so it proves nothing")
	}
}
