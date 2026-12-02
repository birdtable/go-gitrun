package gitrun

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// refsRemote is a repository whose remote origin is, by a file:// url, one with an annotated tag
// v1, a tag v10, a tag x/refs/tags/v1 and a branch x/refs/heads/<branch>, the decoys whose names
// end in a tag's or the branch's full name; head is the remote's HEAD commit, tag v1's tag object,
// and branch the full name of the branch HEAD points at.
func refsRemote(t *testing.T) (repo, head, tag, branch string) {
	t.Helper()
	rem := remote(t)
	hostGit(t, rem, "tag", "-a", "-m", "t", "v1")
	hostGit(t, rem, "tag", "v10")
	hostGit(t, rem, "tag", "x/refs/tags/v1")
	branch = strings.TrimSpace(hostGit(t, rem, "symbolic-ref", "HEAD"))
	hostGit(t, rem, "update-ref", "refs/heads/x/"+branch, "HEAD")
	head = strings.TrimSpace(hostGit(t, rem, "rev-parse", "HEAD"))
	tag = strings.TrimSpace(hostGit(t, rem, "rev-parse", "refs/tags/v1"))
	repo = gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	appendConfig(t, repo, fmt.Sprintf("[remote \"origin\"]\n\turl = file:///%s\n", strings.TrimPrefix(slash(rem), "/")))
	return repo, head, tag, branch
}

// TestRemoteRefsAnswersTheRefsItAsksForAlone: a real git's RemoteRefs of a remote reached by a
// file:// url answers, for AllRefs, every ref in the remote's order, the annotated tag's peeled line
// among them; for HeadSymref, HEAD and the branch it points at; for TagRef and Ref, the ref named
// alone, whole, and not the tag or branch whose name ends in it; and for a TagRef or Ref the remote
// does not have, an empty list (ls-remote --exit-code's 2).
//
// What it costs when this fails: hatch takes a tag or branch whose name only ends in the one it
// asked for as that one, and pushes over it or calls a release made that is not.
func TestRemoteRefsAnswersTheRefsItAsksForAlone(t *testing.T) {
	t.Parallel()
	repo, head, tag, branch := refsRemote(t)
	g := newGit(t, gittest.GitPath(t), &runs{}, WithHome(t.TempDir()))
	short := strings.TrimPrefix(branch, "refs/heads/")
	for _, c := range []struct {
		name string
		q    RefQuery
		want []RemoteRef
	}{
		{"AllRefs", AllRefs(), []RemoteRef{
			{Name: "HEAD", OID: head}, {Name: branch, OID: head}, {Name: "refs/heads/x/" + branch, OID: head},
			{Name: "refs/tags/v1", OID: tag}, {Name: "refs/tags/v1^{}", OID: head}, {Name: "refs/tags/v10", OID: head},
			{Name: "refs/tags/x/refs/tags/v1", OID: head},
		}},
		{"HeadSymref", HeadSymref(), []RemoteRef{{Name: "HEAD", OID: head, Symref: branch}}},
		{"TagRef v1", TagRef("v1"), []RemoteRef{{Name: "refs/tags/v1", OID: tag}}},
		{"TagRef v9, which the remote does not have", TagRef("v9"), nil},
		{"Ref of the branch", Ref(branch), []RemoteRef{{Name: branch, OID: head}}},
		{"Ref of a branch the remote does not have", Ref("refs/heads/" + short + "-none"), nil},
	} {
		got, err := g.RemoteRefs(t.Context(), repo, "origin", c.q)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("RemoteRefs of %s: %+v, %v, want %+v", c.name, got, err, c.want)
		}
	}
}

