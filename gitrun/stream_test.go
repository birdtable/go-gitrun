package gitrun

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/go-testkit/fake"
)

// streams is each call that streams a run's stdout to its caller's writer, with the verb it runs.
func streams() []struct {
	name, verb string
	to         func(g *Git, ctx context.Context, root, name string, w io.Writer, limit int64) error
} {
	return []struct {
		name, verb string
		to         func(g *Git, ctx context.Context, root, name string, w io.Writer, limit int64) error
	}{
		{"Archive", "archive", (*Git).Archive},
		{"BlobTo", "blob-stream", (*Git).BlobTo},
	}
}

// TestAStreamPast64MiBArrivesWholeOneReadAtATime: Archive of a commit whose tar is past 64 MiB, and
// BlobTo of its 65 MiB blob, each to a writer that is slow at its first Write, write it whole, by
// its SHA-256 beside the host git's own, and no Write carries more than 32 KiB, one read of git's
// output. Under a limit past 64 MiB that the tar or the blob is still past, each is a *Failed
// matching ErrPastCap, the tar's writer given no more than the limit and the blob's nothing.
//
// What it costs when this fails: a repository with a large commit cannot be read at all, or a
// writer slower than git has the whole tar queued for it in memory.
func TestAStreamPast64MiBArrivesWholeOneReadAtATime(t *testing.T) {
	t.Parallel()
	const size = 65 << 20
	line := []byte("0123456789abcdefghijklmnopqrstuvwxyz of a big file\n")
	big := bytes.Repeat(line, size/len(line)+1)[:size]
	repo := gittest.Repo(t, map[string]string{"big.bin": string(big)}, nil)
	oid := strings.TrimSuffix(hostGit(t, repo, "rev-parse", "HEAD:big.bin"), "\n")
	want := map[string]string{"Archive": hostTar(t, repo), "BlobTo": fmt.Sprintf("%x", sha256.Sum256(big))}
	names := map[string]string{"Archive": "HEAD", "BlobTo": oid}
	g := newGit(t, gittest.GitPath(t), &runs{})
	for _, s := range streams() {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			w := &slowWriter{first: 300 * time.Millisecond, sum: sha256.New()}
			if err := s.to(g, t.Context(), repo, names[s.name], w, 1<<30); err != nil || w.n < size || w.hex() != want[s.name] {
				t.Errorf("%s past 64 MiB: %v, %d bytes of SHA-256 %s, want nil and %s", s.name, err, w.n, w.hex(), want[s.name])
			}
			if w.most > 32<<10 {
				t.Errorf("%s to a slow writer: a Write of %d bytes, want at most the 32768 of one read", s.name, w.most)
			}
		})
		t.Run(s.name+" past its limit", func(t *testing.T) {
			t.Parallel()
			const limit = size - 1
			w := &counted{}
			err := s.to(g, t.Context(), repo, names[s.name], w, limit)
			if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, ErrPastCap) || w.n > limit || s.name == "BlobTo" && w.calls != 0 {
				t.Errorf("%s under a limit of %d: %v, %d bytes in %d writes, want a *Failed matching ErrPastCap", s.name, limit, err, w.n, w.calls)
			}
		})
	}
}

// TestASlowWriterGetsTheWholeStream: Archive and BlobTo have a Long verb's deadline, twelve times
// the Git's: under WithDeadline(500ms) a writer that holds its first Write for 1.5 seconds, three
// times that, is given the whole of 1 MiB, more than a pipe and one read hold, so git waits on it.
//
// What it costs when this fails: a reader that checks each entry of a large tar as it comes loses
// the tar at 10 seconds, though git and the reader both go on.
//
// The reads before the stream run under the Git's own 500 milliseconds, so a machine slow to start
// the stand-in ends a read instead; the observer then saw no stream, and the call is made again, up
// to five times.
func TestASlowWriterGetsTheWholeStream(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("0123456789abcdef", 1<<16)
	path, oid := streamingGit(t, body)
	want := fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
	for _, s := range streams() {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			for try := 1; ; try++ {
				r := &runs{}
				w := &slowWriter{first: 1500 * time.Millisecond, sum: sha256.New()}
				err := s.to(newGit(t, path, r, WithDeadline(500*time.Millisecond)), t.Context(), t.TempDir(), oid, w, maxListing)
				if seen := r.verbs(); len(seen) == 0 || seen[len(seen)-1] != s.verb {
					if try == 5 {
						t.Fatalf("the reads before the stream never ended within 500ms in 5 tries: runs %q, %v", seen, err)
					}
					continue
				}
				if err != nil || w.hex() != want {
					t.Errorf("%s to a writer slower than the Git's deadline: %v, %d bytes, want nil and all %d", s.name, err, w.n, len(body))
				}
				return
			}
		})
	}
}

