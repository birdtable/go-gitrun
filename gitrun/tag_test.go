package gitrun

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// localRefs is every ref of repo and the object it names, one "<object> <ref>" line each, read by
// the host's git.
func localRefs(t *testing.T, repo string) []string {
	t.Helper()
	return strings.Fields(strings.ReplaceAll(hostGit(t, repo, "for-each-ref", "--format=%(objectname)/%(refname)"), "\n", " "))
}

// fetched fails t when a fetch-tag run is among r's runs.
func fetched(r *runs) bool { return slices.Contains(r.verbs(), "fetch-tag") }

// TestFetchTagFetchesTheOneTag: a real git's FetchTag of the annotated tag v1 from a remote by
// file:// writes refs/tags/v1 at the remote's tag object and no other ref, and no FETCH_HEAD; run
// again, it is nil and fetches nothing.
//
// What it costs when this fails: hatch's fetch of the tag it checks writes refs the caller never
// asked for, or a second fetch of the same tag fails a release already made.
func TestFetchTagFetchesTheOneTag(t *testing.T) {
	t.Parallel()
	repo, _, tag, _ := refsRemote(t)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r, WithHome(t.TempDir()))
	before := localRefs(t, repo)
	if err := g.FetchTag(t.Context(), repo, "origin", "v1"); err != nil {
		t.Fatalf("FetchTag of v1: %v", err)
	}
	if got, want := localRefs(t, repo), append(slices.Clone(before), tag+"/refs/tags/v1"); !sameSet(got, want) {
		t.Errorf("refs after FetchTag: %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "FETCH_HEAD")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("FETCH_HEAD after FetchTag: %v, want none", err)
	}
	if !fetched(r) {
		t.Errorf("FetchTag ran %q, want a fetch-tag", r.verbs())
	}
	again := &runs{}
	g = newGit(t, gittest.GitPath(t), again, WithHome(t.TempDir()))
	if err := g.FetchTag(t.Context(), repo, "origin", "v1"); err != nil {
		t.Errorf("FetchTag of v1 a second time: %v, want nil", err)
	}
	if fetched(again) {
		t.Errorf("FetchTag of a tag already here ran %q, want no fetch", again.verbs())
	}
}

// sameSet is whether a and b hold the same strings, in any order.
func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// TestFetchTagWritesNoRefTheConfigurationMaps: a real git's FetchTag, in a repository whose
// configuration maps every remote tag to a branch (remote.origin.fetch), follows every tag
// (remote.origin.tagOpt --tags), and prunes (fetch.prune, fetch.pruneTags, remote.origin.prune),
// with a local tag the remote has not, writes refs/tags/v1 alone: no branch the refspec maps, no
// other tag, the local tag kept, and no FETCH_HEAD; the fetch's argv holds each of --no-tags,
// --refmap=, --no-prune, --no-prune-tags and --no-write-fetch-head. Planted failure: the fetch
// without any one of them.
//
// What it costs when this fails: a fetch of one tag writes branches, tags or FETCH_HEAD the
// repository's configuration names, or deletes the caller's tags.
func TestFetchTagWritesNoRefTheConfigurationMaps(t *testing.T) {
	t.Parallel()
	repo, head, tag, _ := refsRemote(t)
	hostGit(t, repo, "update-ref", "refs/tags/localonly", "HEAD")
	appendConfig(t, repo, "\tfetch = +refs/tags/*:refs/heads/x/*\n\ttagOpt = --tags\n\tprune = true\n\tpruneTags = true\n"+
		"[fetch]\n\tprune = true\n\tpruneTags = true\n")
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r, WithHome(t.TempDir()))
	before := localRefs(t, repo)
	if err := g.FetchTag(t.Context(), repo, "origin", "v1"); err != nil {
		t.Fatalf("FetchTag of v1: %v", err)
	}
	if got, want := localRefs(t, repo), append(slices.Clone(before), tag+"/refs/tags/v1"); !sameSet(got, want) {
		t.Errorf("refs after FetchTag: %q, want %q (the remote's HEAD is %s)", got, want, head)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "FETCH_HEAD")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("FETCH_HEAD after FetchTag: %v, want none", err)
	}
	// git 2.56 prunes nothing for a fetch of one exact refspec, prune keys set or not, so no ref
	// shows the pins: the run's argv does.
	i := slices.IndexFunc(r.list(), func(x Ran) bool { return x.Verb == "fetch-tag" })
	if i < 0 {
		t.Fatalf("FetchTag ran %q, want a fetch-tag", r.verbs())
	}
	for _, opt := range []string{"--no-tags", "--refmap=", "--no-prune", "--no-prune-tags", "--no-write-fetch-head"} {
		if argv := r.list()[i].Argv; !slices.Contains(argv, opt) {
			t.Errorf("the fetch's argv %q lacks %s", argv, opt)
		}
	}
}

