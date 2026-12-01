package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-testkit/fake"
)

// TestProgramsAnswersEachProgramKeyByScopeAndUse: a real git's configuration with a key of each Use
// in the local file, one in config.worktree, one behind a local include.path and one in WithHome's
// global file is answered by the scope git read each from and its Use, in git's order; a key off
// the table is left out, as is every row of the command scope, though each run carries gitrun's
// pins; a key written in capitals is found, in git's own case; a value is one line with no escape
// sequence; an extraHeader's value is empty and a proxy's has no user or password.
//
// What it costs when this fails: a caller that refuses a fetch or a checkout on a program key misses
// one an agent wrote, or is handed the account's token.
func TestProgramsAnswersEachProgramKeyByScopeAndUse(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), "[core]\n\tpager = gpager\n[user]\n\tname = A U Thor\n", 0o600)
	g := newGit(t, gittest.GitPath(t), &runs{}, WithHome(home))
	dir := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	appendConfig(t, dir, strings.Join([]string{
		"[extensions]\n\tworktreeConfig = true",
		"[core]\n\tsshCommand = fetchprog\n\thooksPath = hookdir",
		"[merge \"m\"]\n\tdriver = mergeprog",
		"[diff \"d\"]\n\ttextconv = readprog",
		"[include]\n\tpath = inc",
		"[Filter.X]\n\tSmudge = old",
		"[Filter \"X\"]\n\tSmudge = new",
		"[alias]\n\tst = \"\x1b[31mstatus\\nmore\"",
		"[http]\n\textraHeader = Authorization: Bearer secret",
		"[http \"https://example.com/\"]\n\tproxy = http://user:secret@proxy.example:3128/",
		"[remote \"origin\"]\n\tproxy = user@proxy.example:1080",
		"[user]\n\temail = author@example.com",
		"",
	}, "\n"))
	writeFile(t, filepath.Join(dir, ".git", "inc"), "[url \"https://example.com/\"]\n\tinsteadOf = ex:\n", 0o600)
	writeFile(t, filepath.Join(dir, ".git", "config.worktree"), "[core]\n\tfsmonitor = wtprog\n", 0o600)
	got, err := g.Programs(t.Context(), dir)
	want := []Setting{
		{"global", "core.pager", "gpager", UseRead},
		{"local", "core.sshcommand", "fetchprog", UseFetch},
		{"local", "core.hookspath", "hookdir", UseHook},
		{"local", "merge.m.driver", "mergeprog", UseCheckout},
		{"local", "diff.d.textconv", "readprog", UseRead},
		{"local", "url.https://example.com/.insteadof", "ex:", UseFetch},
		{"local", "filter.x.smudge", "old", UseCheckout},
		{"local", "filter.X.smudge", "new", UseCheckout},
		{"local", "alias.st", "statusmore", UseRead},
		{"local", "http.extraheader", "", UseFetch},
		{"local", "http.https://example.com/.proxy", "http://proxy.example:3128/", UseFetch},
		{"local", "remote.origin.proxy", "proxy.example:1080", UseFetch},
		{"worktree", "core.fsmonitor", "wtprog", UseRead},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Programs: %+v, %v\nwant %+v", got, err, want)
	}
	for _, s := range got {
		if s.Scope == "command" || strings.Contains(s.Value, "secret") {
			t.Errorf("Programs answered %+v: a pin of gitrun's, or a secret", s)
		}
	}
}

// TestProgramsRunsOnlyOnAGitThatReadsScopes: on a git that reports 2.25.0, below gitrun's floor and
// below the 2.26 that --show-scope needs, Programs is a *NotReady, TooOld, and only version runs.
// Planted failure: Programs skipping the band.
func TestProgramsRunsOnlyOnAGitThatReadsScopes(t *testing.T) {
	t.Parallel()
	ran := &runs{}
	g := newGit(t, versioned(t, "git version 2.25.0\n"), ran)
	if got, err := g.Programs(t.Context(), t.TempDir()); !isNotReady(err, TooOld) || got != nil {
		t.Errorf("Programs on 2.25.0: %+v, %v, want a *NotReady, TooOld", got, err)
	}
	if got := ran.verbs(); !slices.Equal(got, []string{"version"}) {
		t.Errorf("Programs on 2.25.0 ran %q, want version alone", got)
	}
}

// TestProgramsPastTheCapIsNoShortList: a configuration that prints past 4 MiB is ErrPastCap, with
// no list. Planted failure: verbPrograms with no cap of its own (maxStdout's 64 KiB turns a large
// but real configuration away).
func TestProgramsPastTheCapIsNoShortList(t *testing.T) {
	t.Parallel()
	g := newGit(t, standIn(t, fake.When("* version", fake.Out(gitVersion)), fake.Flood("local\x00core.pager\nless\x00")), &runs{})
	if got, err := g.Programs(t.Context(), t.TempDir()); !errors.Is(err, ErrPastCap) || got != nil {
		t.Errorf("Programs past the cap: %d settings, %v, want ErrPastCap and none", len(got), err)
	}
	big := strings.Repeat("local\x00core.pager\nless\x00", (maxStdout/22)+1)
	g = newGit(t, standIn(t, fake.When("* version", fake.Out(gitVersion)), fake.Out(big)), &runs{})
	if got, err := g.Programs(t.Context(), t.TempDir()); err != nil || len(got) != maxStdout/22+1 {
		t.Errorf("Programs of %d bytes: %d settings, %v, want each", len(big), len(got), err)
	}
}

