// Package gitrun runs git, and every verb it runs is held to the same rules: the binary at a path
// the caller gives, never one found on PATH; a fixed prefix that no verb can take back; a bare
// environment; a cap on what it prints and a deadline; and a process tree of its own, through
// go-proc's proc.Run, killed whole when the run ends.
//
// A verb is a Verb: fixed words and typed slots. A caller's text enters an argv only as a Value of a
// slot's Kind, checked when it is made and again at the slot. Run refuses, before anything starts, a
// Verb that would undo what gitrun pins: a word before git's subcommand other than -c key=value, a
// -c on a key gitrun sets, an option that moves the repository, git's own folder or its
// configuration, a subcommand outside the list Verb names, and an environment name that would undo
// the bare environment.
//
// A Git is safe for concurrent use.
package gitrun

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/go-files/keep"
	"github.com/birdtable/go-gitrun/gitenv"
)

// Git runs git at one path. Make it with New.
type Git struct {
	path  string
	check func(ctx context.Context, path string) (string, error)
	// home is the add of gitenv.Home of WithHome's folder, nil without one.
	home  []string
	wait  time.Duration
	onRun func(Ran)
	// walked is a test's, run by TreeOf between its walk and its reads of the files: nil but
	// under testing.Testing().
	walked func(folder string)

	// work is the folder tempDir makes a run's folder in, "" for os.TempDir() (WorkIn).
	work string
	// known is one for a Git and each WorkIn makes of it, so KeepIn's store is open while any is held.
	*known

	// trees is the listings of the commits last read, by the commit's object name, each a
	// commit's whole tree with its submodules. It locks itself.
	trees *cache[[]Entry]
	// whole is the roots HasFolder read as naming no promisor remote, on a git 2.44 or later, by
	// the root as given. It locks itself.
	whole *cache[struct{}]
	// configs is the configuration reads kept on their files' prints (runConfig). It locks
	// itself.
	configs *configs
	// disk is where KeepIn's Git keeps reads across processes, nil without one (onDisk).
	disk store
}

// known is the band as last read: the path and file whose version was read, and what it read, all
// guarded by mu.
type known struct {
	mu       sync.Mutex
	bandPath string
	bandFile os.FileInfo
	found    version
}

// Option sets a Git up. New refuses one whose value is out of its range.
type Option func(*options)

type options struct {
	check    func(ctx context.Context, path string) (string, error)
	checkSet bool
	home     string
	homeSet  bool
	wait     time.Duration
	onRun    func(Ran)
	// testWait is a test's deadline for a stand-in git, past the 10 seconds a caller may give: only
	// a _test.go file of this package sets it, and New reads it only under testing.Testing().
	testWait time.Duration
	// testWalked is a test's change to the folder between TreeOf's walk and its reads: only a
	// _test.go file of this package sets it, and New reads it only under testing.Testing().
	testWalked func(folder string)
	keep       string
	keepSet    bool
}

// WithCheck has f called before every run with the path New was given, and the path f answers is
// the one started, held to New's rules for a path again. An error f answers is the run's, as f gave
// it, and nothing starts. New refuses a nil f.
func WithCheck(f func(ctx context.Context, path string) (string, error)) Option {
	return func(o *options) { o.check, o.checkSet = f, true }
}

// WithHome hands every run dir as its home (gitenv.Home), so git reads the account's own
// configuration there, but for a verb with NoAccount or NoHome. dir is a path of this system: New
// refuses one that is not absolute and clean, or holds a control character. Without WithHome no
// run is handed a home at all.
func WithHome(dir string) Option {
	return func(o *options) { o.home, o.homeSet = dir, true }
}

// WithDeadline shortens the deadline of every run, 10 seconds without it, to d; a Long verb's is
// twelve times d, and a verb with a Deadline has its Deadline times d over 10 seconds. New refuses a
// d that is not above 0 and at most 10 seconds.
func WithDeadline(d time.Duration) Option {
	return func(o *options) { o.wait = d }
}

// WithOnRun has f called after each run gitrun hands to proc.Run, once proc.Run has returned, with
// a record of it that is f's own: nothing f does to it reaches gitrun. A run refused before that is
// not seen. The record holds the run's whole environment,
// Input.Env as the caller gave it among it, so a caller that hands a secret there sees it in its own
// observer; gitrun adds no secret of its own. f is called on the goroutine that ran git, and a run
// returns only once f has.
func WithOnRun(f func(Ran)) Option {
	return func(o *options) { o.onRun = f }
}

