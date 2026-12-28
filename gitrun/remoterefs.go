package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// RemoteRef is one ref a remote advertises, as ls-remote prints it: its Name, as the remote names
// it, and the object OID it points at. Symref is the ref a symbolic ref points at, which HeadSymref
// alone asks for, and "" otherwise; a HEAD that points at a branch with no commit has no OID.
type RemoteRef struct {
	Name, OID, Symref string
}

// refForm is one of RefQuery's closed forms.
type refForm int

const (
	formAll refForm = iota + 1
	formTags
	formTag
	formHead
	formRef
)

// RefQuery is what RemoteRefs and RemoteRefsOf ask a remote for, one closed form of ls-remote
// each: AllRefs, AllTags, HeadSymref, TagRef or Ref. The zero RefQuery asks for nothing, and is an ErrValue.
type RefQuery struct {
	form refForm
	name string
}

// AllRefs asks for every ref the remote advertises, HEAD and each annotated tag's peeled line
// (refs/tags/<name>^{}) among them, in the remote's order.
func AllRefs() RefQuery { return RefQuery{form: formAll} }

// AllTags asks for every ref under refs/tags/ the remote advertises, each annotated tag's peeled
// line (refs/tags/<name>^{}) among them, in the remote's order: ls-remote --tags with no pattern,
// so the remote is asked for that prefix alone, and any other name is left out.
func AllTags() RefQuery { return RefQuery{form: formTags} }

// HeadSymref asks for the remote's HEAD, with the branch it points at as its Symref.
func HeadSymref() RefQuery { return RefQuery{form: formHead} }

// TagRef asks for refs/tags/<name> alone, name a TagName, so a tag whose name ends in
// refs/tags/<name> is left out; none is an empty list. A name TagName refuses is an ErrBadRev.
func TagRef(name string) RefQuery { return RefQuery{form: formTag, name: name} }

// Ref asks for the ref name alone, a full name of refs/ and a Rev, so a ref whose name ends in it
// is left out; none is an empty list. A name not under refs/ is an ErrValue, and one whose rest is
// no Rev an ErrBadRev.
func Ref(name string) RefQuery { return RefQuery{form: formRef, name: name} }

// RemoteRefs answers the refs root's repository's remote, by its name, advertises for q, by
// ls-remote, a Login verb whose Transports are https, ssh and file. remote must be the name of a
// remote with a remote.<name>.url, never a URL or a path: a name that is no Rev, or names no
// remote with a url, is an ErrValue, and starts no ls-remote. A Git made without WithHome is
// ErrSlots, as Login is. The run takes every pin Transports and Login name: no transport but the
// three, so a url.<base>.insteadOf to ext:: or a remote.<name>.vcs helper is refused by git; the
// repository's credential helpers, ssh command and upload-pack never run. ls-remote fires no hook
// event, so a configuration that names a hook (git 2.54 and later) is no HookConfig here: the run
// reads no hook key, and keeps a Writes verb's empty hooks folder and hook.<event>.enabled pins.
//
// The ls-remote is a Long verb, with a fetch's time: 120 seconds, or twelve times WithDeadline's, so
// a remote that does not answer holds the call that long; the end of ctx ends it at once.
//
// Only the ref q names is answered for TagRef and Ref, matched whole: ls-remote's pattern matches the
// end of a name, so refs/tags/x/refs/tags/v1 matches refs/tags/v1, and RemoteRefs leaves it out.
func (g *Git) RemoteRefs(ctx context.Context, root, remote string, q RefQuery) ([]RemoteRef, error) {
	r, err := remoteName().Value(remote)
	if err != nil {
		return nil, err
	}
	v, vals, want, err := q.verb(lsRemote)
	if err != nil {
		return nil, err
	}
	switch _, err := g.RemoteURL(ctx, root, remote); {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%w: %q names no remote with a url", errValue, clip(remote))
	case err != nil:
		return nil, err
	}
	out, err := g.login(ctx, root, v, append([]Value{r}, vals...)...)
	return remoteAnswer(out, err, q, want)
}

// remoteAnswer is the refs an ls-remote of q printed in out, its run's error err: --exit-code's 2,
// for the one ref want names, is an empty list; out is parsed and, for want, matched whole, and for
// AllTags held to refs/tags/.
func remoteAnswer(out []byte, err error, q RefQuery, want string) ([]RemoteRef, error) {
	if ex, ok := errors.AsType[*Exited](err); ok && ex.Code == 2 && want != "" {
		return nil, nil
	}
	if err != nil {
		return nil, answer("git ls-remote failed", err)
	}
	refs, err := parseRemoteRefs(out)
	if err != nil {
		return nil, &Failed{What: "git ls-remote printed what it does not print", Err: err}
	}
	switch {
	case want != "":
		refs = slices.DeleteFunc(refs, func(r RemoteRef) bool { return r.Name != want })
	case q.form == formTags:
		refs = slices.DeleteFunc(refs, func(r RemoteRef) bool { return !strings.HasPrefix(r.Name, "refs/tags/") })
	}
	return refs, nil
}

