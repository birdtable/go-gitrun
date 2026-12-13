package gitrun

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"strings"
	"time"
)

// MakeTag makes the annotated tag refs/tags/<name> of object, with message its message and who
// its tagger, and answers the full name of the tag object. The object is written by git mktag and
// the ref by git update-ref with the zero object name as its old value, so git makes the ref only
// where there is none: no hook, editor or tag.gpgSign takes part, the tag is unsigned, and nothing
// is pushed. A tag already there, before or as the ref is written, is an error matching
// fs.ErrExist that names it and its object, and it is not moved.
//
// name is checked by TagName, an ErrBadRev otherwise. object is a revision peeled with ^{object},
// resolved before the tag is made: one that names none is a *Missing. Its type, read by cat-file,
// is the tag's type line, so a tag of a tag, a tree or a blob is made as one of a commit. who is
// as CommitTreeAs's: the zero Identity is the repository's user.name and user.email, a *NotReady,
// NoIdentity, naming what is missing when they are not set, and never gitrun <gitrun@invalid>; a
// half that is empty or holds <, >, a newline or a NUL is an ErrValue. The tagger's time is the
// clock's, in its zone. A message past 64 KiB or holding a NUL is an ErrValue, and one that does
// not end in a newline is given one, as git tag gives it. Each refusal starts nothing.
//
// mktag fires no hook, so it runs as gitrun's own Writes verb with an empty hooks folder and no hook
// read; update-ref fires reference-transaction, so it takes the hook read.
func (g *Git) MakeTag(ctx context.Context, root, name, object, message string, who Identity) (string, error) {
	t, err := TagName().Value(name)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errBadRev, err)
	}
	if err := dashed(object); err != nil {
		return "", err
	}
	r, err := rev(object)
	if err != nil {
		return "", err
	}
	if err := checkMessage(message); err != nil {
		return "", err
	}
	if message != "" && !strings.HasSuffix(message, "\n") {
		message += "\n"
	}
	if err := checkGiven(who); err != nil {
		return "", err
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return "", err
	}
	if who, err = s.as(ctx, who); err != nil {
		return "", err
	}
	if err := s.noTag(ctx, name); err != nil {
		return "", err
	}
	o, err := s.resolveAs(ctx, r, objectOf())
	if err != nil {
		return "", err
	}
	typ, err := s.objectType(ctx, o)
	if err != nil {
		return "", err
	}
	text := fmt.Sprintf("object %s\ntype %s\ntag %s\ntagger %s <%s> %d %s\n\n%s",
		o.text, typ, name, who.Name, who.Email, time.Now().Unix(), time.Now().Format("-0700"), message)
	out, err := s.withHooks(ctx, verbMakeTag(), Input{Stdin: []byte(text)})
	if err != nil {
		return "", answer("git mktag failed", err)
	}
	id, err := parseOIDLine(out)
	if err != nil {
		return "", &Failed{What: "git mktag printed what it does not print", Err: err}
	}
	zero, err := OID().Value(strings.Repeat("0", len(id.text)))
	if err != nil {
		return "", err
	}
	if _, err := s.withHooks(ctx, verbMakeTagRef(), Input{}, t, id, zero); err != nil {
		if err := s.noTag(ctx, name); err != nil {
			return "", err
		}
		return "", answer("git update-ref failed", err)
	}
	return id.text, nil
}

// objectType is the type of the object o, as git cat-file reads it: commit, tree, blob or tag.
func (s *session) objectType(ctx context.Context, o Value) (string, error) {
	out, err := s.run(ctx, verbTypes(), Input{Stdin: []byte(o.text + "\n")})
	if err != nil {
		return "", s.lacking(ctx, "git cat-file failed", err)
	}
	typ, ok := bytes.CutPrefix(bytes.TrimSuffix(out, []byte{'\n'}), []byte(o.text+" "))
	if !ok || !strings.Contains(" commit tree blob tag ", " "+string(typ)+" ") {
		return "", &Failed{What: "git cat-file printed what it does not print", Err: fmt.Errorf("%q", clip(string(out)))}
	}
	return string(typ), nil
}

// noTag is nil when the repository has no refs/tags/<name>, and an error matching fs.ErrExist that
// names it and its object when it has.
func (s *session) noTag(ctx context.Context, name string) error {
	oid, _, found, err := s.tagRef(ctx, name)
	if err != nil {
		return err
	}
	if found {
		return fmt.Errorf("gitrun: the tag %q is already at %s: %w", clip(name), oid, fs.ErrExist)
	}
	return nil
}

// objectOf is the kind of a revision written as the object it names, of any type: rev-parse peels
// it with ^{object}.
func objectOf() Kind {
	return NewKind("rev", checkRev, func(s string) string { return s + "^{object}" })
}

// verbMakeTag has git mktag write the tag object on stdin, after its own check of it and of the
// type of the object it names, and print its name. mktag fires no hook, so it is noHook; it runs
// as gitrun's own Writes verb alone (ownWrites).
func verbMakeTag() Verb {
	return Verb{Name: "make-tag", Args: words("mktag"), Max: maxStdout, Stdin: true, Objects: true, Writes: true, noHook: true, own: true}
}

// verbMakeTagRef has git update-ref make refs/tags/<name> at a tag object, with the zero object
// name as the old value, so that it makes the ref only where there is none. It fires
// reference-transaction, so it takes the hook read.
func verbMakeTagRef() Verb {
	return Verb{
		Name:    "make-tag-ref",
		Args:    append(words("update-ref", "--no-deref", "--end-of-options"), Joined(tagsPrefix, TagName()), Slot(OID()), Slot(OID())),
		Max:     maxStdout,
		Objects: true,
		Writes:  true,
	}
}
