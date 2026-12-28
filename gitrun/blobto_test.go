package gitrun

import (
	"bytes"
	"crypto/fips140"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/go-testkit/fake"
)

// TestBlobToStreamsOneBlobUnderTheCallersCap: BlobTo of a 5 MiB blob, every byte value in it,
// writes it whole under a cap of 6 MiB, and of an empty blob writes nothing and answers nil; under
// a cap one byte below the blob's size it is a *Failed matching ErrPastCap and w is never called.
// A tree's or a commit's object name is an ErrValue naming its type, and one the repository holds
// no object for a *Missing, w never called. A writer that fails part-way, or writes short with no
// error, ends the read and its error, or io.ErrShortWrite, is the answer.
//
// What it costs when this fails: hatch reads a .hatch-exempt entry cut short as if it were whole,
// holds a blob past the cap it set, or reads a tree's listing as a file's bytes.
func TestBlobToStreamsOneBlobUnderTheCallersCap(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})
	big := make([]byte, 5<<20)
	for i := range big {
		big[i] = byte(i*7 + i>>11)
	}
	repo := gittest.Repo(t, map[string]string{"big.bin": string(big), "empty": ""}, nil)
	oid := func(rev string) string { return strings.TrimSuffix(hostGit(t, repo, "rev-parse", rev), "\n") }
	blob, empty := oid("HEAD:big.bin"), oid("HEAD:empty")

	t.Run("a 5 MiB blob under a 6 MiB cap", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		if err := g.BlobTo(t.Context(), repo, blob, &buf, 6<<20); err != nil || !bytes.Equal(buf.Bytes(), big) {
			t.Errorf("BlobTo of a 5 MiB blob under 6 MiB: %v, %d bytes, want nil and the blob's %d", err, buf.Len(), len(big))
		}
	})

	t.Run("an empty blob", func(t *testing.T) {
		t.Parallel()
		w := &counted{}
		if err := g.BlobTo(t.Context(), repo, empty, w, 1); err != nil || w.n != 0 {
			t.Errorf("BlobTo of an empty blob: %v, %d bytes, want nil and none", err, w.n)
		}
	})

	t.Run("a cap one byte below the size", func(t *testing.T) {
		t.Parallel()
		w := &counted{}
		err := g.BlobTo(t.Context(), repo, blob, w, int64(len(big))-1)
		if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, ErrPastCap) || w.calls != 0 {
			t.Errorf("BlobTo under a cap one byte short: %v, %d writes, want a *Failed matching ErrPastCap and none", err, w.calls)
		}
	})

	for _, c := range []struct{ what, rev string }{{"tree", "HEAD^{tree}"}, {"commit", "HEAD"}} {
		t.Run("a "+c.what+"'s object name", func(t *testing.T) {
			t.Parallel()
			w := &counted{}
			err := g.BlobTo(t.Context(), repo, oid(c.rev), w, 6<<20)
			if !errors.Is(err, ErrValue) || !strings.Contains(err.Error(), `"`+c.what+`"`) || w.calls != 0 {
				t.Errorf("BlobTo of a %s: %v, %d writes, want an ErrValue naming %q and none", c.what, err, w.calls, c.what)
			}
		})
	}

	t.Run("an object name the repository lacks", func(t *testing.T) {
		t.Parallel()
		w := &counted{}
		absent := strings.Repeat("ab", 20)
		err := g.BlobTo(t.Context(), repo, absent, w, maxStream-blobRoom)
		if m, ok := errors.AsType[*Missing](err); !ok || m.Rev != absent || w.calls != 0 {
			t.Errorf("BlobTo of %s: %v, %d writes, want a *Missing naming it and none", absent, err, w.calls)
		}
	})

	t.Run("a writer that fails part-way", func(t *testing.T) {
		t.Parallel()
		bad := errors.New("the writer is full")
		w := &failing{after: 64 << 10, err: bad}
		if err := g.BlobTo(t.Context(), repo, blob, w, 6<<20); !errors.Is(err, bad) || w.n == 0 {
			t.Errorf("BlobTo to a writer that fails after 64 KiB: %v, %d bytes taken, want its error after some", err, w.n)
		}
	})

	t.Run("a writer that writes short", func(t *testing.T) {
		t.Parallel()
		if err := g.BlobTo(t.Context(), repo, blob, &failing{short: true}, 6<<20); !errors.Is(err, io.ErrShortWrite) {
			t.Errorf("BlobTo to a writer that writes short: %v, want io.ErrShortWrite", err)
		}
	})
}

