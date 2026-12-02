package gitrun

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

// Scope is one of the scopes git reads its configuration from, as config --show-scope names it.
// The zero Scope is none.
type Scope int

// The scopes, in the order git reads them. gitrun starts git with GIT_CONFIG_NOSYSTEM=1, so
// HooksPaths, which reads every scope as git does, reads no system file, and ScopeHookKeys and
// ScopeValues of ScopeSystem, which name the file, read it; without WithHome the global scope is an
// empty file. The command scope is the -c pairs of the run, gitrun's own pins and a verb's, which
// no file holds: HooksPaths answers it, and ScopeHookKeys and ScopeValues refuse it. Without
// extensions.worktreeConfig, git reads the worktree scope as the local one.
const (
	ScopeSystem Scope = iota + 1
	ScopeGlobal
	ScopeLocal
	ScopeWorktree
	ScopeCommand
)

// String is the scope's name as git prints it.
func (s Scope) String() string {
	if s >= ScopeSystem && s <= ScopeCommand {
		return scopes()[s-1]
	}
	return "Scope(" + strconv.Itoa(int(s)) + ")"
}

// flag is the option that has config read the scope's file alone, or "" for a scope no file holds.
func (s Scope) flag() string {
	if s >= ScopeSystem && s <= ScopeWorktree {
		return "--" + s.String()
	}
	return ""
}

// fileScopes is each scope a file holds, the scopes ScopeHookKeys and ScopeValues read.
func fileScopes() []Scope { return []Scope{ScopeSystem, ScopeGlobal, ScopeLocal, ScopeWorktree} }

// Scoped is one value of a key, and the scope git read it from.
type Scoped struct {
	Scope Scope
	Value string
}

// ScopeKey is a key ScopeValues reads, one of a closed list. The zero ScopeKey is none.
type ScopeKey int

// The keys ScopeValues reads: core.hooksPath, as stored, and extensions.worktreeConfig, as git
// reads a boolean, "true" or "false".
const (
	HooksPathKey ScopeKey = iota + 1
	WorktreeConfigKey
)

// words is the key's words on config's line, the type it is read as first, or nil for no key of the
// list.
func (k ScopeKey) words() []string {
	switch k {
	case HooksPathKey:
		return []string{"--get-all", "core.hooksPath"}
	case WorktreeConfigKey:
		return []string{"--type=bool", "--get-all", "extensions.worktreeConfig"}
	}
	return nil
}

// scopeKeys is each ScopeKey.
func scopeKeys() []ScopeKey { return []ScopeKey{HooksPathKey, WorktreeConfigKey} }

// verbHooksPaths reads every core.hooksPath of every scope, each NUL-ended after its scope's name,
// includes followed, as git reads the key when it finds a hook. It is one of the config verbs that
// run without Writes (closed).
func verbHooksPaths() Verb {
	return Verb{Name: "config-hooks-paths", Args: words("config", "-z", "--show-scope", "--get-all", "core.hooksPath"), Max: maxStdout}
}

// verbScopeHookKeys names every hook, include and includeIf key of one scope's file, NUL-ended,
// with no include followed (--no-includes): an include key is answered, and what its file sets is
// not. It is one of the config verbs that run without Writes (closed).
func verbScopeHookKeys(s Scope) Verb {
	return Verb{
		Name: "config-scope-hook-keys",
		Args: words("config", s.flag(), "-z", "--no-includes", "--name-only", "--get-regexp", `^(hook|include|includeif)\.`),
		Max:  maxStdout,
	}
}

// verbScopeValues reads every value of one key of the list in one scope's file, NUL-ended. It is one
// of the config verbs that run without Writes (closed).
func verbScopeValues(s Scope, k ScopeKey) Verb {
	return Verb{Name: "config-scope-values", Args: words(append([]string{"config", s.flag(), "-z"}, k.words()...)...), Max: maxStdout}
}

// scopeVerbs is the Args of each scope read for a file's scope, for closed.
func scopeVerbs() [][]Arg {
	var out [][]Arg
	for _, s := range fileScopes() {
		out = append(out, verbScopeHookKeys(s).Args)
		for _, k := range scopeKeys() {
			out = append(out, verbScopeValues(s, k).Args)
		}
	}
	return out
}

