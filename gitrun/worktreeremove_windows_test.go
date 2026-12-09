package gitrun

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
)

// caseSensitive sets dir, a folder of a checked-out tree, case-sensitive with fsutil file
// setCaseSensitiveInfo, below a top that folds case: its files move aside, it is made again empty
// and set, as fsutil asks, and they move back.
func caseSensitive(t *testing.T, dir string) {
	t.Helper()
	aside := dir + ".aside"
	if err := os.Rename(dir, aside); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	fsutil := filepath.Join(os.Getenv("SystemRoot"), "System32", "fsutil.exe")
	c := proc.Cmd{Path: fsutil, Args: []string{"file", "setCaseSensitiveInfo", dir, "enable"}, Env: os.Environ(), Timeout: time.Minute, MaxOutput: maxStdout, Drain: drain}
	res, err := proc.Run(t.Context(), c)
	if err != nil || res.Code != 0 {
		t.Fatalf("fsutil file setCaseSensitiveInfo %s enable: %v, exit %d: %s%s", dir, err, res.Code, res.Stdout, res.Stderr)
	}
	entries, err := os.ReadDir(aside)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := os.Rename(filepath.Join(aside, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(aside); err != nil {
		t.Fatal(err)
	}
}
