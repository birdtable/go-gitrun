package gitrun

import (
	"context"
	"fmt"
	"io"

	"github.com/birdtable/go-proc/proc"
)

// streamCap is the cap of a stream verb whose caller passes limit and whose git prints room bytes
// past what the caller is given. A limit under 1, or one that leaves no room in an int, is an
// ErrValue.
func streamCap(limit int64, room int) (int, error) {
	if most := int64(maxStream - room); limit < 1 || limit > most {
		return 0, fmt.Errorf("%w: the cap %d is outside 1 to %d", errValue, limit, most)
	}
	return int(limit) + room, nil
}

// streamOut is a stream verb's writer (Input.out). It hands each read of git's stdout to take, and
// at take's first error it keeps the error, ends the run and takes no more, so a writer that fails
// does not leave git printing to the end. proc never calls Write after Run returns, so err is read
// then.
type streamOut struct {
	take func([]byte) error
	stop context.CancelFunc
	err  error
}

func (o *streamOut) Write(p []byte) (int, error) {
	if o.err == nil {
		o.err = o.take(p)
	}
	if o.err != nil {
		o.stop()
		return 0, o.err
	}
	return len(p), nil
}

// run is proc.Run of c with its stdout streamed to o: proc keeps no copy, and a slow o makes git
// wait. Result.Stderr is what streamErr kept.
func (o *streamOut) run(ctx context.Context, c proc.Cmd) (proc.Result, error) {
	ctx, o.stop = context.WithCancel(ctx)
	defer o.stop()
	said := &streamErr{}
	c.Stream, c.Stdout, c.Stderr = true, o, said
	res, err := proc.Run(ctx, c)
	res.Stderr = said.kept
	return res, err //nolint:wrapcheck // start reads proc's error as proc gave it (result, proc.Ended), as from its own proc.Run
}

// streamErr keeps the first maxStderr bytes of a stream run's stderr and one more, by which result
// tells one past the cap, and drops the rest: with no writer proc would keep as much of it as the
// caller's limit.
type streamErr struct{ kept []byte }

func (e *streamErr) Write(p []byte) (int, error) {
	e.kept = append(e.kept, p[:min(len(p), maxStderr+1-len(e.kept))]...)
	return len(p), nil
}

// writeAll writes p to w; a short write with no error is io.ErrShortWrite.
func writeAll(w io.Writer, p []byte) error {
	n, err := w.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return err
}