// TestFetchTagNeverMovesATag: a real git's FetchTag of v1, where the local v1 names the remote's
// HEAD commit and the remote's v1 a tag object, is an error matching fs.ErrExist that names both
// objects, leaves the local v1 where it was, and fetches nothing. Planted failure: the refspec
// with +, or the comparison of the two objects left out.
//
// What it costs when this fails: a fetch moves a tag the caller has, so a release checked against
// it is checked against the remote's object instead.
func TestFetchTagNeverMovesATag(t *testing.T) {
	t.Parallel()
	repo, _, tag, _ := refsRemote(t)
	hostGit(t, repo, "update-ref", "refs/tags/v1", "HEAD")
	local := strings.TrimSpace(hostGit(t, repo, "rev-parse", "refs/tags/v1"))
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r, WithHome(t.TempDir()))
	err := g.FetchTag(t.Context(), repo, "origin", "v1")
	if !errors.Is(err, fs.ErrExist) || !strings.Contains(err.Error(), local) || !strings.Contains(err.Error(), tag) {
		t.Errorf("FetchTag over a local v1 at %s: %v, want fs.ErrExist naming it and %s", local, err, tag)
	}
	if got := strings.TrimSpace(hostGit(t, repo, "rev-parse", "refs/tags/v1")); got != local {
		t.Errorf("the local v1 after FetchTag: %s, want %s", got, local)
	}
	if fetched(r) {
		t.Errorf("FetchTag over a local tag ran %q, want no fetch", r.verbs())
	}
}

// TestFetchTagOfATagTheRemoteHasNot: a real git's FetchTag of v9, which the remote has not, and of
// v1/x, below a tag it has, is an error matching fs.ErrNotExist that names the remote and the tag,
// and fetches nothing.
//
// What it costs when this fails: a tag that was never pushed reads as fetched.
func TestFetchTagOfATagTheRemoteHasNot(t *testing.T) {
	t.Parallel()
	repo, _, _, _ := refsRemote(t)
	r := &runs{}
	g := newGit(t, gittest.GitPath(t), r, WithHome(t.TempDir()))
	for _, name := range []string{"v9", "v1/x"} {
		err := g.FetchTag(t.Context(), repo, "origin", name)
		if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), `"origin"`) || !strings.Contains(err.Error(), fmt.Sprintf("%q", name)) {
			t.Errorf("FetchTag of %s: %v, want fs.ErrNotExist naming origin and the tag", name, err)
		}
	}
	if fetched(r) {
		t.Errorf("FetchTag of a tag the remote has not ran %q, want no fetch", r.verbs())
	}
}

// TestFetchTagRefusesABundleURI: a real git's FetchTag, where the repository's configuration or the
// account's sets fetch.bundleURI, is a *NotReady, BundleConfig, whose Found is the key, and starts
// no ls-remote and no fetch. Planted failure: the configuration read left out.
//
// What it costs when this fails: git fetches the bundles the key names and writes a ref under
// refs/bundles/ for each ref they hold, refs FetchTag says it does not write.
func TestFetchTagRefusesABundleURI(t *testing.T) {
	t.Parallel()
	for _, scope := range []string{"local", "global"} {
		repo, _, _, _ := refsRemote(t)
		home := t.TempDir()
		key := "[fetch]\n\tbundleURI = file:///nowhere/b.bundle\n"
		if scope == "local" {
			appendConfig(t, repo, key)
		} else {
			writeFile(t, filepath.Join(home, ".gitconfig"), key, 0o600)
		}
		r := &runs{}
		g := newGit(t, gittest.GitPath(t), r, WithHome(home))
		err := g.FetchTag(t.Context(), repo, "origin", "v1")
		if nr, ok := errors.AsType[*NotReady](err); !ok || nr.Reason != BundleConfig || nr.Found != "fetch.bundleuri" {
			t.Errorf("FetchTag with a %s fetch.bundleURI: %v, want a *NotReady, BundleConfig, naming the key", scope, err)
		}
		for _, v := range r.verbs() {
			if strings.HasPrefix(v, "ls-remote") || v == "fetch-tag" {
				t.Errorf("FetchTag with a %s fetch.bundleURI ran %q, want no ls-remote and no fetch", scope, r.verbs())
			}
		}
		if refs := localRefs(t, repo); slices.ContainsFunc(refs, func(s string) bool { return strings.Contains(s, "/refs/tags/v1") }) {
			t.Errorf("refs after a refused FetchTag: %q", refs)
		}
	}
}

