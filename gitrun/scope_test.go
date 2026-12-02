package gitrun

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestTheScopeReadsAnswerEachScopesOwnValues: a real git, under WithHome, answers HooksPaths with
// the home's core.hooksPath, the local ones (one holding a newline) and a linked work tree's, each
// with its scope, in git's order; ScopeValues answers each scope's alone, and
// extensions.worktreeConfig as "true"; a repository with no key answers empty lists.
//
// What it costs when this fails: hatch arms its hooks in one scope while git runs another's, or
// reads a scope's key from the wrong file.
func TestTheScopeReadsAnswerEachScopesOwnValues(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	appendConfig(t, repo, "[core]\n\thooksPath = /l\n\thooksPath = \"/l\\nx\"\n")
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), "[core]\n\thooksPath = /g\n", 0o600)
	wt := linkedWorktree(t, repo, "[core]\n\thooksPath = /w\n")
	g := newGit(t, gittest.GitPath(t), &runs{}, WithHome(home))

	paths, err := g.HooksPaths(ctx, wt)
	want := []Scoped{{ScopeGlobal, "/g"}, {ScopeLocal, "/l"}, {ScopeLocal, "/l\nx"}, {ScopeWorktree, "/w"}}
	if err != nil || !reflect.DeepEqual(paths, want) {
		t.Errorf("HooksPaths of the linked work tree = %+v, %v, want %+v", paths, err, want)
	}
	for _, c := range []struct {
		root  string
		scope Scope
		key   ScopeKey
		want  []string
	}{
		{wt, ScopeGlobal, HooksPathKey, []string{"/g"}},
		{wt, ScopeLocal, HooksPathKey, []string{"/l", "/l\nx"}},
		{wt, ScopeWorktree, HooksPathKey, []string{"/w"}},
		{repo, ScopeWorktree, HooksPathKey, nil},
		{repo, ScopeLocal, WorktreeConfigKey, []string{"true"}},
		{repo, ScopeGlobal, WorktreeConfigKey, nil},
	} {
		got, err := g.ScopeValues(ctx, c.root, c.scope, c.key)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("ScopeValues %v %d in %s = %q, %v, want %q", c.scope, c.key, filepath.Base(c.root), got, err, c.want)
		}
	}

	plain := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	none := newGit(t, gittest.GitPath(t), &runs{})
	if got, err := none.HooksPaths(ctx, plain); err != nil || got != nil {
		t.Errorf("HooksPaths with none set = %+v, %v, want none", got, err)
	}
	if got, err := none.ScopeValues(ctx, plain, ScopeLocal, HooksPathKey); err != nil || got != nil {
		t.Errorf("ScopeValues local with none set = %q, %v, want none", got, err)
	}
	if got, err := none.ScopeHookKeys(ctx, plain, ScopeLocal); err != nil || got != nil {
		t.Errorf("ScopeHookKeys local with none set = %q, %v, want none", got, err)
	}
}

// TestScopeHookKeysAnswersAnIncludeAndNotWhatItIncludes: in a repository whose local config sets
// a hook key, include.path and an includeIf path, each naming a file that sets hook.z.command,
// ScopeHookKeys of the local scope answers the three keys the file holds, and not hook.z.command.
//
// What it costs when this fails: a key an included file sets reads as the scope's own, so hatch
// takes a file it cannot read whole for one it has read.
func TestScopeHookKeysAnswersAnIncludeAndNotWhatItIncludes(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	writeFile(t, filepath.Join(repo, ".git", "inc"), "[hook \"z\"]\n\tcommand = /x\n", 0o600)
	appendConfig(t, repo, "[hook \"a\"]\n\tevent = pre-commit\n[include]\n\tpath = inc\n[includeIf \"onbranch:main\"]\n\tpath = inc\n")
	g := newGit(t, gittest.GitPath(t), &runs{})
	got, err := g.ScopeHookKeys(t.Context(), repo, ScopeLocal)
	if want := []string{"hook.a.event", "include.path", "includeif.onbranch:main.path"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("the local scope's hook keys: %q, %v, want %q", got, err, want)
	}
}

// TestAScopeReadOfNoScopeOrKeyStartsNothing: ScopeHookKeys and ScopeValues of the zero Scope, of
// ScopeCommand or of a Scope past the list, and ScopeValues of the zero ScopeKey or one past the
// list, are ErrValue, and no git starts.
//
// What it costs when this fails: a read of a scope no file holds runs config with no scope, which
// reads every file and follows includes, and answers it as one scope's.
func TestAScopeReadOfNoScopeOrKeyStartsNothing(t *testing.T) {
	t.Parallel()
	path, log := logged(t)
	r := &runs{}
	g := newGit(t, path, r)
	ctx, root := t.Context(), t.TempDir()
	for _, s := range []Scope{0, ScopeCommand, ScopeCommand + 1} {
		if _, err := g.ScopeHookKeys(ctx, root, s); !errors.Is(err, ErrValue) {
			t.Errorf("ScopeHookKeys %v: %v, want ErrValue", s, err)
		}
		if _, err := g.ScopeValues(ctx, root, s, HooksPathKey); !errors.Is(err, ErrValue) {
			t.Errorf("ScopeValues %v: %v, want ErrValue", s, err)
		}
	}
	for _, k := range []ScopeKey{0, WorktreeConfigKey + 1} {
		if _, err := g.ScopeValues(ctx, root, ScopeLocal, k); !errors.Is(err, ErrValue) {
			t.Errorf("ScopeValues local %d: %v, want ErrValue", k, err)
		}
	}
	startedNothing(t, "a scope read of no scope or key", log, r)
}

// TestTheScopeReadersRefuseOutputGitDoesNotPrint: a scope git does not print, a scope with no
// value, a record not ended by NUL, a key not asked for and a boolean other than true or false
// are errors with no answer; what git prints is read as it is.
//
// What it costs when this fails: output cut short or of another key reads as a scope's keys.
func TestTheScopeReadersRefuseOutputGitDoesNotPrint(t *testing.T) {
	t.Parallel()
	if got, err := parseScoped([]byte("local\x00\x00command\x00/c\x00")); err != nil || !reflect.DeepEqual(got, []Scoped{{ScopeLocal, ""}, {ScopeCommand, "/c"}}) {
		t.Errorf("parseScoped: %+v, %v", got, err)
	}
	for _, out := range []string{"repo\x00/a\x00", "local\x00", "local\x00/a", "Local\x00/a\x00"} {
		if got, err := parseScoped([]byte(out)); err == nil || got != nil {
			t.Errorf("parseScoped %q: %+v, %v, want an error", out, got, err)
		}
	}
	for _, out := range []string{"core.hookspath\x00", "hook.a.event", "hooks.a\x00"} {
		if got, err := parseHookKeys([]byte(out)); err == nil || got != nil {
			t.Errorf("parseHookKeys %q: %q, %v, want an error", out, got, err)
		}
	}
	for _, out := range []string{"yes\x00", "true", "1\x00"} {
		if got, err := parseScopeValues([]byte(out), true); err == nil || got != nil {
			t.Errorf("parseScopeValues %q as a boolean: %q, %v, want an error", out, got, err)
		}
	}
	if got, err := parseScopeValues([]byte("yes\x00\x00"), false); err != nil || !slices.Equal(got, []string{"yes", ""}) {
		t.Errorf("parseScopeValues: %q, %v", got, err)
	}
}
