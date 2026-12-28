package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// FetchTag fetches the one tag refs/tags/<name> from root's repository's remote, by its name, into
// refs/tags/<name>, and writes no other ref. It never forces: a local tag of that name at the
// object the remote advertises is nil, with nothing fetched, and one at another object is an error
// matching fs.ErrExist that names both objects, with the tag left as it was. A tag the remote does
// not advertise is an error matching fs.ErrNotExist, with nothing fetched.
//
// remote is checked as RemoteRefs checks it, the name of a remote with a remote.<name>.url, and
// name by TagName: anything else is an ErrValue or an ErrBadRev, and starts nothing. A Git made
// without WithHome is ErrSlots. The remote is read first, by RemoteRefs' TagRef, then the fetch is
// `fetch --no-tags --refmap= --no-prune --no-prune-tags --no-write-fetch-head --end-of-options
// <remote> refs/tags/<name>:refs/tags/<name>`, with no +, as a Login verb whose Transports are
// https, ssh and file, under every pin a Writes verb with Transports takes: so no tag is followed,
// no configured refspec maps a ref, nothing is pruned, and FETCH_HEAD is not written. A
// configuration of any scope the fetch reads that sets fetch.bundleURI, whose bundles git fetches
// first and writes under refs/bundles/, is a *NotReady, BundleConfig, and nothing is fetched. fetch
// fires hook events, so the fetch takes a Writes verb's hook read: HookConfig refuses it as it
// refuses a caller's fetch.
//
// The listing and the fetch are each a Long verb: against a host that does not answer, the listing
// alone may take 120 seconds, and the two together up to 240, the short local reads aside.
// WithDeadline shortens both, and the end of ctx ends either at once.
func (g *Git) FetchTag(ctx context.Context, root, remote, name string) error {
	if _, err := remoteName().Value(remote); err != nil {
		return err
	}
	if _, err := TagName().Value(name); err != nil {
		return err
	}
	switch _, err := g.RemoteURL(ctx, root, remote); {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %q names no remote with a url", errValue, clip(remote))
	case err != nil:
		return err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return err
	}
	if err := s.noBundle(ctx); err != nil {
		return err
	}
	local, _, found, err := s.tagRef(ctx, name)
	if err != nil {
		return err
	}
	refs, err := g.RemoteRefs(ctx, root, remote, TagRef(name))
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return fmt.Errorf("gitrun: the remote %q has no tag %q: %w", clip(remote), clip(name), fs.ErrNotExist)
	}
	switch {
	case found && local == refs[0].OID:
		return nil
	case found:
		return fmt.Errorf("gitrun: the tag %q is %s here and %s on the remote %q, and FetchTag never moves a tag: %w",
			clip(name), local, refs[0].OID, clip(remote), fs.ErrExist)
	}
	spec := tagSpec()
	r, err := remoteName().Value(remote)
	if err != nil {
		return err
	}
	t, err := spec.Value(name)
	if err != nil {
		return err
	}
	if _, err := g.login(ctx, root, verbFetchTag(spec), r, t); err != nil {
		return answer("git fetch failed", err)
	}
	return nil
}

// tagSpec is the kind of a tag's name written as the refspec that fetches it to itself with no +:
// refs/tags/<name>:refs/tags/<name>. Each call makes a kind of its own, so FetchTag makes one and
// gives it to both the value and the verb.
func tagSpec() Kind {
	return NewKind("tag", checkTag, func(s string) string { return tagsPrefix + s + ":" + tagsPrefix + s })
}

// verbFetchTag fetches one refspec of spec's kind from a remote by its name: no tag followed
// (--no-tags), no refspec of remote.<name>.fetch mapping what it fetches (--refmap=, empty), nothing
// pruned (--no-prune, --no-prune-tags, over fetch.prune, fetch.pruneTags and the remote's), and no
// FETCH_HEAD written. It is a Login verb with RemoteRefs' Transports; fetch fires hook events, so it
// is no noHook verb.
func verbFetchTag(spec Kind) Verb {
	args := slices.Concat(words("fetch", "--no-tags", "--refmap=", "--no-prune", "--no-prune-tags", "--no-write-fetch-head",
		"--end-of-options"), []Arg{Slot(remoteName()), Slot(spec)})
	return Verb{Name: "fetch-tag", Args: args, Max: maxStdout, Writes: true, Transports: remoteTransports(), Login: true, Long: true}
}

// noBundle is a *NotReady, BundleConfig, when a scope of the configuration a run in the session
// reads sets fetch.bundleURI: git fetch then fetches each bundle it names before the remote, and
// writes a ref under refs/bundles/ for each ref a bundle holds, and no option of fetch turns it off.
func (s *session) noBundle(ctx context.Context) error {
	out, err := s.run(ctx, verbPrograms(), Input{})
	if err != nil {
		return answer("git config could not be read", err)
	}
	if _, _, err := parsePrograms(out); err != nil {
		return &Failed{What: "git config printed what it does not print", Err: err}
	}
	for len(out) > 0 {
		_, rest, _ := bytes.Cut(out, []byte{0})
		entry, rest, _ := bytes.Cut(rest, []byte{0})
		out = rest
		key, _, _ := bytes.Cut(entry, []byte{'\n'})
		if strings.EqualFold(string(key), "fetch.bundleURI") {
			return &NotReady{Reason: BundleConfig, Found: "fetch.bundleuri"}
		}
	}
	return nil
}

