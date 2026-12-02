package gitrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestWorkDiffersAnswersWhetherAPathDiffers: in a repository whose attributes give every path the
// diff driver x, with diff.x.textconv, diff.x.command and diff.external naming a program, and
// whose core.hooksPath and .git/hooks hold reference-transaction and post-index-change, WorkDiffers
// against HEAD answers false for a.txt unchanged, true once a byte of it changes, true for a list
// whose first path neither side holds and whose second is a.txt, false for that first path alone,
// and true once a.txt is gone from the work tree. No paths answers false and starts nothing. A clean
// filter and a process filter the repository's own configuration defines for a.txt's attribute
// are each a *NotReady, FilterConfig. A checked-out submodule whose file changed answers false,
// and its own clean filter never runs. A path read as a pathspec, :(glob)a, *.txt, a?, [a] or
// a\b, and a commit that starts with -, are an ErrValue and start nothing; a commit naming
// nothing is a *Missing. No answer leaves a mark.
//
// What it costs when this fails: a hatch check reads a changed file as the committed one and
// passes it, or reads a path of the repository's choosing through a pathspec's magic; or a check
// of a cloned repository runs a filter, a diff program or a hook it names.
func TestWorkDiffersAnswersWhetherAPathDiffers(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})

	t.Run("a file, as it changes", func(t *testing.T) {
		t.Parallel()
		repo, prog, mark := planted(t)
		writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* diff=x\n", 0o600)
		appendConfig(t, repo, fmt.Sprintf("[diff \"x\"]\n\ttextconv = %[1]s\n\tcommand = %[1]s\n[diff]\n\texternal = %[1]s\n", slash(prog)))
		hooks := t.TempDir()
		plantConfig(t, repo, hooks)
		plantHooks(t, hooks, mark)
		plantHooks(t, filepath.Join(repo, ".git", "hooks"), mark)
		check := func(what string, paths []string, want bool) {
			t.Helper()
			got, err := g.WorkDiffers(t.Context(), repo, "HEAD", paths)
			noMark(t, "WorkDiffers, "+what, mark, err)
			if err != nil || got != want {
				t.Errorf("WorkDiffers, %s %q = %t, %v, want %t", what, paths, got, err, want)
			}
		}
		check("a.txt unchanged", []string{"a.txt"}, false)
		writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
		check("a.txt changed", []string{"a.txt"}, true)
		check("a path neither side holds, then a.txt changed", []string{"nosuch.txt", "a.txt"}, true)
		check("a path neither side holds", []string{"nosuch.txt"}, false)
		if err := os.Remove(filepath.Join(repo, "a.txt")); err != nil {
			t.Fatal(err)
		}
		check("a.txt gone from the work tree", []string{"a.txt"}, true)
	})

	for _, key := range []string{"clean", "process"} {
		t.Run("a local "+key+" filter", func(t *testing.T) {
			t.Parallel()
			repo, prog, mark := planted(t)
			writeFile(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=x\n", 0o600)
			appendConfig(t, repo, "[filter \"x\"]\n\t"+key+" = "+slash(prog)+"\n")
			writeFile(t, filepath.Join(repo, "a.txt"), "b\n", 0o600)
			got, err := g.WorkDiffers(t.Context(), repo, "HEAD", []string{"a.txt"})
			noMark(t, "WorkDiffers, a local "+key+" filter", mark, err)
			if !isNotReady(err, FilterConfig) {
				t.Errorf("WorkDiffers, a local %s filter: %t, %v, want a *NotReady, FilterConfig", key, got, err)
			}
		})
	}

	t.Run("a checked-out submodule", func(t *testing.T) {
		t.Parallel()
		repo, prog, mark := planted(t)
		inner := gittest.Repo(t, map[string]string{"s.txt": "s\n"}, nil)
		sub := filepath.Join(repo, "sub")
		gittest.Clone(t, inner, sub, 0)
		hostGit(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+strings.TrimSpace(hostGit(t, sub, "rev-parse", "HEAD"))+",sub")
		hostGit(t, repo, "commit", "-q", "-m", "a submodule")
		writeFile(t, filepath.Join(sub, ".git", "info", "attributes"), "* filter=x\n", 0o600)
		appendConfig(t, sub, "[filter \"x\"]\n\tclean = "+slash(prog)+"\n")
		writeFile(t, filepath.Join(sub, "s.txt"), "changed\n", 0o600)
		got, err := g.WorkDiffers(t.Context(), repo, "HEAD", []string{"sub"})
		noMark(t, "WorkDiffers, a checked-out submodule", mark, err)
		if err != nil || got {
			t.Errorf("WorkDiffers, a checked-out submodule whose file changed = %t, %v, want false", got, err)
		}
	})

	t.Run("a commit naming nothing", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		got, err := g.WorkDiffers(t.Context(), repo, "nosuch", []string{"a.txt"})
		if _, ok := errors.AsType[*Missing](err); !ok || got {
			t.Errorf("WorkDiffers against nosuch = %t, %v, want a *Missing", got, err)
		}
	})

	t.Run("a dash, a pathspec or no paths", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		logPath, log := logged(t)
		none := &runs{}
		lg := newGit(t, logPath, none)
		for _, p := range []string{":(glob)a", ":a.txt", "*.txt", "a?", "[a]", `a\b`} {
			if got, err := lg.WorkDiffers(t.Context(), repo, "HEAD", []string{"a.txt", p}); !errors.Is(err, ErrValue) || got {
				t.Errorf("WorkDiffers of %q = %t, %v, want ErrValue", p, got, err)
			}
		}
		if got, err := lg.WorkDiffers(t.Context(), repo, "-x", []string{"a.txt"}); !errors.Is(err, ErrValue) || got {
			t.Errorf("WorkDiffers against -x = %t, %v, want ErrValue", got, err)
		}
		if got, err := lg.WorkDiffers(t.Context(), repo, "HEAD", nil); err != nil || got {
			t.Errorf("WorkDiffers of no paths = %t, %v, want false", got, err)
		}
		startedNothing(t, "WorkDiffers handed a dash, a pathspec or no paths", log, none)
	})
}
