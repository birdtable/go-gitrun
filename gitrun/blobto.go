package gitrun

import (
	"bytes"
	"context"
	"crypto/fips140"
	"crypto/sha1" //nolint:gosec // G505: computes git's own SHA-1 object id to compare with the id given; as strong as git's naming and no stronger
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"strings"
)

// blobRoom is what a stream read of one object prints past the blob: its header line, at most
// blobHeader bytes with its newline, and the newline after the blob.
const blobRoom = blobHeader + 1

// maxBlobTo is the most BlobTo's caller may pass as its limit: the stream cap less blobRoom.
const maxBlobTo = maxStream - blobRoom

// BlobTo writes to w the content of the blob oid names, a full object name of 40 or 64 lower-case
// hexadecimal digits, as cat-file --batch prints it, up to limit bytes, 1 to 64 MiB less 97: the
// raw blob as stored, no filter or textconv run, so a smudge, clean or process filter the
// configuration defines in any scope is no refusal, unlike Archive's. The oid is never a revision:
// one that is short, holds anything but those digits (HEAD:path, main~1) or starts with - is an
// ErrValue and starts nothing, as are a nil w and a limit out of range. git reads the oid on its
// stdin, never its argv.
//
// git's header line comes first, and decides before any byte reaches w: an oid the repository
// holds no object for is a *Missing; one that names a tree, a commit or a tag is an ErrValue
// naming its type; a blob past limit is a *Failed matching ErrPastCap, and w is given nothing.
// Otherwise w is given exactly the blob's bytes, then git's newline after them and its exit 0 are
// checked: a blob that ends short, or anything git prints past it, is a *Failed, never a whole
// read. A write to w that fails, or writes short with no error (io.ErrShortWrite), ends the run
// and is the error, wrapped; w may hold part of the blob then, which the caller discards, as it
// does on any error.
//
// As the bytes pass, BlobTo hashes them as git names a blob, "blob", the size and a NUL, then the
// bytes, by SHA-1 for an oid of 40 digits and SHA-256 for one of 64, and compares the sum with oid
// after the last byte. An object stored under a name not its own, another blob's put at oid, is a
// *Failed then: every byte was written to w, and the call failed. Go's SHA-1 detects no crafted
// collision, so an object made to collide with oid's passes.
//
// Under GODEBUG=fips140=only, which refuses SHA-1, an oid of 40 digits is an error matching
// errors.ErrUnsupported that names the mode, and starts nothing; one of 64 is read.
//
// BlobTo keeps no copy of its own: the header line, and the reads it hands w as they come. proc
// keeps what it hands on and queues what w has not yet taken (Archive's stream), so with a w
// slower than git, memory holds up to about twice limit.
func (g *Git) BlobTo(ctx context.Context, root, oid string, w io.Writer, limit int64) error {
	id, err := oidValue(oid)
	if err != nil {
		return fmt.Errorf("BlobTo reads by a full object name: %w", err)
	}
	if len(id.text) == sha1.Size*2 && fips140.Enforced() {
		return fmt.Errorf("%w: BlobTo checks a 40-digit name by SHA-1, which GODEBUG=fips140=only refuses", errors.ErrUnsupported)
	}
	if w == nil {
		return fmt.Errorf("%w: BlobTo writes to no writer", errValue)
	}
	if limit < 1 || limit > maxBlobTo {
		return fmt.Errorf("%w: the cap %d is outside 1 to %d", errValue, limit, maxBlobTo)
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return err
	}
	run, stop := context.WithCancel(ctx)
	defer stop()
	b := &blobSink{oid: id.text, w: w, limit: limit, size: -1, stop: stop}
	_, err = s.run(run, verbBlobTo(int(limit)+blobRoom), Input{Stdin: []byte(id.text + "\n"), out: b})
	switch {
	case b.err != nil:
		return b.err
	case err != nil:
		return s.lacking(ctx, "git cat-file failed", err)
	case b.size < 0 || b.left > 0 || !b.ended:
		return catFileOdd(fmt.Errorf("the blob %s ended short", id.text))
	}
	return nil
}

