package gitrun

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestFormatPrettyIsWhetherAnyScopeSetsIt: FormatPretty is false where no scope sets format.pretty,
// and true where the repository's own configuration sets it, a file its include.path names sets
// it, a linked work tree's config.worktree sets it, or the account's does, under WithHome; the
// same home without WithHome is not read. A configuration git cannot parse, which git config
// exits 128 on, is an error that holds the *Exited, and false.
//
// What it costs when this fails: a caller that reads git log's default format as its own reads
// commits through a format the repository chose, in a scope FormatPretty did not read.
func TestFormatPrettyIsWhetherAnyScopeSetsIt(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)
	set := "[format]\n\tpretty = format:%s\n"
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), set, 0o600)
	for _, c := range []struct {
		name string
		home bool
		want bool
	}{
		{"none", false, false},
		{"local", false, true},
		{"include.path", false, true},
		{"a linked work tree's config.worktree", false, true},
		{"the account's, under WithHome", true, true},
		{"the account's, without WithHome", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
			root := repo
			switch c.name {
			case "local":
				appendConfig(t, repo, set)
			case "include.path":
				writeFile(t, filepath.Join(repo, ".git", "inc"), set, 0o600)
				appendConfig(t, repo, "[include]\n\tpath = inc\n")
			case "a linked work tree's config.worktree":
				root = linkedWorktree(t, repo, set)
			}
			var opts []Option
			if c.home {
				opts = append(opts, WithHome(home))
			}
			got, err := newGit(t, git, &runs{}, opts...).FormatPretty(t.Context(), root)
			if err != nil || got != c.want {
				t.Errorf("FormatPretty: %t, %v, want %t", got, err, c.want)
			}
		})
	}

	t.Run("a configuration git cannot parse", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		appendConfig(t, repo, "[format\n")
		got, err := newGit(t, git, &runs{}).FormatPretty(t.Context(), repo)
		if _, ok := errors.AsType[*Exited](err); !ok || got {
			t.Errorf("FormatPretty of a configuration git cannot parse: %t, %v, want false and an *Exited", got, err)
		}
	})
}