// TestFetchTagOfAnythingButARemoteAndATagStartsNothing: FetchTag of a remote RemoteRefs refuses, or
// of a name TagName refuses, is an ErrValue or an ErrBadRev, and on a Git with no home an ErrSlots;
// none starts a fetch.
//
// What it costs when this fails: a caller's text reaches fetch as an option, a url or a refspec.
func TestFetchTagOfAnythingButARemoteAndATagStartsNothing(t *testing.T) {
	t.Parallel()
	repo, _, _, _ := refsRemote(t)
	r := &runs{}
	git := gittest.GitPath(t)
	g := newGit(t, git, r, WithHome(t.TempDir()))
	for _, c := range []struct {
		name, remote, tag string
		want              error
	}{
		{"an empty remote", "", "v1", ErrValue},
		{"a remote starting with -", "--upload-pack=x", "v1", ErrValue},
		{"a URL", "https://example.invalid/r.git", "v1", ErrValue},
		{"a path", filepath.Join(t.TempDir(), "r.git"), "v1", ErrValue},
		{"a remote with no url", "upstream", "v1", ErrValue},
		{"a full ref", "origin", "refs/tags/v1", ErrBadRev},
		{"a tag starting with -", "origin", "-v1", ErrBadRev},
		{"a refspec", "origin", "+v1:v1", ErrBadRev},
		{"a pattern", "origin", "v*", ErrBadRev},
		{"HEAD", "origin", "HEAD", ErrBadRev},
	} {
		if err := g.FetchTag(t.Context(), repo, c.remote, c.tag); !errors.Is(err, c.want) {
			t.Errorf("FetchTag of %s: %v, want %v", c.name, err, c.want)
		}
	}
	if err := newGit(t, git, r).FetchTag(t.Context(), repo, "origin", "v1"); !errors.Is(err, ErrSlots) {
		t.Errorf("FetchTag on a Git with no home: %v, want ErrSlots", err)
	}
	if fetched(r) {
		t.Errorf("a refused FetchTag ran %q", r.verbs())
	}
}

// TestTagMessageReadsTheMessageAsStored: TagMessage of an annotated tag is its message as stored;
// of a signed one, the message without the PGP or SSH signature git keeps at its end, cut at the
// last line that starts one, as git's %(contents) is; of a tag of a tag, the named tag's own.
// Planted failure: the signature kept, or cut at the first line that starts one.
//
// What it costs when this fails: release notes read from a tag carry its signature, or lose the
// part of the message that quotes one.
func TestTagMessageReadsTheMessageAsStored(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	head := r.head()
	tag := func(name, msg string) string {
		oid := r.object("tag", fmt.Sprintf("object %s\ntype commit\ntag %s\ntagger %s\n\n%s", head, name, stamp, msg))
		r.ref("refs/tags/"+name, oid)
		return oid
	}
	pgp := "-----BEGIN PGP SIGNATURE-----\n\nabc\n-----END PGP SIGNATURE-----\n"
	ssh := "-----BEGIN SSH SIGNATURE-----\nabc\n-----END SSH SIGNATURE-----\n"
	quoted := "v3\n\nquotes\n-----BEGIN PGP SIGNATURE-----\nin its body\n"
	tag("plain", "v1.0\n\nThe body,\n  kept as stored.\n")
	tag("pgp", "v2\n\nbody\n"+pgp)
	tag("ssh", "v2\n"+ssh)
	tag("quoted", quoted+ssh)
	inner := tag("inner", "inner\n")
	r.ref("refs/tags/outer", r.object("tag", fmt.Sprintf("object %s\ntype tag\ntag outer\ntagger %s\n\nouter\n", inner, stamp)))
	for name, want := range map[string]string{
		"plain": "v1.0\n\nThe body,\n  kept as stored.\n", "pgp": "v2\n\nbody\n", "ssh": "v2\n", "quoted": quoted, "outer": "outer\n",
	} {
		if got, err := r.g.TagMessage(t.Context(), r.dir, name); got != want || err != nil {
			t.Errorf("TagMessage(%q): %q, %v, want %q", name, got, err, want)
		}
	}
}

