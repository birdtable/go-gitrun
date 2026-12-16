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
// sequence; an extraHeader's and a credential key's value is empty; a url, http or credential key's
// subsection, and a proxy's, a remote's url and pushurl and a url key's value, have no user or
// password, an escape sequence inside the user's part, or one ending in the @, among them.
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
		"[remote \"origin\"]\n\tproxy = user@proxy.example:1080\n\turl = https://x-access-token:secret@git.example/o/r.git\n\tpushurl = git@git.example:o/r.git",
		"[remote \"up\"]\n\tproxy = \"http://user:secret\x1b[1@proxy.example\"\n\turl = \"https://user:secret\x1b[1/x@example.com/o/r.git\"",
		"[url \"https://x-access-token:secret@example.com/o/\"]\n\tinsteadOf = https://example.com/o/",
		"[url \"https://example.org/\"]\n\tpushInsteadOf = https://user:secret@example.org/",
		"[http \"https://user:secret@example.net/\"]\n\tsslCert = cert.pem\n\tcurloptResolve = example.net:443:127.0.0.1",
		"[credential]\n\thelper = store",
		"[credential \"https://user:secret@example.net\"]\n\thelper = \"!f() { echo password=secret; }; f\"",
		"[gc]\n\trecentObjectsHook = gcprog",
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
		{"local", "remote.origin.url", "https://git.example/o/r.git", UseFetch},
		{"local", "remote.origin.pushurl", "git.example:o/r.git", UseFetch},
		{"local", "remote.up.proxy", "http://proxy.example", UseFetch},
		{"local", "remote.up.url", "https://example.com/o/r.git", UseFetch},
		{"local", "url.https://example.com/o/.insteadof", "https://example.com/o/", UseFetch},
		{"local", "url.https://example.org/.pushinsteadof", "https://example.org/", UseFetch},
		{"local", "http.https://example.net/.sslcert", "cert.pem", UseFetch},
		{"local", "http.https://example.net/.curloptresolve", "example.net:443:127.0.0.1", UseFetch},
		{"local", "credential.helper", "", UseFetch},
		{"local", "credential.https://example.net.helper", "", UseFetch},
		{"local", "gc.recentobjectshook", "gcprog", UseFetch},
		{"worktree", "core.fsmonitor", "wtprog", UseCheckout},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Programs: %+v, %v\nwant %+v", got, err, want)
	}
	for _, s := range got {
		if s.Scope == "command" || strings.Contains(s.Key+s.Value, "secret") {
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

// TestProgramsReadsNoRepositoryAsNone: where git reads no repository's configuration, Programs is
// a *NotReady, NoRepository, and no list, though git exits 0 with the account's rows and gitrun's
// pins: a real git in a folder outside any repository, and in a bare repository's folder, which
// Programs reads as none (safe.bareRepository=explicit); and a stand-in printing what git 2.56.0
// prints in a repository another user owns (probed with GIT_TEST_ASSUME_DIFFERENT_OWNER=1: no
// row), a global row here. Planted failure: Programs answering the list whatever its scopes.
//
// What it costs when this fails: a consumer that refuses on a row sees none in a read that never
// reached the clone's configuration, and goes on.
func TestProgramsReadsNoRepositoryAsNone(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".gitconfig"), "[core]\n\tpager = gpager\n", 0o600)
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	ctx := t.Context()
	bare := filepath.Join(t.TempDir(), "bare")
	if err := os.Mkdir(bare, 0o750); err != nil {
		t.Fatal(err)
	}
	initBare := Verb{Name: "init", Args: []Arg{Word("init"), Word("-q"), Word("--bare"), Slot(Path())}, Max: maxStdout, Writes: true}
	if _, err := r.g.Run(ctx, r.dir, initBare, Input{Hooks: r.hooks}, value(t, Path(), bare)); err != nil {
		t.Fatalf("init --bare: %v", err)
	}
	appendConfig(t, bare, "[core]\n\tsshCommand = fetchprog\n")
	g := newGit(t, gittest.GitPath(t), &runs{}, WithHome(home))
	other := newGit(t, standIn(t, fake.When("* version", fake.Out(gitVersion)), fake.Out("global\x00core.pager\ngpager\x00")), &runs{})
	for _, c := range []struct {
		name string
		g    *Git
		root string
	}{{"outside any repository", g, t.TempDir()}, {"a bare repository", g, bare}, {"another user's repository", other, r.dir}} {
		if got, err := c.g.Programs(ctx, c.root); !isNotReady(err, NoRepository) || got != nil {
			t.Errorf("Programs %s: %+v, %v, want a *NotReady, NoRepository", c.name, got, err)
		}
	}
	if got, err := g.Programs(ctx, r.dir); err != nil || len(got) != 1 {
		t.Errorf("Programs of a repository with the same home: %+v, %v, want the global row", got, err)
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
		if got, _, err := parsePrograms([]byte(out)); err == nil || got != nil {
			t.Errorf("%s: %+v, %v, want an error and no list", name, got, err)
		}
	}
	if got, local, err := parsePrograms([]byte("local\x00user.name\n\xff\x00local\x00core.pager\x00")); err != nil || !local || !slices.Equal(got, []Setting{{"local", "core.pager", "", UseRead}}) {
		t.Errorf("a key off the table not UTF-8, and a key with no value: %+v, %v, %v", got, local, err)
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

// TestTheDiskListIsTheDocsList: the disk list is docs/gitrun.md's "The disk list", key for key, so
// a key added to one without the other fails; every key is of fixed parts alone, no section.* and
// no section.<x> as a whole name; and a key of each is a row of the key table, so the list names no
// key Programs does not answer. Planted failure: core.askPass added to diskKeys.
func TestTheDiskListIsTheDocsList(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(filepath.Join("..", "docs", "gitrun.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(text), "\nThe disk list, ")
	list, _, _ = strings.Cut(strings.Join(strings.Fields(list), " "), " Off it, ")
	var doc []string
	for _, m := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(list, -1) {
		doc = append(doc, m[1])
	}
	if !slices.Equal(doc, diskKeys()) {
		t.Errorf("docs/gitrun.md's disk list is %q; diskKeys is %q", doc, diskKeys())
	}
	form := regexp.MustCompile(`^[a-z]+\.(<[a-z]+>\.|\[<[a-z]+>\.\])?[a-zA-Z]+$`)
	sub := regexp.MustCompile(`\[?<[a-z]+>\.\]?`)
	for _, k := range diskKeys() {
		key := sub.ReplaceAllString(k, "s.")
		if _, ok := programUse(key); !form.MatchString(k) || !ok || !onDiskList(key) {
			t.Errorf("the disk list's %q is not of fixed parts alone, or its key %q is no row of the table", k, key)
		}
	}
}

// TestProgramsFormTellsOnlyTheTable: what a config-programs run puts on disk holds no value of a
// key outside the key table and no user or password of an address, in a key or a value; a listing
// with a row of the table off the disk list, a header, a credential key or an smtp password, or a
// key that still holds an @, is not put on disk; what is put reads as the listing does to every
// reader of it (parsePrograms, ignoresCase, includeKey); a listing whose only local row is off the
// table still reads as a repository's; and a listing with a local include key or a fetch.bundleURI
// is not put on disk.
//
// What it costs when this fails: a token or a password from the configuration sits in the store,
// or a new process reads a repository's configuration from the store other than git lists it.
func TestProgramsFormTellsOnlyTheTable(t *testing.T) {
	t.Parallel()
	listing := func(rows ...string) []byte { return []byte(strings.Join(rows, "\x00") + "\x00") }
	rows := []struct {
		name    string
		out     []byte
		secrets []string
		put     bool
	}{
		{"every kind of value on the list", listing(
			"global", "remote.up.url\nhttps://acme:S-PW"+userAt+"example.invalid/x.git",
			"local", "url.https://acme:S-BASE"+userAt+"example.invalid/.insteadof\nhttps://example.invalid/",
			"global", "http.proxy\nhttp://acme:S-PROXY"+userAt+"example.invalid:3128",
			"local", "acme.token\nS-OFF",
			"command", "http.extraheader\nS-CMD",
			"local", "core.ignorecase\nyes",
			"global", "core.editor\nvi",
		), []string{"S-PW", "S-BASE", "S-PROXY", "S-OFF", "S-CMD"}, true},
		{"a header", listing("global", "http.extraheader\nAuthorization: Bearer S-HDR", "global", "core.editor\nvi"), nil, false},
		{"a credential helper", listing("local", "credential.helper\nstore --file=/nowhere/S-CRED"), nil, false},
		{"an smtp password", listing("global", "sendemail.work.smtppass\nS-SMTP", "global", "core.editor\nvi"), nil, false},
		{"a remote named by an address with a user", listing("local", "remote.https://acme:S-NAME"+userAt+"example.invalid/r.url\nx"), nil, false},
		{"a local row off the table alone", listing("local", "user.name\nS-NAME", "global", "core.ignorecase"), []string{"S-NAME"}, true},
		{"no local row", listing("global", "core.editor\nvi", "global", "core.ignorecase\n0"), nil, true},
		{"a local include", listing("local", "include.path\nx", "local", "core.editor\nvi"), nil, false},
		{"a bundle uri", listing("global", "fetch.bundleuri\nhttps://example.invalid/b", "local", "core.editor\nvi"), nil, false},
		{"a listing git does not print", []byte("local\x00core.editor\nvi"), nil, false},
	}
	for _, row := range rows {
		form, ok := programsForm(row.out)
		if ok != row.put {
			t.Errorf("%s: programsForm put %v, want %v", row.name, ok, row.put)
		}
		if !ok {
			continue
		}
		for _, s := range row.secrets {
			if strings.Contains(string(form), s) {
				t.Errorf("%s: the form holds %s: %q", row.name, s, form)
			}
		}
		want, wantLocal, _ := parsePrograms(row.out)
		got, gotLocal, err := parsePrograms(form)
		if err != nil || gotLocal != wantLocal || !slices.Equal(got, want) {
			t.Errorf("%s: the form reads %v, local %v, %v; want %v, local %v", row.name, got, gotLocal, err, want, wantLocal)
		}
		if ignoresCase(form) != ignoresCase(row.out) || includeKey(form) != includeKey(row.out) {
			t.Errorf("%s: the form reads core.ignoreCase %v and include %q; the listing %v and %q", row.name,
				ignoresCase(form), includeKey(form), ignoresCase(row.out), includeKey(row.out))
		}
	}
}

// userAt ends an address's user and password; a test's address is written with it, so no line of
// the test reads as an email address.
const userAt = "@"
