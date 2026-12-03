package gitrun

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/go-testkit/fake"
)

// writeTree is a caller's Writes verb with a Deadline of d.
func writeTree(d time.Duration) Verb {
	return Verb{Name: "write-tree", Args: []Arg{Word("write-tree")}, Max: maxStdout, Writes: true, Deadline: d}
}

// TestADeadlineVerbEndsAtItsDeadlineScaled: a Writes verb's Deadline is its run's deadline, shortened
// as WithDeadline shortens every run: 1 minute under WithDeadline(500ms) is 3 seconds, not the 500
// milliseconds of a verb without one and not the 120 seconds of a Long verb's most.
//
// What it costs when this fails: a clone of a large repository is ended at 10 seconds, or at 120,
// and leaves a half-made folder; or a Deadline ignores WithDeadline and a test's hung git waits for
// 15 minutes.
//
// The hook and filter reads before the verb run under the Git's own 500 milliseconds, so a machine
// slow to start the stand-in ends a read instead; the observer then saw no write-tree, and the run is
// tried again, up to five times. Under 100 milliseconds a Windows runner ended the hook read in all
// five tries.
func TestADeadlineVerbEndsAtItsDeadlineScaled(t *testing.T) {
	t.Parallel()
	path := standIn(t, fake.When("* version", fake.Out(gitVersion), fake.Exit(0)), unhooked(), unfiltered(), fake.Sleep(10*time.Minute))
	for try := 1; ; try++ {
		r := &runs{}
		g := newGit(t, path, r, WithDeadline(500*time.Millisecond))
		start := time.Now()
		_, err := g.Run(t.Context(), t.TempDir(), writeTree(time.Minute), Input{Hooks: value(t, Path(), t.TempDir())})
		took := time.Since(start)
		if seen := r.verbs(); len(seen) == 0 || seen[len(seen)-1] != "write-tree" {
			if try == 5 {
				t.Fatalf("the hook and filter reads never ended within 500ms in 5 tries: runs %q, %v", seen, err)
			}
			continue
		}
		if !errors.Is(err, ErrDeadline) {
			t.Fatalf("a hung git under Deadline 1m: %v, want ErrDeadline", err)
		}
		if took < 3*time.Second || took > time.Minute {
			t.Errorf("a hung git under Deadline 1m and WithDeadline(500ms) ended after %s, want from 3s and well before 120s", took)
		}
		return
	}
}

// TestADeadlineOutOfBoundsStartsNothing: a Deadline on a verb without Writes, on a Long verb, below
// 10 seconds or past MaxDeadline is ErrUnknownVerb, and git is not started.
//
// What it costs when this fails: a read is given 15 minutes to hang on a lock, or a negative or
// tiny Deadline ends a clone before it starts writing.
func TestADeadlineOutOfBoundsStartsNothing(t *testing.T) {
	t.Parallel()
	long := writeTree(time.Minute)
	long.Long = true
	read := revParse()
	read.Deadline = time.Minute
	for _, c := range []struct {
		name string
		v    Verb
		vals []Value
	}{
		{"a Deadline of 1m without Writes", read, []Value{value(t, Rev(), "main")}},
		{"a Deadline of 1m on a Long verb", long, nil},
		{"a Deadline of 5s", writeTree(5 * time.Second), nil},
		{"a Deadline of MaxDeadline and 1s", writeTree(MaxDeadline + time.Second), nil},
		{"a negative Deadline", writeTree(-time.Minute), nil},
	} {
		path, log := logged(t)
		r := &runs{}
		g := newGit(t, path, r)
		in := Input{}
		if c.v.Writes {
			in.Hooks = value(t, Path(), t.TempDir())
		}
		if _, err := g.Run(t.Context(), t.TempDir(), c.v, in, c.vals...); !errors.Is(err, ErrUnknownVerb) {
			t.Errorf("%s: %v, want ErrUnknownVerb", c.name, err)
		}
		startedNothing(t, c.name, log, r)
	}
	for _, d := range []time.Duration{deadline, MaxDeadline} {
		if err := held(writeTree(d)); err != nil {
			t.Errorf("a Writes verb with Deadline %s: %v, want it held", d, err)
		}
	}
}

// TestADeadlineVerbIsGivenItsStopGrace: a git that catches SIGTERM, writes a mark and exits, run
// with a Deadline and ended at it, has written the mark when Run returns, where proc holds a grace
// (Unix); under a zero Deadline it is killed at once and writes none. Where proc holds no grace for
// the run (Windows, without a terminal) the Deadline run is killed at once too, and is still run,
// not refused. A deadline that came before the stand-in set its trap says only that the machine
// was slow to start it, so the run is tried again with twice the wait.
//
// What it costs when this fails: a clone ended at its deadline leaves its half-made folder, and a
// worktree add its index.lock, which the caller then reads as another git's lock for good.
func TestADeadlineVerbIsGivenItsStopGrace(t *testing.T) {
	t.Parallel()
	trapgit := fake.From("github.com/birdtable/go-gitrun/gitrun/testdata/trapgit")
	probe := trapgit.Program(t, t.TempDir(), "git")
	_, noGrace := proc.Holds(proc.Cmd{Path: probe, Timeout: time.Second, MaxOutput: 1, Grace: stopGrace})
	graceHeld := noGrace == nil
	for _, c := range []struct {
		name     string
		deadline time.Duration
		want     bool
	}{
		{"a Deadline run", deadline, graceHeld},
		{"a run with no Deadline", 0, false},
	} {
		for wait := 200 * time.Millisecond; ; wait *= 2 {
			if wait > deadline {
				t.Fatalf("%s: the git never set its trap, even given %s", c.name, wait/2)
			}
			dir := t.TempDir()
			term, ready := filepath.Join(dir, "term"), filepath.Join(dir, "ready")
			path := trapgit.Program(t, t.TempDir(), "git", fake.When("* version", fake.Out(gitVersion), fake.Exit(0)), unhooked(), unfiltered(),
				fake.Custom("trap", term), fake.WriteFile(ready, "x"), fake.Sleep(time.Minute))
			g := newGit(t, path, &runs{}, WithDeadline(wait))
			_, err := g.Run(t.Context(), t.TempDir(), writeTree(c.deadline), Input{Hooks: value(t, Path(), t.TempDir())})
			if _, statErr := os.Stat(ready); statErr != nil {
				continue
			}
			if !errors.Is(err, ErrDeadline) {
				t.Fatalf("%s: %v, want ErrDeadline", c.name, err)
			}
			_, statErr := os.Stat(term)
			if got := statErr == nil; got != c.want {
				t.Errorf("%s, grace held here %v: the git's SIGTERM mark written %v, want %v", c.name, graceHeld, got, c.want)
			}
			break
		}
	}
}
