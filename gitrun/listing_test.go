package gitrun

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-testkit/fake"
)

// listing is a method that lists a remote's refs: of root's remote origin, or of the remote at url.
type listing struct {
	name string
	refs func(ctx context.Context, g *Git, root, url string) ([]RemoteRef, error)
}

// listings is the two of them, RemoteRefs and RemoteRefsOf, each asking for every ref.
func listings() []listing {
	return []listing{
		{"RemoteRefs", func(ctx context.Context, g *Git, root, _ string) ([]RemoteRef, error) {
			return g.RemoteRefs(ctx, root, "origin", AllRefs())
		}},
		{"RemoteRefsOf", func(ctx context.Context, g *Git, _, url string) ([]RemoteRef, error) {
			return g.RemoteRefsOf(ctx, url, Transport{Transports: []string{"https"}}, AllRefs())
		}},
	}
}

// TestAListingEndsAtAFetchsDeadline: RemoteRefs and RemoteRefsOf give their ls-remote a Long verb's
// deadline, twelve times the Git's: a git that hangs in it under WithDeadline(500ms) is ended with
// ErrDeadline after 6 seconds, not after the 500 milliseconds of a verb that is not Long.
//
// What it costs when this fails: a listing of a host that is slow to answer ends at 10 seconds,
// before ssh's or https' own limit could say why, and the caller is told of a deadline alone.
//
// The reads before the ls-remote run under the Git's own 500 milliseconds, so a machine slow to
// start the stand-in ends a read instead; the observer then saw no ls-remote, and the listing is
// tried again, up to five times.
func TestAListingEndsAtAFetchsDeadline(t *testing.T) {
	t.Parallel()
	const url = "https://host.invalid/r.git"
	path := standIn(t,
		fake.When("* version", fake.Out(gitVersion)),
		fake.When(`* config -z --get-regexp ^remote\..+\.url$`, fake.Out("remote.origin.url\n"+url+"\x00")),
		fake.When("* ls-remote *", fake.Sleep(10*time.Minute)),
		fake.Exit(1), // any other read is of a configuration that has no such key
	)
	for _, l := range listings() {
		t.Run(l.name, func(t *testing.T) {
			t.Parallel()
			for try := 1; ; try++ {
				r := &runs{}
				g := newGit(t, path, r, WithHome(t.TempDir()), WithDeadline(500*time.Millisecond))
				start := time.Now()
				_, err := l.refs(t.Context(), g, t.TempDir(), url)
				took := time.Since(start)
				if seen := r.verbs(); len(seen) == 0 || !strings.HasSuffix(seen[len(seen)-1], "ls-remote-all") {
					if try == 5 {
						t.Fatalf("the reads before the ls-remote never ended within 500ms in 5 tries: runs %q, %v", seen, err)
					}
					continue
				}
				if !errors.Is(err, ErrDeadline) {
					t.Fatalf("%s of a hung git: %v, want ErrDeadline", l.name, err)
				}
				if took < 6*time.Second || took > time.Minute {
					t.Errorf("%s of a hung git under WithDeadline(500ms) ended after %s, want from 6s and well before 1m", l.name, took)
				}
				return
			}
		})
	}
}

// TestACancelEndsAListingAtOnce: RemoteRefs and RemoteRefsOf of a real git, listing an https remote
// that takes the connection and never answers, come back with the context's error once it is
// cancelled, long before the 120 seconds of their deadline. The connection is the sign that the
// ls-remote has started: nothing before it reaches the remote.
//
// What it costs when this fails: a person who stops a program that lists a dead host waits two
// minutes for it to end.
func TestACancelEndsAListingAtOnce(t *testing.T) {
	t.Parallel()
	git := gittest.GitPath(t)
	for _, l := range listings() {
		t.Run(l.name, func(t *testing.T) {
			t.Parallel()
			host, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			reached := make(chan net.Conn, 1)
			go func() {
				if conn, err := host.Accept(); err == nil {
					reached <- conn
				}
			}()
			t.Cleanup(func() {
				if err := host.Close(); err != nil {
					t.Errorf("closing the silent host: %v", err)
				}
			})
			url := "https://" + host.Addr().String() + "/r.git"
			root := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
			appendConfig(t, root, "[remote \"origin\"]\n\turl = "+url+"\n")
			g := newGit(t, git, &runs{}, WithHome(t.TempDir()))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ended := make(chan error, 1)
			go func() {
				_, err := l.refs(ctx, g, root, url)
				ended <- err
			}()
			var conn net.Conn
			select {
			case err := <-ended:
				t.Fatalf("%s ended before it reached the host: %v", l.name, err)
			case conn = <-reached:
			}
			start := time.Now()
			cancel()
			err = <-ended
			took := time.Since(start)
			if !errors.Is(err, context.Canceled) {
				t.Errorf("%s cancelled while the host did not answer: %v, want the context's error", l.name, err)
			}
			if took > time.Minute {
				t.Errorf("%s came back %s after its cancel, want at once, long before its 120s", l.name, took)
			}
			if err := conn.Close(); err != nil {
				t.Errorf("closing the connection: %v", err)
			}
		})
	}
}
