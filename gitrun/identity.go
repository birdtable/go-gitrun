package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// parseIdentity reads what config -z --get-regexp for user.name and user.email prints: entries of
// "key\nvalue" each ended by NUL. Where a key is set more than once the last wins, as git's own
// reading does. It answers the identity, each half one line with its control characters and escape
// sequences taken out, and which half is missing ("" when neither), as NotReady's Missing names it.
// Output git does not print, a key the verb did not ask for, or a value that is not UTF-8 is an
// error.
func parseIdentity(out []byte) (id Identity, missing string, err error) {
	var name, email string
	var haveName, haveEmail bool
	for len(out) > 0 {
		end := bytes.IndexByte(out, 0)
		if end < 0 {
			return Identity{}, "", errors.New("an entry is not ended by NUL")
		}
		entry := out[:end]
		out = out[end+1:]
		key, value, ok := bytes.Cut(entry, []byte{'\n'})
		if !ok {
			// a key with no value at all ("[user] name" alone) sets nothing
			value = nil
		}
		if !utf8.Valid(value) {
			return Identity{}, "", fmt.Errorf("the value of %q is not UTF-8", clip(string(key)))
		}
		switch string(key) {
		case "user.name":
			name, haveName = clean(string(value)), ok
		case "user.email":
			email, haveEmail = clean(string(value)), ok
		default:
			return Identity{}, "", fmt.Errorf("a key that was not asked for: %q", clip(string(key)))
		}
	}
	haveName = haveName && name != ""
	haveEmail = haveEmail && email != ""
	switch {
	case !haveName && !haveEmail:
		return Identity{}, "user.name and user.email", nil
	case !haveName:
		return Identity{}, "user.name", nil
	case !haveEmail:
		return Identity{}, "user.email", nil
	}
	return Identity{Name: name, Email: email}, "", nil
}

// sequence is an escape sequence: CSI (ESC [ ... final), OSC (ESC ] ... BEL or ESC \), or ESC and
// one more character.
var sequence = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|\x1b[@-_]")

// clean is a value with its escape sequences and control characters taken out, newlines and tabs
// among them, so it is one line that draws as itself, trimmed of the spaces at either end.
func clean(v string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, sequence.ReplaceAllString(v, "")))
}

// checkWho is nil for an Identity whose halves are both set and hold no <, >, newline or NUL, which
// git would read as the end of a name or an address, or of the object's header line; an ErrValue
// naming the half otherwise.
func checkWho(who Identity) error {
	for _, half := range []struct{ name, text string }{{"name", who.Name}, {"email", who.Email}} {
		if half.text == "" {
			return fmt.Errorf("%w: the identity's %s is empty", errValue, half.name)
		}
		if strings.ContainsAny(half.text, "<>\n\x00") {
			return fmt.Errorf("%w: the identity's %s %q holds <, >, a newline or a NUL", errValue, half.name, clip(half.text))
		}
	}
	return nil
}

// as is who, checked, or for the zero Identity the one the configuration names (who), checked too:
// a *NotReady, NoIdentity, naming what is missing, or an ErrValue.
func (s *session) as(ctx context.Context, who Identity) (Identity, error) {
	if who == (Identity{}) {
		var err error
		if who, err = s.who(ctx); err != nil {
			return Identity{}, err
		}
	}
	if err := checkWho(who); err != nil {
		return Identity{}, err
	}
	return who, nil
}

// checkGiven is checkWho's answer for a who given, and nil for the zero Identity, which stands for
// the one the configuration names, checked when it is read (as).
func checkGiven(who Identity) error {
	if who == (Identity{}) {
		return nil
	}
	return checkWho(who)
}
