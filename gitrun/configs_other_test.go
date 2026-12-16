//go:build !windows

package gitrun

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
)

// keptHere is the tests' own answer to keepsConfigs: Linux's and macOS's stat give a change time,
// so reads are kept.
const keptHere = true

// volume starts the tests' absolute paths: none on Linux and macOS.
const volume = ""

// TestBaseSetOpensAPipeWithoutWaiting: a pipe at the git dir's commondir, where a file naming the
// common dir would be, is opened with no wait for a writer and is no regular file, so baseSet
// answers at once that it cannot say the read set, and nothing is kept.
//
// What it costs when this fails: the read set waits on the pipe for a writer that never comes,
// before any run starts, and the caller's Status hangs past its context.
func TestBaseSetOpensAPipeWithoutWaiting(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	// mkfifo is at /usr/bin on Linux, macOS and the BSDs.
	c := proc.Cmd{Path: "/usr/bin/mkfifo", Args: []string{filepath.Join(repo, ".git", "commondir")}, Timeout: time.Minute, MaxOutput: maxListing, Drain: drain}
	if res, err := proc.Run(t.Context(), c); err != nil || res.Code != 0 {
		t.Fatalf("mkfifo: %v, exit %d: %s", err, res.Code, res.Stderr)
	}
	type answer struct {
		set []string
		ok  bool
	}
	done := make(chan answer, 1)
	go func() {
		set, ok := baseSet(gittest.GitPath(t), repo, []string{"GIT_CONFIG_NOSYSTEM=1", "HOME=" + t.TempDir()})
		done <- answer{set, ok}
	}()
	select {
	case a := <-done:
		if a.ok {
			t.Errorf("baseSet with a pipe at commondir: %q, known; want not known", a.set)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("baseSet with a pipe at commondir did not answer in 10s: it waits on the pipe")
	}
}