// verbTagRef reads the one ref refs/tags/<name>, its full name, its object's name and type.
// for-each-ref matches a pattern whole or up to a /, so the name is matched whole after.
func verbTagRef() Verb {
	return Verb{
		Name:    "tag-ref",
		Args:    append(words("for-each-ref", "--format=%(refname)%00%(objectname)%00%(objecttype)"), Joined(tagsPrefix, TagName())),
		Max:     maxStdout,
		Objects: true,
	}
}

// tagRef is the object refs/tags/<name> points at, not peeled, and its type, and whether there is
// such a ref.
func (s *session) tagRef(ctx context.Context, name string) (oid, typ string, found bool, err error) {
	t, err := TagName().Value(name)
	if err != nil {
		return "", "", false, err
	}
	out, err := s.run(ctx, verbTagRef(), Input{}, t)
	if err != nil {
		return "", "", false, s.lacking(ctx, "git for-each-ref failed", err)
	}
	oid, typ, found, err = parseTagRef(out, tagsPrefix+name)
	if err != nil {
		return "", "", false, &Failed{What: "git for-each-ref printed what it does not print", Err: err}
	}
	return oid, typ, found, nil
}

// parseTagRef reads what verbTagRef prints: no line, or lines of a ref's name, its object's name and
// type, separated by NUL. It answers the line of ref, whole; a ref below it is passed over.
func parseTagRef(out []byte, ref string) (oid, typ string, found bool, err error) {
	if len(out) > 0 && out[len(out)-1] != '\n' {
		return "", "", false, errors.New("a last line with no newline")
	}
	for line := range bytes.SplitSeq(bytes.TrimSuffix(out, []byte{'\n'}), []byte{'\n'}) {
		if len(line) == 0 && len(out) == 0 {
			break
		}
		f := strings.Split(string(line), "\x00")
		if len(f) != 3 || checkOID(f[1]) != nil || !slices.Contains([]string{"commit", "tree", "blob", "tag"}, f[2]) {
			return "", "", false, fmt.Errorf("%q is no line of a tag's ref", clip(string(line)))
		}
		if f[0] != ref {
			continue
		}
		if found {
			return "", "", false, fmt.Errorf("the ref %q is listed twice", clip(ref))
		}
		oid, typ, found = f[1], f[2], true
	}
	return oid, typ, found, nil
}

// TagMessage answers the message of the annotated tag refs/tags/<name>, read from its tag object as
// stored, as Messages reads a commit's: a header that names an encoding other than UTF-8, or a NUL
// in the message, is ErrHidden naming the tag. A signed tag's signature, which git keeps at the end
// of the message, is not part of it: the message ends where the last line that starts a PGP, X.509
// or SSH signature starts, as git's %(contents) does, which leaves out %(contents:signature). A tag
// of a tag answers the named tag's own message. A lightweight tag, a ref to an object that is no tag,
// is an error matching ErrNotAnnotated; no tag of that name a *Missing; and a name TagName refuses an
// ErrBadRev, which starts nothing.
func (g *Git) TagMessage(ctx context.Context, root, name string) (string, error) {
	if _, err := TagName().Value(name); err != nil {
		return "", err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return "", err
	}
	oid, typ, found, err := s.tagRef(ctx, name)
	switch {
	case err != nil:
		return "", err
	case !found:
		return "", &Missing{Rev: tagsPrefix + name}
	case typ != "tag":
		return "", fmt.Errorf("%w: the tag %q points at the %s %s", errNotAnnotated, clip(name), typ, oid)
	}
	raw, err := s.run(ctx, verbBlobs(), Input{Stdin: []byte(oid + "\n")})
	if err != nil {
		return "", s.lacking(ctx, "git cat-file failed", err)
	}
	objs, err := catObjects(raw, []string{oid}, "tag")
	if err != nil {
		return "", &Failed{What: "git cat-file printed what it does not print", Err: err}
	}
	text, err := stored(objs[0])
	if err != nil {
		return "", fmt.Errorf("%w: the tag %q: %w", errHidden, clip(name), err)
	}
	return unsigned(text), nil
}

// signatureStarts is the first line of each signature git keeps in a tag's message: PGP's, X.509's
// and SSH's, gpg-interface.c's.
func signatureStarts() []string {
	return []string{"-----BEGIN PGP SIGNATURE-----", "-----BEGIN PGP MESSAGE-----", "-----BEGIN SIGNED MESSAGE-----", "-----BEGIN SSH SIGNATURE-----"}
}

// unsigned is msg up to the start of its last line that starts with one of signatureStarts, or the
// whole of msg with none: git's parse_signed_buffer, which %(contents) and %(contents:signature)
// split a tag's message by.
func unsigned(msg string) string {
	at := len(msg)
	for i := 0; i < len(msg); {
		if slices.ContainsFunc(signatureStarts(), func(p string) bool { return strings.HasPrefix(msg[i:], p) }) {
			at = i
		}
		end := strings.IndexByte(msg[i:], '\n')
		if end < 0 {
			break
		}
		i += end + 1
	}
	return msg[:at]
}