// blobSink is BlobTo's writer for git's stdout: it reads cat-file --batch's header line, hands w
// exactly the blob's bytes, and reads the newline after them. Its first refusal is kept, the run
// stopped, and every later Write refused, so proc hands it nothing more. proc never calls Write
// after Run returns, so BlobTo reads its fields then.
type blobSink struct {
	oid   string
	w     io.Writer
	limit int64
	stop  context.CancelFunc
	// head is the header line as read so far, without its newline.
	head []byte
	// size is the blob's size, once the header is read, and -1 before; left is what w is still owed.
	size, left int64
	// sum hashes the object as git names it, from the header on; it is nil before the header.
	sum hash.Hash
	// ended is the newline after the blob, read.
	ended bool
	err   error
}

func (b *blobSink) Write(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	if err := b.take(p); err != nil {
		b.err = err
		b.stop()
		return 0, err
	}
	return len(p), nil
}

// take reads p, the next bytes git printed, and hands w the blob's among them.
func (b *blobSink) take(p []byte) error {
	for len(p) > 0 {
		var err error
		switch {
		case b.size < 0:
			p, err = b.line(p)
		case b.left > 0:
			p, err = b.blob(p)
		case !b.ended:
			if p[0] != '\n' {
				return catFileOdd(fmt.Errorf("the blob %s is not of the size its line gives", b.oid))
			}
			b.ended = true
			p = p[1:]
		default:
			return catFileOdd(fmt.Errorf("git printed past the blob %s", b.oid))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// line adds p's bytes up to a newline to the header line and, at the newline, reads the header;
// it is what of p follows the newline.
func (b *blobSink) line(p []byte) ([]byte, error) {
	part, rest, found := bytes.Cut(p, []byte{'\n'})
	if len(b.head)+len(part) >= blobHeader {
		return nil, catFileOdd(fmt.Errorf("the header of %s is not a line of under %d bytes", b.oid, blobHeader))
	}
	b.head = append(b.head, part...)
	if !found {
		return nil, nil
	}
	return rest, b.header()
}

// blob hands w the bytes of p it is still owed, and is the rest of p.
func (b *blobSink) blob(p []byte) ([]byte, error) {
	n := int(min(int64(len(p)), b.left))
	b.sum.Write(p[:n])
	wrote, err := b.w.Write(p[:n])
	if err == nil && wrote != n {
		err = io.ErrShortWrite
	}
	if err != nil {
		return nil, fmt.Errorf("gitrun: writing the blob %s: %w", b.oid, err)
	}
	b.left -= int64(n)
	if b.left == 0 {
		return p[n:], b.named()
	}
	return p[n:], nil
}

// named is nil when the sum of the object read, its header and all its bytes, is the oid asked
// for, and a *Failed when it is not: the object stored under oid is another's.
func (b *blobSink) named() error {
	if got := hex.EncodeToString(b.sum.Sum(nil)); got != b.oid {
		return &Failed{What: "the blob's bytes do not hash to its name", Err: fmt.Errorf("the object stored as %s hashes to %s", b.oid, got)}
	}
	return nil
}

// catFileOdd is the *Failed for output cat-file --batch does not print.
func catFileOdd(err error) error {
	return &Failed{What: "git cat-file printed what it does not print", Err: err}
}

// header reads the header line: the oid asked for and missing, or the oid, blob and a size up to
// limit.
func (b *blobSink) header() error {
	fields := strings.Split(string(b.head), " ")
	if len(fields) == 2 && fields[0] == b.oid && fields[1] == "missing" {
		return &Missing{Rev: b.oid}
	}
	if len(fields) != 3 || fields[0] != b.oid {
		return catFileOdd(fmt.Errorf("%q does not head the object %s", clip(string(b.head)), b.oid))
	}
	if fields[1] != "blob" {
		return fmt.Errorf("%w: the object %s is a %q, not a blob", errValue, b.oid, clip(fields[1]))
	}
	size, err := parseSize(fields[2])
	if err != nil {
		return catFileOdd(err)
	}
	if size > b.limit {
		return &Failed{What: "the blob is past the cap", Err: fmt.Errorf("%w: %s is %d bytes, past %d", errPastCap, b.oid, size, b.limit)}
	}
	b.size, b.left = size, size
	b.sum = sha256.New()
	if len(b.oid) == sha1.Size*2 {
		b.sum = sha1.New() //nolint:gosec // G401: computes git's own SHA-1 object id to compare with the id given; as strong as git's naming and no stronger
	}
	b.sum.Write(fmt.Appendf(nil, "blob %d\x00", size))
	if size == 0 {
		return b.named()
	}
	return nil
}