// TestProgramsRefusesOutputGitDoesNotPrint: a scope or an entry not ended by NUL, a scope git does
// not print, an entry with no key, or a program key's value that is not UTF-8 is an error, with no
// list; a value not UTF-8 of a key off the table is not read. Planted failure: parsePrograms taking
// any scope.
func TestProgramsRefusesOutputGitDoesNotPrint(t *testing.T) {
	t.Parallel()
	for name, out := range map[string]string{
		"a scope with no NUL":        "local",
		"an entry with no NUL":       "local\x00core.pager\nless",
		"a scope git does not print": "unknown\x00core.pager\nless\x00",
		"an empty scope":             "\x00core.pager\nless\x00",
		"no key":                     "local\x00\nless\x00",
		"a value not UTF-8":          "local\x00core.pager\nl\xffss\x00",
		"a key not UTF-8":            "local\x00alias.\xff\nx\x00",
	} {
		if got, err := parsePrograms([]byte(out)); err == nil || got != nil {
			t.Errorf("%s: %+v, %v, want an error and no list", name, got, err)
		}
	}
	if got, err := parsePrograms([]byte("local\x00user.name\n\xff\x00local\x00core.pager\x00")); err != nil || !slices.Equal(got, []Setting{{"local", "core.pager", "", UseRead}}) {
		t.Errorf("a key off the table not UTF-8, and a key with no value: %+v, %v", got, err)
	}
}

// TestEachKeyMatchesItsRowAlone: each form of a row matches the keys it names, in any case of the
// section and the name, and no other. Planted failure: matches ignoring a row's subsection.
func TestEachKeyMatchesItsRowAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		row, key string
		want     bool
	}{
		{"core.editor", "core.editor", true},
		{"core.editor", "CORE.Editor", true},
		{"core.editor", "core.x.editor", false},
		{"core.editor", "core.editorx", false},
		{"remote.<name>.vcs", "remote.a.b.vcs", true},
		{"remote.<name>.vcs", "remote.vcs", false},
		{"remote.<name>.vcs", "remotex.a.vcs", false},
		{"hook.[<name>.]command", "hook.command", true},
		{"hook.[<name>.]command", "hook.a.COMMAND", true},
		{"hook.[<name>.]command", "hook.a.enabled", false},
		{"pager.<cmd>", "pager.log", true},
		{"pager.<cmd>", "pager.a.log", false},
		{"credential.*", "credential.https://a/.helper", true},
		{"credential.*", "credential.helper", true},
		{"alias.*", "aliasx.st", false},
	} {
		if got := (programKey{key: c.row}).matches(c.key); got != c.want {
			t.Errorf("%q matches %q: %v, want %v", c.row, c.key, got, c.want)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"http://u:p@h:1/x@y", "http://h:1/x@y"},
		{"u:p@a@h:1", "h:1"},
		{"h:1", "h:1"},
		{"socks5://h", "socks5://h"},
	} {
		if got := noUserinfo(c.in); got != c.want {
			t.Errorf("noUserinfo(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestTheKeyTableIsTheDocsTable: the key table is docs/gitrun.md's "Every key whose value git runs",
// key for key and Use for Use, so a key added to one without the other fails, and every row's form
// is one matches reads. Planted failure: a row dropped from programKeys.
func TestTheKeyTableIsTheDocsTable(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(filepath.Join("..", "docs", "gitrun.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(text), "\n## Every key whose value git runs\n")
	section, _, _ = strings.Cut(section, "\n## ")
	quoted := regexp.MustCompile("`([^`]+)`")
	doc := map[string]string{}
	for line := range strings.SplitSeq(section, "\n") {
		cells := strings.Split(line, " | ")
		if !strings.HasPrefix(line, "| ") || len(cells) != 3 || strings.HasPrefix(line, "| Key ") {
			continue
		}
		use := strings.TrimSuffix(cells[2], " |")
		for _, m := range quoted.FindAllStringSubmatch(cells[0], -1) {
			if had, ok := doc[m[1]]; ok && had != use {
				t.Errorf("docs/gitrun.md gives %s two uses, %s and %s", m[1], had, use)
			}
			doc[m[1]] = use
		}
	}
	form := regexp.MustCompile(`^[a-z]+\.(\*|<[a-z]+>|(<[a-z]+>\.|\[<[a-z]+>\.\])?[a-zA-Z]+)$`)
	seen := map[string]bool{}
	for _, p := range programKeys() {
		if !form.MatchString(p.key) || seen[p.key] {
			t.Errorf("the row %q is twice, or of no form matches reads", p.key)
		}
		seen[p.key] = true
		if use, ok := doc[p.key]; !ok || use != p.use.String() {
			t.Errorf("the row %q, %s: docs/gitrun.md gives %q (%v)", p.key, p.use, use, ok)
		}
	}
	for key, use := range doc {
		if !seen[key] {
			t.Errorf("docs/gitrun.md names %s, %s, which the key table lacks", key, use)
		}
	}
}