// HooksPaths answers every core.hooksPath of the repository's configuration, each with its scope, in
// the order git reads them: the last is the one git runs hooks from. Includes are followed, as git
// follows them when it finds a hook, and the command scope is answered too. The system file is not
// read (Scope): ScopeValues of ScopeSystem reads its key. A value is answered as stored. None set
// is an empty list.
func (g *Git) HooksPaths(ctx context.Context, root string) ([]Scoped, error) {
	s, err := g.open(ctx, root, false)
	if err != nil {
		return nil, err
	}
	out, err := s.run(ctx, verbHooksPaths(), Input{})
	if silent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, answer("git config could not be read", err)
	}
	set, err := parseScoped(out)
	if err != nil {
		return nil, &Failed{What: "git config printed what it does not print", Err: err}
	}
	return set, nil
}

// ScopeHookKeys answers the name of every hook.*, include.* and includeIf.* key of the scope's file
// alone, in the file's order, a key set twice named twice, git's lower case for its section and
// its name. No include is followed: an include key is answered, and the keys of the file it names
// are not, so a file that holds one cannot be read whole here, and a caller that needs it whole
// refuses it. A scope no file holds, ScopeCommand or none, is ErrValue and starts nothing. None
// set is an empty list.
func (g *Git) ScopeHookKeys(ctx context.Context, root string, scope Scope) ([]string, error) {
	if scope.flag() == "" {
		return nil, fmt.Errorf("%w: %v is no scope a file holds", errValue, scope)
	}
	out, err := g.scopeRead(ctx, root, verbScopeHookKeys(scope))
	if out == nil || err != nil {
		return nil, err
	}
	return scopeParsed(parseHookKeys(out))
}

// ScopeValues answers every value of key in the scope's file alone, in the file's order, includes
// followed only as git follows them for one file: not at all. core.hooksPath's are answered as
// stored, and extensions.worktreeConfig's as "true" or "false". A scope no file holds, ScopeCommand
// or none, or a key off the list, is ErrValue and starts nothing. None set is an empty list.
func (g *Git) ScopeValues(ctx context.Context, root string, scope Scope, key ScopeKey) ([]string, error) {
	if scope.flag() == "" {
		return nil, fmt.Errorf("%w: %v is no scope a file holds", errValue, scope)
	}
	if key.words() == nil {
		return nil, fmt.Errorf("%w: ScopeKey(%d) is no key ScopeValues reads", errValue, key)
	}
	out, err := g.scopeRead(ctx, root, verbScopeValues(scope, key))
	if out == nil || err != nil {
		return nil, err
	}
	return scopeParsed(parseScopeValues(out, key == WorktreeConfigKey))
}

// scopeRead runs v, a scope read, and answers what it printed, or nil when no key matched.
func (g *Git) scopeRead(ctx context.Context, root string, v Verb) ([]byte, error) {
	s, err := g.open(ctx, root, false)
	if err != nil {
		return nil, err
	}
	out, err := s.run(ctx, v, Input{})
	if silent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, answer("git config could not be read", err)
	}
	return out, nil
}

// scopeParsed is a scope read's answer: what its parser read, or a *Failed for output git does not
// print.
func scopeParsed(set []string, err error) ([]string, error) {
	if err != nil {
		return nil, &Failed{What: "git config printed what it does not print", Err: err}
	}
	return set, nil
}

// parseScoped reads what config -z --show-scope --get-all prints: for each value, its scope's name
// ended by NUL, then the value ended by NUL. A scope git does not print is an error.
func parseScoped(out []byte) ([]Scoped, error) {
	recs, err := records(out)
	if err != nil {
		return nil, err
	}
	if len(recs)%2 != 0 {
		return nil, errors.New("a scope with no value")
	}
	set := make([]Scoped, 0, len(recs)/2)
	for i := 0; i < len(recs); i += 2 {
		scope := Scope(0)
		for j, name := range scopes() {
			if string(recs[i]) == name {
				scope = Scope(j + 1)
			}
		}
		if scope == 0 {
			return nil, fmt.Errorf("%q is no scope", clip(string(recs[i])))
		}
		set = append(set, Scoped{Scope: scope, Value: string(recs[i+1])})
	}
	return set, nil
}

// parseScopeValues reads what config -z --get-all prints: each value ended by NUL; read as a
// boolean, each is "true" or "false".
func parseScopeValues(out []byte, boolean bool) ([]string, error) {
	recs, err := records(out)
	if err != nil {
		return nil, err
	}
	values := make([]string, 0, len(recs))
	for _, r := range recs {
		if boolean && string(r) != "true" && string(r) != "false" {
			return nil, fmt.Errorf("%q is no boolean", clip(string(r)))
		}
		values = append(values, string(r))
	}
	return values, nil
}
