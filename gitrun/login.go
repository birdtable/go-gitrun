package gitrun

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
)

// loginShown is what the observer's Ran.Argv shows for the value of a Login verb's helper pair,
// which can hold a password.
const loginShown = "<from the account>"

// homeHelpers is each credential.helper and credential.<url>.helper key of the account's own
// configuration, its includes not followed, with its value, in git's order, for a Login verb run in
// dir: none when it sets none. An entry git prints with no value, or a key holding an =, which a -c
// pair would cut at, is a *Failed, and nothing is passed.
func (g *Git) homeHelpers(ctx context.Context, path, dir string, v Verb) ([][2]string, error) {
	read := verbHelpers()
	read.Bare = v.Bare
	rest, err := fill(read, nil)
	if err != nil {
		return nil, err
	}
	out, err := g.start(ctx, path, dir, read, Input{}, argv(read, Input{}, rest, false))
	if _, err := configKeys(out, err); err != nil || len(out) == 0 {
		return nil, err
	}
	odd := func(why string) error {
		return &Failed{What: "the account's credential helpers could not be read", Err: errors.New(why)}
	}
	var pairs [][2]string
	for e := range bytes.SplitSeq(out[:len(out)-1], []byte{0}) {
		key, val, ok := strings.Cut(string(e), "\n")
		switch {
		case !ok:
			return nil, odd("a key with no value")
		case strings.Contains(key, "="):
			return nil, odd("a key that holds an =")
		}
		pairs = append(pairs, [2]string{key, val})
	}
	return pairs, nil
}

// verbHelpers reads the account's credential.helper and credential.<url>.helper keys, its global
// scope alone and its includes not followed, NUL-separated (-z). It is off ownConfig, as
// verbBranch is, and is started as it is.
func verbHelpers() Verb {
	return Verb{Name: "config-helpers", Args: words("config", "--global", "-z", "--get-regexp", `^credential\.(.+\.)?helper$`), Max: maxStdout, keep: true}
}

// loginPairs is in's helper pairs as -c arguments, and as the observer shows them: each key with
// no user or password, as Programs answers it, and loginShown for its value.
func loginPairs(in Input) (args, shown []string) {
	for _, p := range in.login {
		args = append(args, "-c", p[0]+"="+p[1])
		shown = append(shown, "-c", toldKey(p[0])+"="+loginShown)
	}
	return args, shown
}

// shownArgs is args as the observer sees them: a Login verb's helper pairs, which follow the
// resets, as loginPairs shows them.
func shownArgs(v Verb, in Input, args []string) []string {
	if !v.Login || len(in.login) == 0 {
		return args
	}
	_, shown := loginPairs(in)
	n := len(transportResets())
	return slices.Concat(args[:n], shown, args[n+len(shown):])
}