// verb is q's verb, made by ls from its name, its options and what follows the remote, the values
// of its slots after the remote's, and the one ref name it answers, or "" for every ref.
func (q RefQuery) verb(ls func(name string, opts []string, tail ...Arg) Verb) (Verb, []Value, string, error) {
	switch q.form {
	case formAll:
		return ls("ls-remote-all", nil), nil, "", nil
	case formTags:
		return ls("ls-remote-tags", []string{"--tags"}), nil, "", nil
	case formHead:
		return ls("ls-remote-head", []string{"--symref"}, Word("HEAD")), nil, "", nil
	case formTag:
		v, err := TagName().Value(q.name)
		if err != nil {
			return Verb{}, nil, "", err
		}
		return ls("ls-remote-tag", []string{"--exit-code", "--tags"}, Joined("refs/tags/", TagName())), []Value{v}, "refs/tags/" + q.name, nil
	case formRef:
		rest, ok := strings.CutPrefix(q.name, "refs/")
		if !ok {
			return Verb{}, nil, "", fmt.Errorf("%w: %q is not a ref's full name", errValue, clip(q.name))
		}
		v, err := Rev().Value(rest)
		if err != nil {
			return Verb{}, nil, "", err
		}
		return ls("ls-remote-ref", []string{"--exit-code"}, Joined("refs/", Rev())), []Value{v}, q.name, nil
	}
	return Verb{}, nil, "", fmt.Errorf("%w: the zero RefQuery asks for nothing", errValue)
}

// login runs v, a Login verb, at root as Run runs a caller's, with an empty hooks folder made for
// this run alone, readable by this account alone, and removed after it.
func (g *Git) login(ctx context.Context, root string, v Verb, vals ...Value) ([]byte, error) {
	return g.emptyHooks(Input{}, func(in Input) ([]byte, error) { return g.Run(ctx, root, v, in, vals...) })
}

// remoteTransports is the transports RemoteRefs reaches a remote by.
func remoteTransports() []string { return []string{"https", "ssh", "file"} }

// lsRemote is a Login, Long ls-remote of name, with opts, then --end-of-options, a remote's name and
// tail. It updates no ref, and neither it nor upload-pack fires a hook event: it is noHook.
func lsRemote(name string, opts []string, tail ...Arg) Verb {
	args := slices.Concat(words("ls-remote"), words(opts...), words("--end-of-options"), []Arg{Slot(remoteName())}, tail)
	return Verb{Name: name, Args: args, Max: maxListing, Writes: true, Transports: remoteTransports(), Login: true, Long: true, noHook: true}
}

func verbRemoteRefs() Verb { return lsRemote("ls-remote-all", nil) }

// parseRemoteRefs reads ls-remote's lines: an object name, a tab and a ref's name, or, under
// --symref, ref: and the name it points at, a tab and the symbolic ref's name, which sets that
// ref's Symref. A symbolic ref with no object line is answered with no OID. Every name is UTF-8,
// with no control character.
func parseRemoteRefs(out []byte) ([]RemoteRef, error) {
	if len(out) == 0 {
		return nil, nil
	}
	if out[len(out)-1] != '\n' {
		return nil, errors.New("a last line with no newline")
	}
	var refs []RemoteRef
	at := map[string]int{}
	for line := range bytes.SplitSeq(out[:len(out)-1], []byte{'\n'}) {
		left, name, ok := strings.Cut(string(line), "\t")
		if !ok || !refShown(name) {
			return nil, fmt.Errorf("a line that names no ref: %q", clip(string(line)))
		}
		i, seen := at[name]
		if !seen {
			i, at[name] = len(refs), len(refs)
			refs = append(refs, RemoteRef{Name: name})
		}
		if target, ok := strings.CutPrefix(left, "ref: "); ok {
			if !refShown(target) || refs[i].Symref != "" {
				return nil, fmt.Errorf("a symbolic ref git does not print: %q", clip(string(line)))
			}
			refs[i].Symref = target
			continue
		}
		if checkOID(left) != nil || refs[i].OID != "" {
			return nil, fmt.Errorf("an object line git does not print: %q", clip(string(line)))
		}
		refs[i].OID = left
	}
	return refs, nil
}

// refShown is whether s is a ref's name as ls-remote prints one: 1 to 4096 bytes of UTF-8 with no
// control character.
func refShown(s string) bool {
	return s != "" && len(s) <= 4096 && utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}