// TestTagMessageOfNoAnnotatedTag: TagMessage of a lightweight tag, of a commit or of a tree, is an
// error matching ErrNotAnnotated; of a name the repository has no tag of, v1 below which only v1/x
// is among them, a *Missing; of a name TagName refuses, an ErrBadRev, with nothing run. Planted
// failure: the type check left out, so a commit's object is read as a tag's.
//
// What it costs when this fails: a lightweight tag reads as one with a message, its commit's.
func TestTagMessageOfNoAnnotatedTag(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	r.ref("refs/tags/light", r.head())
	r.ref("refs/tags/tree", r.git("", "", "rev-parse", "HEAD^{tree}"))
	r.ref("refs/tags/v1/x", r.annotated("v1/x", r.head(), "commit"))
	for _, name := range []string{"light", "tree"} {
		if got, err := r.g.TagMessage(t.Context(), r.dir, name); got != "" || !errors.Is(err, ErrNotAnnotated) {
			t.Errorf("TagMessage(%q): %q, %v, want ErrNotAnnotated", name, got, err)
		}
	}
	for _, name := range []string{"v1", "nope"} {
		_, err := r.g.TagMessage(t.Context(), r.dir, name)
		if m, ok := errors.AsType[*Missing](err); !ok || m.Rev != "refs/tags/"+name {
			t.Errorf("TagMessage(%q): %v, want a *Missing naming refs/tags/%s", name, err, name)
		}
	}
	before := len(r.ran.verbs())
	for _, name := range []string{"-v1", "refs/tags/light", "v*", ""} {
		if _, err := r.g.TagMessage(t.Context(), r.dir, name); !errors.Is(err, ErrBadRev) {
			t.Errorf("TagMessage(%q): %v, want ErrBadRev", name, err)
		}
	}
	ranNothing(t, r, "TagMessage of a refused name", before)
}

// TestTagMessageThatCannotBeReadWhole: TagMessage of a tag whose header names Latin-1, or whose
// message holds a NUL, is ErrHidden naming the tag, with no message; one whose header names UTF-8
// is its message. Planted failure: stored left out.
//
// What it costs when this fails: a message is answered re-coded, or cut at a NUL, as if it were the
// whole of it.
func TestTagMessageThatCannotBeReadWhole(t *testing.T) {
	t.Parallel()
	r := newRepo(t, map[string]string{"a.txt": "a\n"})
	head := r.head()
	tag := func(name, header, msg string) {
		r.ref("refs/tags/"+name, r.object("tag", fmt.Sprintf("object %s\ntype commit\ntag %s\ntagger %s\n%s\n%s", head, name, stamp, header, msg)))
	}
	tag("latin", "encoding ISO-8859-1\n", "caf\xe9\n")
	// Not "nul": a device name on Windows, so no ref file can be named it there.
	tag("zero", "", "before\x00after\n")
	tag("utf", "encoding UTF-8\n", "café\n")
	for _, name := range []string{"latin", "zero"} {
		if got, err := r.g.TagMessage(t.Context(), r.dir, name); got != "" || !errors.Is(err, ErrHidden) || !strings.Contains(err.Error(), name) {
			t.Errorf("TagMessage(%q): %q, %v, want ErrHidden naming it", name, got, err)
		}
	}
	if got, err := r.g.TagMessage(t.Context(), r.dir, "utf"); got != "café\n" || err != nil {
		t.Errorf("TagMessage of a UTF-8 tag: %q, %v", got, err)
	}
}

// TestUnsignedCutsAtTheLastSignature: unsigned is a message up to the start of its last line that
// starts a signature git knows, or the whole of it; a signature's first line inside a line is no
// start.
func TestUnsignedCutsAtTheLastSignature(t *testing.T) {
	t.Parallel()
	for msg, want := range map[string]string{
		"":                                       "",
		"m\n":                                    "m\n",
		"m":                                      "m",
		"m\n-----BEGIN PGP MESSAGE-----\nx\n":    "m\n",
		"m\n-----BEGIN SIGNED MESSAGE-----\nx\n": "m\n",
		"-----BEGIN SSH SIGNATURE-----\nx\n":     "",
		"m\n -----BEGIN PGP SIGNATURE-----\n":    "m\n -----BEGIN PGP SIGNATURE-----\n",
		"a\n-----BEGIN PGP SIGNATURE-----\nb\n-----BEGIN SSH SIGNATURE-----\nc\n": "a\n-----BEGIN PGP SIGNATURE-----\nb\n",
		"m\n-----BEGIN PGP SIGNATURE-----":                                        "m\n",
	} {
		if got := unsigned(msg); got != want {
			t.Errorf("unsigned(%q): %q, want %q", msg, got, want)
		}
	}
}