// TestBlobToRefusesAnythingButAFullObjectName: BlobTo handed HEAD:x, main~1, a short object name,
// one of 41 digits, one in upper case, -x, a nil writer, a cap of 0, a negative one or one that
// leaves no room in an int for the 97 bytes git prints beside the blob answers ErrValue and starts
// no program.
//
// What it costs when this fails: a caller's text reaches cat-file as a revision, so a path of a
// tree or a ref's history picks the object, never the name the caller read with Names or ls-tree.
func TestBlobToRefusesAnythingButAFullObjectName(t *testing.T) {
	t.Parallel()
	logPath, log := logged(t)
	none := &runs{}
	g := newGit(t, logPath, none)
	full := strings.Repeat("a", 40)
	for _, c := range []struct {
		what, oid string
		w         io.Writer
		limit     int64
	}{
		{"HEAD:x", "HEAD:x", io.Discard, 1},
		{"main~1", "main~1", io.Discard, 1},
		{"a short name", "abc1234", io.Discard, 1},
		{"41 digits", full + "a", io.Discard, 1},
		{"upper case", strings.ToUpper(full[:1]) + full[1:], io.Discard, 1},
		{"-x", "-x", io.Discard, 1},
		{"a nil writer", full, nil, 1},
		{"a cap of 0", full, io.Discard, 0},
		{"a negative cap", full, io.Discard, -1},
		{"a cap with no room for the 97", full, io.Discard, maxStream - blobRoom + 1},
	} {
		if err := g.BlobTo(t.Context(), t.TempDir(), c.oid, c.w, c.limit); !errors.Is(err, ErrValue) {
			t.Errorf("BlobTo, %s: %v, want ErrValue", c.what, err)
		}
	}
	startedNothing(t, "BlobTo handed no full object name, no writer or a cap out of range", log, none)
}

// TestBlobToReadsWhatGitPrintsWhole: a stand-in cat-file --batch whose blob ends short, lacks the
// newline after it, prints past it, heads another object, prints a header past 96 bytes, prints
// bytes that do not hash to the name asked for, or exits 1 after the whole blob is a *Failed,
// never a whole read; the blob it printed whole and exit 0 is nil, under a SHA-1 name and under a
// SHA-256 one.
//
// What it costs when this fails: a blob cut short, or a run that failed, is handed to hatch as a
// whole entry.
func TestBlobToReadsWhatGitPrintsWhole(t *testing.T) {
	t.Parallel()
	// abc's names, as git hash-object prints them in a SHA-1 and in a SHA-256 repository.
	oid, oid256 := "f2ba8f84ab5c1bce84a7b441cb1959cfc7093b7f", "c1cf6e465077930e88dc5136641d402f72a229ddd996f627d60e9639eaba35a6"
	for _, c := range []struct {
		what string
		id   string
		out  string
		code int
		ok   bool
		says string
	}{
		{"the blob whole", oid, oid + " blob 3\nabc\n", 0, true, ""},
		{"the blob whole under a SHA-256 name", oid256, oid256 + " blob 3\nabc\n", 0, true, ""},
		{"bytes not of its name", oid, oid + " blob 3\nabd\n", 0, false, "do not hash to its name"},
		{"bytes not of its SHA-256 name", oid256, oid256 + " blob 3\nabd\n", 0, false, "do not hash to its name"},
		{"a short blob", oid, oid + " blob 10\nabc", 0, false, ""},
		{"no newline after", oid, oid + " blob 3\nabcX", 0, false, ""},
		{"bytes past it", oid, oid + " blob 3\nabc\nmore", 0, false, ""},
		{"another object", oid, strings.Repeat("d", 40) + " blob 3\nabc\n", 0, false, ""},
		// No header git prints reaches 96 bytes, so the line is refused for its length, before
		// it is held whole, not for the size it fails to parse to.
		{"a header past 96 bytes", oid, oid + " blob " + strings.Repeat("1", 60) + "\nabc\n", 0, false, "not a line of under 96 bytes"},
		{"exit 1", oid, oid + " blob 3\nabc\n", 1, false, ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Parallel()
			path := standIn(t, fake.When("* version", fake.Out(gitVersion)), fake.When("* config -z --get-regexp *", noKey()...),
				fake.When("* cat-file --batch", fake.Out(c.out), fake.Exit(c.code)))
			var buf bytes.Buffer
			err := newGit(t, path, &runs{}).BlobTo(t.Context(), t.TempDir(), c.id, &buf, 64)
			_, failed := errors.AsType[*Failed](err)
			switch {
			case c.ok && (err != nil || buf.String() != "abc"):
				t.Errorf("BlobTo of %q: %v, %q, want nil and abc", c.out, err, buf.String())
			case !c.ok && !failed:
				t.Errorf("BlobTo of %q, exit %d: %v, want a *Failed", c.out, c.code, err)
			case c.says != "" && !strings.Contains(err.Error(), c.says):
				t.Errorf("BlobTo of %q: %v, want a *Failed saying %q", c.out, err, c.says)
			}
		})
	}
}

