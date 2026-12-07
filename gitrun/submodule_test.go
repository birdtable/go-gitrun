package gitrun

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
)

// TestAFetchRunsNoHookASubmodulesConfigurationNames: a real git's fetch through gitrun under
// Writes, in a repository with a populated submodule and submodule.recurse set, whose remote moves
// the submodule's gitlink to a commit the submodule has not fetched, runs, leaves no mark of the
// hook the submodule's own configuration names for reference-transaction (with parallel under the
// event's own name, as templateHook's config does, so the hook.<event>.enabled pin that 2.55 and
// later read does not stop it on its own), and fetches nothing into the submodule: gitrun's pins
// hold recursion off, which the hook read before the verb, run in the repository, cannot see past.
//
// What it costs when this fails: fetch's on-demand recursion runs git in the submodule, which
// reads the submodule's own configuration, and a hook it names runs on the caller's behalf.
func TestAFetchRunsNoHookASubmodulesConfigurationNames(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)
	local := []string{"-c", "protocol.file.allow=always"}
	sub := gittest.Repo(t, map[string]string{"s.txt": "s\n"}, nil)
	origin := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	hostGit(t, origin, append(local, "submodule", "add", "-q", "--", sub, "sub")...)
	hostGit(t, origin, "commit", "-q", "-m", "sub")
	work := filepath.Join(t.TempDir(), "work")
	hostGit(t, t.TempDir(), append(local, "clone", "-q", "--recurse-submodules", "--", origin, work)...)

	// the remote moves the gitlink to a commit the work tree's submodule has not fetched
	writeFile(t, filepath.Join(sub, "s.txt"), "t\n", 0o600)
	hostGit(t, sub, "commit", "-q", "-a", "-m", "t")
	moved := strings.TrimSpace(hostGit(t, sub, "rev-parse", "HEAD"))
	hostGit(t, filepath.Join(origin, "sub"), "pull", "-q", "--ff-only")
	hostGit(t, origin, "commit", "-q", "-a", "-m", "bump")

	_, prog, mark := planted(t)
	inSub := filepath.Join(work, "sub")
	hostGit(t, inSub, "config", "hook.reference-transaction.parallel", "true")
	hostGit(t, inSub, "config", "hook.probe.command", slash(prog))
	hostGit(t, inSub, "config", "hook.probe.event", "reference-transaction")
	hostGit(t, work, "config", "submodule.recurse", "true")

	g := newGit(t, git, &runs{})
	v := Verb{Name: "fetch", Args: words("fetch", "-q", "origin"), Max: maxStdout, Writes: true, Transports: []string{"file"}}
	_, err := g.Run(t.Context(), work, v, Input{Hooks: value(t, Path(), t.TempDir())})
	noMark(t, "fetch with a populated submodule", mark, err)
	if err != nil {
		t.Errorf("fetch with a populated submodule: %v, want the run", err)
	}
	c := proc.Cmd{Path: git, Args: []string{"cat-file", "-e", moved + "^{commit}"}, Dir: inSub, Env: gittest.Git(t.TempDir()), Timeout: time.Minute, MaxOutput: maxListing, Drain: drain}
	if res, err := proc.Run(t.Context(), c); err != nil || res.Code == 0 {
		t.Errorf("fetch with a populated submodule: the submodule has %s (%v), fetched into it", moved, err)
	}
}
