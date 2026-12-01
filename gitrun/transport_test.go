package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit/fake"
)

// TestAFileTransportRunsOnlyOnAGitWithTheLocalFetchFix: a verb whose Transports names file, on a
// git below the first release of its line with the fix for a local fetch or clone, is a *NotReady,
// FileTransport, naming the version and the fixed releases, and runs nothing but git version, for
// a file:// remote, a local path and an https one alike; on a git with the fix it runs. A verb whose
// Transports names https alone runs on any of them.
//
// What it costs when this fails: a fetch or clone from a repository on this system that another
// account prepared as a partial clone fetches lazily inside upload-pack there, and runs that
// repository's hooks, which none of gitrun's pins reach.
func TestAFileTransportRunsOnlyOnAGitWithTheLocalFetchFix(t *testing.T) {
	t.Parallel()
	unfixed := []string{"2.30.9", "2.37.7", "2.38.0", "2.38.5", "2.39.3", "2.39.3 (Apple Git-146)", "2.40.1", "2.41.0",
		"2.42.1", "2.43.3", "2.43.3.windows.1", "2.44.0", "2.45.0", "2.45.0.rc2", "1.9.5"}
	fixed := []string{"2.39.4", "2.39.5 (Apple Git-154)", "2.40.2", "2.41.1", "2.42.2", "2.43.4", "2.43.4.windows.1", "2.44.1",
		"2.45.1", "2.45.2", "2.46.0", "2.46.0.rc0", "2.47.1", "3.0.0"}
	text := NewKind("text", func(string) error { return nil }, nil)
	lsRemote := func(transports ...string) Verb {
		return Verb{Name: "ls-remote", Args: []Arg{Word("ls-remote"), Slot(text)}, Max: maxStdout, Writes: true, Transports: transports}
	}
	remotes := map[string]string{
		"a file:// remote": "file:///srv/repo.git",
		"a local path":     filepath.Join(t.TempDir(), "repo.git"),
		"an https remote":  "https://example.invalid/repo.git",
	}
	run := func(version string, v Verb, remote string) ([]string, string, error) {
		log := filepath.Join(t.TempDir(), "log")
		path := standIn(t, fake.AppendArgs(log), fake.When("* version", fake.Out("git version "+version+"\n"), fake.Exit(0)), unhooked(), fake.Exit(0))
		r := &runs{}
		_, err := newGit(t, path, r).Run(t.Context(), t.TempDir(), v, Input{Hooks: value(t, Path(), t.TempDir())}, value(t, text, remote))
		b, _ := os.ReadFile(log)
		return r.verbs(), string(b), err
	}
	for _, version := range unfixed {
		for name, remote := range remotes {
			for _, v := range []Verb{lsRemote("file"), lsRemote("https", "file")} {
				what := "git " + version + ", " + name + ", Transports " + strings.Join(v.Transports, ":")
				verbs, log, err := run(version, v, remote)
				nr, ok := errors.AsType[*NotReady](err)
				if !ok || nr.Reason != FileTransport || nr.Found != version {
					t.Errorf("%s: %v, want a *NotReady, FileTransport, found %q", what, err, version)
					continue
				}
				if msg := nr.Error(); !strings.Contains(msg, version) || !strings.Contains(msg, fileFixes) || !strings.Contains(nr.Fix(), "2.46") {
					t.Errorf("%s: %q, fix %q, want the version, %s and 2.46 named", what, msg, nr.Fix(), fileFixes)
				}
				if !slices.Equal(verbs, []string{"version"}) || strings.Count(log, "\n") != 1 || !strings.HasSuffix(log, " version\n") {
					t.Errorf("%s: the runs %q, the stand-in's log %q, want git version alone", what, verbs, log)
				}
			}
		}
		if verbs, _, err := run(version, lsRemote("https"), remotes["an https remote"]); err != nil || !slices.Equal(verbs, []string{"config-hooks", "ls-remote"}) {
			t.Errorf("git %s, an https remote, Transports https: %v, runs %q, want it run", version, err, verbs)
		}
	}
	for _, version := range fixed {
		for name, remote := range remotes {
			if verbs, _, err := run(version, lsRemote("file"), remote); err != nil || !slices.Equal(verbs, []string{"version", "config-hooks", "ls-remote"}) {
				t.Errorf("git %s, %s, Transports file: %v, runs %q, want it run", version, name, err, verbs)
			}
		}
	}
}