// TestBlobToRefusesABlobStoredUnderAnotherName: in a repository whose loose object for a.txt's
// blob is replaced by b.txt's, which git's cat-file serves under a.txt's name and exit 0, BlobTo of
// a.txt's name writes b.txt's bytes, every one, and is a *Failed saying they do not hash to its
// name; BlobTo of b.txt's own name is nil.
//
// What it costs when this fails: a caller asks for the blob a commit names and is handed, with
// nil, whatever another writer of the object store put in its place.
func TestBlobToRefusesABlobStoredUnderAnotherName(t *testing.T) {
	t.Parallel()
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"}, nil)
	oid := func(rev string) string { return strings.TrimSuffix(hostGit(t, repo, "rev-parse", rev), "\n") }
	a, b := oid("HEAD:a.txt"), oid("HEAD:b.txt")
	objects := filepath.Join(strings.TrimSpace(hostGit(t, repo, "rev-parse", "--absolute-git-dir")), "objects")
	loose := func(id string) string { return filepath.Join(objects, id[:2], id[2:]) }
	held, err := os.ReadFile(loose(b))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(loose(a)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, loose(a), string(held), 0o400)
	g := newGit(t, gittest.GitPath(t), &runs{})
	var buf bytes.Buffer
	err = g.BlobTo(t.Context(), repo, a, &buf, 64)
	if _, ok := errors.AsType[*Failed](err); !ok || !strings.Contains(err.Error(), "do not hash to its name") || buf.String() != "b\n" {
		t.Errorf("BlobTo of a name whose loose object is another blob's: %v, %q, want a *Failed saying the bytes do not hash to its name, with b.txt's bytes written", err, buf.String())
	}
	buf.Reset()
	if err := g.BlobTo(t.Context(), repo, b, &buf, 64); err != nil || buf.String() != "b\n" {
		t.Errorf("BlobTo of the blob's own name: %v, %q, want nil and b.txt's bytes", err, buf.String())
	}
}