// KeepIn has the Git keep reads across processes in a go-files keep store in folder, as
// docs/gitrun.md#the-kept-reads-across-processes says: a new Git on the same folder, as a new
// process makes, starts no git for a read another kept while no file it rests on has moved. folder
// is a path of this system: New refuses one that is not absolute and clean, or holds a control
// character, and makes it, mode 0700, where it is missing. New refuses with keep.ErrNotTrusted a
// folder that is a link, not a folder, another account's, open to its group or others, or carrying
// an access list. The folder should be the Git's alone. On Windows, and off Linux and macOS, nothing
// is kept there.
func KeepIn(folder string) Option {
	return func(o *options) { o.keep, o.keepSet = folder, true }
}

// Ran is the record of one run: the verb's name, the argv as it was started (the path first), its
// whole environment, the folder, and the exit code, -1 when it did not exit.
type Ran struct {
	Verb string
	Argv []string
	Env  []string
	Dir  string
	Code int
}

// The bounds of every run. A run past its deadline is ended and fails; one that prints past its cap
// fails, and what it printed is never cut and read as if it were whole.
const (
	deadline  = 10 * time.Second
	maxStdout = 64 << 10
	maxStderr = 4 << 10
	// maxListing is the cap of a verb that prints a tree, the index, the tags or a file's content.
	maxListing = 4 << 20
	// blobHeader is the room a batch read of objects gives the header of each, past its content.
	blobHeader = 96
	// maxStream is the most a stream verb's reader may pass as its cap: Archive's tar, which
	// proc keeps whole and queues for a slow writer, so memory holds up to about twice it.
	maxStream = 64 << 20
	// drain is how long a run reads a pipe that a process which left its tree still holds, once
	// the tree is killed (proc.Cmd.Drain).
	drain = 10 * time.Second
)

// New makes a Git that runs the program at path. It starts nothing and reads no file: a git that is
// missing is found when it is first run. path is absolute and clean on this system, UTF-8, and holds
// no control character and no =, which a launcher reads as a setting; anything else is ErrProgram.
// PATH is never searched.
func New(path string, opts ...Option) (*Git, error) {
	if err := checkProgram(path); err != nil {
		return nil, err
	}
	o := options{wait: deadline}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	g := &Git{path: path, check: o.check, wait: o.wait, onRun: o.onRun, known: &known{}, trees: newCache[[]Entry](maxTrees), whole: newCache[struct{}](maxTrees), configs: newConfigs()}
	if o.checkSet && o.check == nil {
		return nil, fmt.Errorf("%w: WithCheck was given no function", errValue)
	}
	if o.wait <= 0 || o.wait > deadline {
		return nil, fmt.Errorf("%w: the deadline %s is not above 0 and at most %s", errValue, o.wait, deadline)
	}
	if o.testWait > 0 && testing.Testing() {
		g.wait = o.testWait
	}
	if testing.Testing() {
		g.walked = o.testWalked
	}
	if o.homeSet {
		if err := checkPath(o.home); err != nil {
			return nil, fmt.Errorf("the home folder: %w", err)
		}
		home, err := gitenv.Home(o.home)
		if err != nil {
			return nil, fmt.Errorf("%w: the home folder: %w", errBadPath, err)
		}
		g.home = home
	}
	if o.keepSet {
		if err := checkPath(o.keep); err != nil {
			return nil, fmt.Errorf("the keep folder: %w", err)
		}
		s, err := keep.Open(o.keep)
		if err != nil {
			return nil, fmt.Errorf("the keep folder: %w", err)
		}
		// A Git has no Close: the store lets go of its folder once the Git, and each WorkIn made of
		// it, is unreachable, and known with them.
		runtime.AddCleanup(g.known, func(s *keep.Store) { _ = s.Close() }, s) //nolint:errcheck // a cleanup has no caller to tell: the folder is let go of with the Git, whether or not its handle closes clean
		if keepsConfigs {
			g.disk = s
		}
	}
	return g, nil
}

// checkProgram is nil for a path git may be started at.
func checkProgram(path string) error {
	if path == "" || !utf8.ValidString(path) || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("%w: %q is not an absolute, clean path", errProgram, clip(path))
	}
	if strings.ContainsFunc(path, unicode.IsControl) || strings.ContainsRune(path, '=') {
		return fmt.Errorf("%w: %q holds a control character or an =", errProgram, clip(path))
	}
	return nil
}

// program is the path this run starts: the check's answer, or New's path without one.
func (g *Git) program(ctx context.Context) (string, error) {
	path := g.path
	if g.check != nil {
		p, err := g.check(ctx, path)
		if err != nil {
			return "", err
		}
		path = p
	}
	if err := checkProgram(path); err != nil {
		return "", fmt.Errorf("the check answered: %w", err)
	}
	return path, nil
}

// observe hands the observer its own copy of r.
func (g *Git) observe(r Ran) {
	if g.onRun == nil {
		return
	}
	r.Argv, r.Env = slices.Clone(r.Argv), slices.Clone(r.Env)
	g.onRun(r)
}