// TestArchiveEndsAtItsWritersFirstError: a writer of Archive's that fails at its first Write, or
// writes it short with no error, gets its own error back, or io.ErrShortWrite, is given nothing
// more, and the run is ended: the observer sees it with no exit code. The stand-in git prints 1 MiB,
// more than a pipe and one read hold, then waits 5 seconds and exits 0, so a run that is not ended
// is seen with code 0. Under a limit git prints past, the writer's error is still the answer.
//
// What it costs when this fails: a reader that refuses an entry and closes its pipe holds a git that
// goes on to the end of a tar of any size, for up to 120 seconds, or is told of a cap or a deadline
// in place of its own refusal.
func TestArchiveEndsAtItsWritersFirstError(t *testing.T) {
	t.Parallel()
	path, oid := streamingGit(t, strings.Repeat("0123456789abcdef", 1<<16), fake.Sleep(5*time.Second))
	refused := errors.New("the entry is refused")
	for _, c := range []struct {
		what  string
		w     *refusing
		limit int64
		want  error
	}{
		{"a writer that fails", &refusing{err: refused}, maxListing, refused},
		{"a writer that fails, under a limit git prints past", &refusing{err: refused}, 64 << 10, refused},
		{"a writer that writes short", &refusing{}, maxListing, io.ErrShortWrite},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			r := &runs{}
			err := newGit(t, path, r, standInWait(t)).Archive(t.Context(), t.TempDir(), oid, c.w, c.limit)
			if !errors.Is(err, c.want) || errors.Is(err, ErrPastCap) || c.w.calls != 1 {
				t.Errorf("Archive to %s: %v after %d writes, want %v after 1", c.what, err, c.w.calls, c.want)
			}
			seen := r.list()
			if len(seen) == 0 || seen[len(seen)-1].Verb != "archive" || seen[len(seen)-1].Code != -1 {
				t.Errorf("Archive to %s: runs %q, the last not an archive that was ended, with code -1", c.what, r.verbs())
			}
		})
	}
}

// TestAStreamWhoseGitFailsNamesGitsWords: a stream run whose git says why on stderr and exits 3 is
// an *Exited of that code with git's words, in Stderr and in the error's text, and one whose git
// says more than 4 KiB is ErrPastCap, as any other run is.
//
// What it costs when this fails: a blob or a tar that git cannot read fails with an exit code alone,
// and nobody is told which object is broken.
func TestAStreamWhoseGitFailsNamesGitsWords(t *testing.T) {
	t.Parallel()
	const words = "fatal: the pack is broken"
	fails := func(said string) error {
		path := standIn(t, fake.When("* version", fake.Out(gitVersion)), fake.When("* config -z --get-regexp *", noKey()...),
			fake.When("* cat-file --batch", fake.Err(said), fake.Exit(3)))
		return newGit(t, path, &runs{}).BlobTo(t.Context(), t.TempDir(), strings.Repeat("a", 40), io.Discard, maxListing)
	}
	err := fails(words + "\n")
	if ex, ok := errors.AsType[*Exited](err); !ok || ex.Code != 3 || string(ex.Stderr) != words+"\n" || !strings.Contains(err.Error(), words) {
		t.Errorf("BlobTo of a git that fails: %v, want an *Exited of 3 with %q", err, words)
	}
	if err := fails(strings.Repeat("e", maxStderr+1)); !errors.Is(err, ErrPastCap) {
		t.Errorf("BlobTo of a git whose stderr is past 4 KiB: %v, want ErrPastCap", err)
	}
}

// streamingGit is a stand-in git that answers what Archive and BlobTo read first, then prints body
// as the tar of any commit and as the blob of the name it is with, and then does then.
func streamingGit(t *testing.T, body string, then ...fake.Step) (path, oid string) {
	t.Helper()
	sum := sha256.Sum256(fmt.Appendf(nil, "blob %d\x00%s", len(body), body))
	oid = hex.EncodeToString(sum[:])
	return standIn(t,
		fake.When("* version", fake.Out(gitVersion)),
		fake.When("* config --list --show-scope -z", fake.Out("local\x00core.bare\nfalse\x00")),
		fake.When("* config -z --get-regexp *", noKey()...),
		fake.When("* rev-parse --is-inside-work-tree --show-prefix", fake.Out("true\n\n")),
		fake.When("* rev-parse --verify *", fake.Out(oid+"\n")),
		fake.When("* archive --format=tar *", append([]fake.Step{fake.Out(body)}, then...)...),
		fake.When("* cat-file --batch", append([]fake.Step{fake.Out(fmt.Sprintf("%s blob %d\n%s\n", oid, len(body), body))}, then...)...),
		fake.Exit(1),
	), oid
}

// hostTar is the SHA-256 of the tar the host's git archives of HEAD in repo.
func hostTar(t *testing.T, repo string) string {
	t.Helper()
	sum := sha256.New()
	c := proc.Cmd{Path: gittest.GitPath(t), Args: []string{"archive", "--format=tar", "HEAD"}, Dir: repo, Env: gittest.Git(t.TempDir()), Timeout: 2 * time.Minute, MaxOutput: 1 << 30, Drain: drain, Stream: true, Stdout: sum}
	if res, err := proc.Run(t.Context(), c); err != nil || res.Code != 0 {
		t.Fatalf("the host's git archive: %v, exit %d: %s", err, res.Code, res.Stderr)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// slowWriter holds its first Write for first, then takes all it is given: the bytes, their sum and
// the most one Write carried.
type slowWriter struct {
	first   time.Duration
	sum     hash.Hash
	n, most int
}

func (w *slowWriter) Write(p []byte) (int, error) {
	if w.n == 0 {
		time.Sleep(w.first) //nolint:forbidigo // tests.isolation.6: the writer is slow, which is what is tested; no other goroutine is waited for
	}
	w.n += len(p)
	w.most = max(w.most, len(p))
	w.sum.Write(p)
	return len(p), nil
}

func (w *slowWriter) hex() string { return hex.EncodeToString(w.sum.Sum(nil)) }

// refusing is a writer that fails every Write with err, or, with none, writes it one byte short.
type refusing struct {
	err   error
	calls int
}

func (r *refusing) Write(p []byte) (int, error) {
	r.calls++
	if r.err != nil {
		return 0, r.err
	}
	return len(p) - 1, nil
}