// TestRemoteRefsOfAnythingButAConfiguredRemoteStartsNothing: RemoteRefs of an empty name, one
// starting with -, a URL, a path, or a name with no remote.<name>.url, is an ErrValue; of a TagRef
// that is no TagName an ErrBadRev, a Ref not under refs/ and the zero RefQuery an ErrValue; and on
// a Git made without WithHome, ErrSlots. None starts an ls-remote.
//
// What it costs when this fails: a caller's text is read by git as an option, or reaches a remote
// no configuration of the caller's names.
func TestRemoteRefsOfAnythingButAConfiguredRemoteStartsNothing(t *testing.T) {
	t.Parallel()
	repo, _, _, _ := refsRemote(t)
	r := &runs{}
	git := gittest.GitPath(t)
	g := newGit(t, git, r, WithHome(t.TempDir()))
	for _, c := range []struct {
		name, remote string
		q            RefQuery
		want         error
	}{
		{"an empty name", "", AllRefs(), ErrValue},
		{"a name starting with -", "-uorigin", AllRefs(), ErrValue},
		{"a URL", "https://example.invalid/r.git", AllRefs(), ErrValue},
		{"an absolute path", filepath.Join(t.TempDir(), "r.git"), AllRefs(), ErrValue},
		{"a relative path", "./origin", AllRefs(), ErrValue},
		{"a name with no url", "upstream", AllRefs(), ErrValue},
		{"a TagRef of a full name", "origin", TagRef("refs/tags/v1"), ErrBadRev},
		{"a TagRef starting with -", "origin", TagRef("-v1"), ErrBadRev},
		{"a Ref not under refs/", "origin", Ref("heads/main"), ErrValue},
		{"the zero RefQuery", "origin", RefQuery{}, ErrValue},
	} {
		if got, err := g.RemoteRefs(t.Context(), repo, c.remote, c.q); !errors.Is(err, c.want) {
			t.Errorf("RemoteRefs of %s: %+v, %v, want %v", c.name, got, err, c.want)
		}
	}
	if _, err := newGit(t, git, r).RemoteRefs(t.Context(), repo, "origin", AllRefs()); !errors.Is(err, ErrSlots) {
		t.Errorf("RemoteRefs on a Git with no home: %v, want ErrSlots", err)
	}
	for _, v := range r.verbs() {
		if strings.HasPrefix(v, "ls-remote") {
			t.Errorf("an ls-remote was started: %q", r.verbs())
		}
	}
}

// TestRemoteRefsRunsNoProgramTheRepositoryNames: a real git's RemoteRefs, in a repository whose
// configuration names, each with a program that leaves a mark, core.sshCommand, credential.helper,
// remote.<name>.uploadpack, a url.<base>.insteadOf making the remote's url ext::, and
// remote.<name>.vcs, with ssh.variant set, runs none of them: of origin, whose url insteadOf makes
// ext:: and which names a vcs, it fails, as git takes no transport but https, ssh and file; of a
// remote by file:// naming an uploadpack, it answers the remote's refs; of one by ssh:// to a port
// that answers nothing, it fails, with ssh, not the repository's command.
//
// What it costs when this fails: reading a remote's refs runs a program a repository's
// configuration names, on the caller's account.
func TestRemoteRefsRunsNoProgramTheRepositoryNames(t *testing.T) {
	t.Parallel()
	repo, rem, _, mark := everyKey(t)
	up := markProgram(t, t.TempDir(), mark, "remote.up.uploadpack")
	appendConfig(t, repo, fmt.Sprintf("[ssh]\n\tvariant = simple\n[remote \"up\"]\n\turl = file:///%s\n\tuploadpack = %s\n[remote \"s\"]\n\turl = ssh://127.0.0.1:9/r.git\n",
		strings.TrimPrefix(slash(rem), "/"), slash(up)))
	g := newGit(t, gittest.GitPath(t), &runs{}, WithHome(t.TempDir()))
	for _, c := range []struct {
		remote string
		ok     bool
	}{{"origin", false}, {"up", true}, {"s", false}} {
		got, err := g.RemoteRefs(t.Context(), repo, c.remote, AllRefs())
		what := "RemoteRefs of " + c.remote
		onlyNotHeld(t, what, mark, nil, err)
		switch {
		case c.ok && (err != nil || len(got) == 0):
			t.Errorf("%s: %+v, %v, want the remote's refs", what, got, err)
		case !c.ok && err == nil:
			t.Errorf("%s: %+v, want it to fail", what, got)
		}
	}
}