// TestBlobToRunsNoFilterTheRepositoryDefines: in a repository whose local configuration sets
// filter.x.smudge, or filter.x.process, to a program that leaves a mark and exits 1, and whose
// .gitattributes gives the blob's path filter=x, BlobTo of that blob writes its bytes as stored and
// answers nil, and the program leaves no mark: cat-file --batch without --filters runs no filter,
// so a filter defined in any scope is no refusal of BlobTo's, as it is of Archive's.
//
// What it costs when this fails: hatch's read of a blob refuses on every Mac whose system
// configuration sets git-lfs's filter.lfs.smudge, GitHub's macOS runners among them, or a
// repository's own program runs on a blob read.
func TestBlobToRunsNoFilterTheRepositoryDefines(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})
	for _, key := range []string{"smudge", "process"} {
		t.Run("a local "+key+" filter", func(t *testing.T) {
			t.Parallel()
			repo, prog, mark := attributed(t, "a.txt filter=x\n")
			appendConfig(t, repo, "[filter \"x\"]\n\t"+key+" = "+slash(prog)+"\n")
			oid := strings.TrimSuffix(hostGit(t, repo, "rev-parse", "HEAD:a.txt"), "\n")
			var buf bytes.Buffer
			err := g.BlobTo(t.Context(), repo, oid, &buf, 64)
			noMark(t, "BlobTo, a local "+key+" filter", mark, err)
			if err != nil || buf.String() != "a\n" {
				t.Errorf("BlobTo, a local %s filter on the blob: %v, %q, want nil and the bytes as stored, %q", key, err, buf.String(), "a\n")
			}
		})
	}
}

// counted is a writer that counts its calls and the bytes it was given.
type counted struct{ calls, n int }

func (c *counted) Write(p []byte) (int, error) {
	c.calls++
	c.n += len(p)
	return len(p), nil
}

// failing is a writer that takes after bytes and then fails with err, or, with short, writes one
// byte short of each call with no error.
type failing struct {
	after, n int
	err      error
	short    bool
}

func (f *failing) Write(p []byte) (int, error) {
	if f.short {
		return len(p) - 1, nil
	}
	if f.n+len(p) > f.after {
		took := f.after - f.n
		f.n = f.after
		return took, f.err
	}
	f.n += len(p)
	return len(p), nil
}

// TestBlobToRefusesA40DigitNameUnderFIPSOnly: in a helper process, this test run again with
// GODEBUG=fips140=only so that the mode reaches no other test, BlobTo of a blob's 40-digit name is
// an error matching errors.ErrUnsupported that names the mode, and no git starts. The helper
// passes: it does not panic.
//
// What it costs when this fails: under FIPS-only mode Go's SHA-1 panics, on a goroutine of go-proc's
// that the caller cannot recover, so a caller's BlobTo ends its whole process.
func TestBlobToRefusesA40DigitNameUnderFIPSOnly(t *testing.T) {
	t.Parallel()
	const name = "TestBlobToRefusesA40DigitNameUnderFIPSOnly"
	if fips140.Enforced() {
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		blob := strings.TrimSuffix(hostGit(t, repo, "rev-parse", "HEAD:a.txt"), "\n")
		r := &runs{}
		var buf bytes.Buffer
		err := newGit(t, gittest.GitPath(t), r).BlobTo(t.Context(), repo, blob, &buf, 1<<10)
		if !errors.Is(err, errors.ErrUnsupported) || !strings.Contains(err.Error(), "fips140=only") || r.verbs() != nil || buf.Len() != 0 {
			t.Errorf("BlobTo of a 40-digit name under fips140=only: %v, runs %q, %d bytes, want an error matching errors.ErrUnsupported naming the mode, and no run", err, r.verbs(), buf.Len())
		}
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The helper's TestMain is testkit.Main, which finds go's folders by GOCACHE, GOMODCACHE and
	// GOPATH, as testkit.Main set them here, or else by the cache and home folders; on Windows those
	// are LOCALAPPDATA's and USERPROFILE's, and proc.Bare gives the first of them nothing. So the
	// helper takes the three as this run has them.
	env := append(proc.Bare("GOCACHE", "GOMODCACHE", "GOPATH"), "GODEBUG=fips140=only")
	c := proc.Cmd{Path: self, Args: []string{"-test.run=^" + name + "$", "-test.count=1", "-test.v"}, Env: env, Timeout: 2 * time.Minute, MaxOutput: 1 << 20, Drain: drain}
	res, err := proc.Run(t.Context(), c)
	if err != nil || res.Code != 0 || !bytes.Contains(res.Stdout, []byte("--- PASS: "+name)) {
		t.Errorf("the helper under GODEBUG=fips140=only: exit %d, %v\n%s\n%s", res.Code, err, res.Stdout, res.Stderr)
	}
}
