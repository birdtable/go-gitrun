package gitrun

import (
	"encoding/binary"
	"errors"
	"slices"

	"github.com/birdtable/go-files/fileprint"
	"github.com/birdtable/go-proc/proc"
)

// store is where a Git made with KeepIn keeps reads across processes: go-files' keep.Store. Get
// answers the value kept at key while the print it was put with has not moved, and false for
// anything else, never an error; Put keeps val with p, only where p is settled.
type store interface {
	Get(key string) ([]byte, bool)
	Put(key string, val []byte, p fileprint.Print) error
}

// diskFormat is the first part of every key gitrun keeps on disk, so an entry of another layout
// is never read as this one's.
const diskFormat = "gitrun-kept 1\x00"

// maxKeptResult is the most of a kept run's stdout and stderr together: a larger run runs again.
const maxKeptResult = 1 << 20

// onDisk is whether a run of v, with the refs of in, is kept across processes by g: a caller's kept
// read (keptShape), or gitrun's own read marked disk, those that answer the caller or decide only
// what Ready decides, and only a run given no environment of its own (in.Env), whose variables
// would be in its key, which the store holds. The hook, include and helper reads stay in the process,
// as every check before a write reads live in a new one.
func (g *Git) onDisk(v Verb, in Input) bool {
	return g.disk != nil && keepsConfigs && !v.Writes && !v.stream && len(in.Env) == 0 && (in.kept || v.disk)
}

// diskKey is the key a read of kind and key by the git at path is kept by on disk, or "" for a read
// not on disk (on) or by a git whose version this process has not read: the version is in it, as a
// launcher stays one file while its git changes (every print holds the launcher's file).
func (g *Git) diskKey(on bool, path, kind, key string) (k string) {
	g.mu.Lock()
	if on && g.bandPath == path {
		k = diskFormat + g.found.text + "\x00" + kind + "\x00" + key
	}
	g.mu.Unlock()
	return k
}

// diskForm is the run of v kept as res that is put on disk, and false for none: res itself, but
// for a told read, which puts programsForm's rows of its stdout, and only from a run with nothing
// on stderr.
func diskForm(v Verb, res proc.Result) (proc.Result, bool) {
	if !v.told {
		return res, true
	}
	form, ok := programsForm(res.Stdout)
	return proc.Result{Code: res.Code, Stdout: form}, ok && len(res.Stderr) == 0
}

// encodeResult is what a kept run is put on disk as: its exit code, its stdout and its stderr,
// each length-first.
func encodeResult(res proc.Result) []byte {
	b := binary.AppendVarint(nil, int64(res.Code))
	b = binary.AppendUvarint(b, uint64(len(res.Stdout)))
	b = append(b, res.Stdout...)
	b = binary.AppendUvarint(b, uint64(len(res.Stderr)))
	return append(b, res.Stderr...)
}

// errKept is a kept entry gitrun does not read: what it holds is a miss.
var errKept = errors.New("a kept entry gitrun does not read")

// decodeResult reads what encodeResult wrote, strictly: a code that is not 0 or 1, a length past
// what is left or past maxKeptResult, or a byte past the end is errKept.
func decodeResult(b []byte) (proc.Result, error) {
	code, n := binary.Varint(b)
	if n <= 0 || code != 0 && code != 1 {
		return proc.Result{}, errKept
	}
	stdout, b, ok := lengthFirst(b[n:])
	if !ok {
		return proc.Result{}, errKept
	}
	stderr, b, ok := lengthFirst(b)
	if !ok || len(b) != 0 || len(stdout)+len(stderr) > maxKeptResult {
		return proc.Result{}, errKept
	}
	return proc.Result{Code: int(code), Stdout: stdout, Stderr: stderr}, nil
}

// lengthFirst is the bytes a uvarint length at b's start says, copied, and what follows them.
func lengthFirst(b []byte) (field, rest []byte, ok bool) {
	size, n := binary.Uvarint(b)
	if n <= 0 || size > maxKeptResult || size > uint64(len(b[n:])) {
		return nil, nil, false
	}
	return slices.Clone(b[n : n+int(size)]), b[n+int(size):], true
}

// encodePaths is a read set put on disk: a count, then each path length-first.
func encodePaths(paths []string) []byte {
	b := binary.AppendUvarint(nil, uint64(len(paths)))
	for _, p := range paths {
		b = binary.AppendUvarint(b, uint64(len(p)))
		b = append(b, p...)
	}
	return b
}

// maxKeptPaths is the most paths a kept read set holds: readSet's base, the 64 include files it
// follows, and the refs of a kept read.
const maxKeptPaths = 256

// decodePaths reads what encodePaths wrote, strictly: past maxKeptPaths, a path checkPath refuses
// (readSet makes every path absolute and clean), a set not sorted and compact, or a byte past the end is errKept.
func decodePaths(b []byte) ([]string, error) {
	count, n := binary.Uvarint(b)
	if n <= 0 || count > maxKeptPaths {
		return nil, errKept
	}
	paths, b := make([]string, 0, count), b[n:]
	for range count {
		field, rest, ok := lengthFirst(b)
		if !ok || checkPath(string(field)) != nil {
			return nil, errKept
		}
		paths, b = append(paths, string(field)), rest
	}
	if len(b) != 0 || !slices.IsSorted(paths) || len(slices.Compact(slices.Clone(paths))) != len(paths) {
		return nil, errKept
	}
	return paths, nil
}
