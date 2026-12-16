package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Use is when git runs the program, or takes the address, that a key of the configuration names.
type Use int

const (
	// UseFetch is a key a fetch, a push or a clone reads: a remote's address and its rewriting, the
	// transport's programs, credentials, proxies, certificates, headers and resolved addresses, and
	// gc.recentObjectsHook, which the auto maintenance a fetch ends in can run.
	UseFetch Use = iota + 1
	// UseCheckout is a key a checkout, a reset, a merge of files or a worktree add reads: a filter
	// or merge driver, and core.fsmonitor.
	UseCheckout
	// UseHook is a key that names a hook: core.hooksPath, and a hook.<name>.command or
	// hook.<name>.event.
	UseHook
	// UseRead is every other key whose value git runs: an editor, a pager, a diff or signature
	// program, an alias, and the rest of docs/gitrun.md's table.
	//
	// Each key has one Use, and a step runs more than its own: a checkout runs the UseCheckout and
	// the UseHook rows, and a fetch the UseFetch rows, gc's among them.
	UseRead
)

func (u Use) String() string {
	switch u {
	case UseFetch:
		return "fetch"
	case UseCheckout:
		return "checkout"
	case UseHook:
		return "hook"
	case UseRead:
		return "read"
	}
	return fmt.Sprintf("Use(%d)", int(u))
}

// Setting is one key of a repository's configuration whose value git runs or reaches: the scope
// git read it from (system, global, local or worktree; a key behind include.path is the including
// scope's), the key as git prints it, its value, and its Use. The key and the value are one line
// with their control characters and escape sequences taken out. A url, http or credential key's
// subsection has no user name or password; an extraHeader or credential key's value is always "";
// and a proxy's, a remote's url and pushurl, and a url key's value have no user name or password.
type Setting struct {
	Scope string
	Key   string
	Value string
	Use   Use
}

// programKey is one row of the key table: a key as docs/gitrun.md writes it, and its Use.
//   - section.name is that key, with no subsection;
//   - section.<x>.name has a subsection, any;
//   - section.[<x>.]name has one or none;
//   - section.<x> is any name in the section, with no subsection;
//   - section.* is every key of the section.
//
// The section and the name match in any case, as git reads them; the subsection is git's own text.
type programKey struct {
	key string
	use Use
}

// programKeys is the key table: every key of git 2.56.0's configuration whose value git runs, or
// that names where a fetch goes, through what, or as whom. It is docs/gitrun.md's table, which a
// test holds equal to it, and the hook rows are those hooksOff refuses.
func programKeys() []programKey {
	return []programKey{
		{"core.sshCommand", UseFetch},
		{"core.askPass", UseFetch},
		{"core.gitProxy", UseFetch},
		{"core.alternateRefsCommand", UseFetch},
		{"credential.*", UseFetch},
		{"remote.<name>.uploadpack", UseFetch},
		{"remote.<name>.receivepack", UseFetch},
		{"remote.<name>.vcs", UseFetch},
		{"remote.<name>.proxy", UseFetch},
		{"remote.<name>.url", UseFetch},
		{"remote.<name>.pushurl", UseFetch},
		{"protocol.[<name>.]allow", UseFetch},
		{"url.<base>.insteadOf", UseFetch},
		{"url.<base>.pushInsteadOf", UseFetch},
		{"http.[<url>.]proxy", UseFetch},
		{"http.[<url>.]extraHeader", UseFetch},
		{"http.[<url>.]cookieFile", UseFetch},
		{"http.[<url>.]sslCert", UseFetch},
		{"http.[<url>.]sslKey", UseFetch},
		{"http.[<url>.]sslCAInfo", UseFetch},
		{"http.[<url>.]sslCAPath", UseFetch},
		{"http.[<url>.]pinnedPubkey", UseFetch},
		{"http.[<url>.]proxySSLCert", UseFetch},
		{"http.[<url>.]proxySSLKey", UseFetch},
		{"http.[<url>.]proxySSLCAInfo", UseFetch},
		{"http.[<url>.]curloptResolve", UseFetch},
		{"gc.recentObjectsHook", UseFetch},
		{"filter.<driver>.clean", UseCheckout},
		{"filter.<driver>.smudge", UseCheckout},
		{"filter.<driver>.process", UseCheckout},
		{"merge.<driver>.driver", UseCheckout},
		{"core.fsmonitor", UseCheckout},
		{"core.hooksPath", UseHook},
		{"hook.[<name>.]command", UseHook},
		{"hook.[<name>.]event", UseHook},
		{"core.editor", UseRead},
		{"sequence.editor", UseRead},
		{"gpg.*", UseRead},
		{"diff.<driver>.textconv", UseRead},
		{"trailer.<key>.cmd", UseRead},
		{"trailer.<key>.command", UseRead},
		{"man.viewer", UseRead},
		{"man.<tool>.cmd", UseRead},
		{"man.<tool>.path", UseRead},
		{"help.browser", UseRead},
		{"web.browser", UseRead},
		{"browser.<tool>.cmd", UseRead},
		{"browser.<tool>.path", UseRead},
		{"init.templateDir", UseRead},
		{"uploadpack.packObjectsHook", UseRead},
		{"sendemail.*", UseRead},
		{"imap.tunnel", UseRead},
		{"core.pager", UseRead},
		{"pager.<cmd>", UseRead},
		{"diff.external", UseRead},
		{"diff.<driver>.command", UseRead},
		{"diff.tool", UseRead},
		{"difftool.<tool>.cmd", UseRead},
		{"merge.tool", UseRead},
		{"mergetool.<tool>.cmd", UseRead},
		{"interactive.diffFilter", UseRead},
		{"alias.*", UseRead},
		{"submodule.<name>.update", UseRead},
		{"guitool.<name>.cmd", UseRead},
	}
}

// diskKeys is the disk list: each key of the table whose value names a program or a path, never a
// credential, by its fixed parts as the table writes a key, with no section.* and no section.<x>.
// It is docs/gitrun.md's disk list, which a test holds equal to it. A config-programs listing with
// a row of the table off it is not put on disk (programsForm).
func diskKeys() []string {
	return []string{
		"core.sshCommand", "core.gitProxy", "core.alternateRefsCommand", "core.fsmonitor", "core.hooksPath",
		"core.editor", "core.pager", "remote.<name>.uploadpack", "remote.<name>.receivepack", "remote.<name>.vcs",
		"remote.<name>.proxy", "remote.<name>.url", "remote.<name>.pushurl", "url.<base>.insteadOf",
		"url.<base>.pushInsteadOf", "http.[<url>.]proxy", "http.[<url>.]sslCert", "http.[<url>.]sslKey",
		"http.[<url>.]sslCAInfo", "http.[<url>.]sslCAPath", "http.[<url>.]pinnedPubkey", "http.[<url>.]proxySSLCert",
		"http.[<url>.]proxySSLKey", "http.[<url>.]proxySSLCAInfo", "gc.recentObjectsHook", "filter.<driver>.clean",
		"filter.<driver>.smudge", "filter.<driver>.process", "merge.<driver>.driver", "hook.[<name>.]command",
		"sequence.editor", "gpg.[<format>.]program", "diff.<driver>.textconv", "trailer.<key>.cmd",
		"trailer.<key>.command", "man.viewer", "man.<tool>.cmd", "man.<tool>.path", "help.browser", "web.browser",
		"browser.<tool>.cmd", "browser.<tool>.path", "init.templateDir", "uploadpack.packObjectsHook",
		"sendemail.[<identity>.]sendmailCmd", "sendemail.[<identity>.]smtpServer", "imap.tunnel", "diff.external",
		"diff.<driver>.command", "difftool.<tool>.cmd", "mergetool.<tool>.cmd", "interactive.diffFilter",
		"guitool.<name>.cmd",
	}
}

// onDiskList is whether key, as git prints it, is one the disk list names.
func onDiskList(key string) bool {
	return slices.ContainsFunc(diskKeys(), func(k string) bool { return programKey{key: k}.matches(key) })
}

// matches is whether key, as git prints it, is one the row names.
func (p programKey) matches(key string) bool {
	section, rest, _ := strings.Cut(p.key, ".")
	ksection, krest, ok := strings.Cut(key, ".")
	if !ok || !strings.EqualFold(section, ksection) {
		return false
	}
	name := krest
	_, last, hasSub := strings.CutLast(krest, ".")
	if hasSub {
		name = last
	}
	if rest == "*" {
		return true
	}
	if after, ok := strings.CutPrefix(rest, "["); ok {
		return strings.EqualFold(after[strings.Index(after, "]")+1:], name)
	}
	if !strings.HasPrefix(rest, "<") {
		return !hasSub && strings.EqualFold(rest, name)
	}
	if _, after, ok := strings.Cut(rest, ">."); ok {
		return hasSub && strings.EqualFold(after, name)
	}
	return !hasSub
}

// programUse is the row of the key table that names key, as git prints it, and whether one does.
func programUse(key string) (programKey, bool) {
	i := slices.IndexFunc(programKeys(), func(p programKey) bool { return p.matches(key) })
	if i < 0 {
		return programKey{}, false
	}
	return programKeys()[i], true
}

// Programs answers each key of the repository's configuration at root, and of the account's under
// WithHome, whose value git runs or that names where a fetch goes, by the scope git read it from
// and its Use: docs/gitrun.md's table, and no other key, so no value of another reaches the
// caller. It runs gitrun's own config --list --show-scope -z, word for word, and reads git's own
// reading, include.path and includeIf followed; a key behind include.path is the including
// scope's, as git says. The run's command scope is gitrun's own pins, not the repository's, and is
// left out. On a git before 2.38 it is a *NotReady, TooOld, and only git version runs. A
// configuration that prints past 4 MiB is a *Failed matching ErrPastCap, never a short list. A
// read with no row of the local scope, where init and clone write core.repositoryformatversion,
// read no repository's configuration: git found none at root, or a bare one (Programs reads none
// as Bare), or one another user owns, whose local file git does not read. It is a *NotReady,
// NoRepository, never an empty list.
//
// The answer is the configuration as it was read; a later run reads it again, and what was
// written between the two is not held.
func (g *Git) Programs(ctx context.Context, root string) ([]Setting, error) {
	s, err := g.open(ctx, root, false)
	if err != nil {
		return nil, err
	}
	v, err := g.version(ctx, s.path, s.dir)
	if err != nil {
		return nil, err
	}
	if bandOf(v) == bandOld {
		return nil, &NotReady{Reason: TooOld, Found: v.text}
	}
	out, err := s.run(ctx, verbPrograms(), Input{})
	if err != nil {
		return nil, answer("git config could not be read", err)
	}
	set, local, err := parsePrograms(out)
	if err != nil {
		return nil, &Failed{What: "git config printed what it does not print", Err: err}
	}
	if !local {
		return nil, &NotReady{Reason: NoRepository}
	}
	return set, nil
}

// verbPrograms lists every key of the configuration with the scope git read it from,
// NUL-separated (-z), so a value holds no line that reads as another key. It is one of the config
// verbs that run without Writes (closed).
func verbPrograms() Verb {
	return Verb{Name: "config-programs", Args: words("config", "--list", "--show-scope", "-z"), Max: maxListing, keep: true, disk: true, form: programsForm}
}

// scopes is the scopes git's --show-scope prints for a key it read; command is gitrun's own pins.
func scopes() []string { return []string{"system", "global", "local", "worktree", "command"} }

// parsePrograms reads what config --list --show-scope -z prints: for each key, its scope ended by
// NUL, then "key\nvalue", or the key alone for one with no value, ended by NUL. It answers each
// key of the key table outside the command scope, in git's order, and whether any row was of the
// local scope. Output git does not print, a scope it does not print, or a key of the table whose
// key or value is not UTF-8, is an error. What told takes out is taken from git's own text and
// again once it is cleaned, so an escape sequence can neither hide a password from it nor make one.
func parsePrograms(out []byte) ([]Setting, bool, error) {
	var set []Setting
	local := false
	for len(out) > 0 {
		scope, rest, ok := bytes.Cut(out, []byte{0})
		if !ok {
			return nil, false, errors.New("a scope is not ended by NUL")
		}
		entry, rest, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			return nil, false, errors.New("an entry is not ended by NUL")
		}
		out = rest
		if !slices.Contains(scopes(), string(scope)) {
			return nil, false, fmt.Errorf("a scope git does not print: %q", clip(string(scope)))
		}
		local = local || string(scope) == "local"
		key, value, _ := bytes.Cut(entry, []byte{'\n'})
		if len(key) == 0 {
			return nil, false, errors.New("an entry with no key")
		}
		row, ok := programUse(string(key))
		if !ok || string(scope) == "command" {
			continue
		}
		if !utf8.Valid(key) || !utf8.Valid(value) {
			return nil, false, fmt.Errorf("the key or the value of %q is not UTF-8", clip(string(key)))
		}
		set = append(set, Setting{
			Scope: string(scope),
			Key:   toldKey(clean(toldKey(string(key)))),
			Value: told(row, clean(told(row, string(value)))),
			Use:   row.use,
		})
	}
	return set, local, nil
}

// programsForm is what a config-programs run that a Git made with KeepIn keeps is put on disk as:
// the rows its readers decide by, and no value of any other key. Each row of the key table outside
// the command scope, its key and value as Programs answers them (toldKey, told); each
// core.ignoreCase, its value true or false as ignoresCase reads it; and, where git listed a row of
// the local scope and none of these is one, the local scope's core.repositoryformatversion with no
// value, so the form reads as a repository's. A listing with a row of the table off the disk list
// (diskKeys), or whose key as Programs answers it still holds an @, a local or worktree include key
// (includeKey) or a fetch.bundleURI, whose readers refuse by the key, a listing parsePrograms
// refuses, and one whose form does not read as it does, is not put on disk (false): the next
// process runs it again.
func programsForm(out []byte) ([]byte, bool) {
	set, local, err := parsePrograms(out)
	if err != nil || includeKey(out) != "" {
		return nil, false
	}
	var b []byte
	listed := false
	add := func(scope, entry string) {
		b = append(append(append(append(b, scope...), 0), entry...), 0)
		listed = listed || scope == "local"
	}
	for rest := out; len(rest) > 0; {
		scope, after, _ := bytes.Cut(rest, []byte{0})
		entry, after, _ := bytes.Cut(after, []byte{0})
		rest = after
		key, value, valued := bytes.Cut(entry, []byte{'\n'})
		row, ok := programUse(string(key))
		switch {
		case strings.EqualFold(string(key), "fetch.bundleURI"):
			return nil, false
		case strings.EqualFold(string(key), "core.ignoreCase"):
			add(string(scope), "core.ignorecase\n"+strconv.FormatBool(ignoreValue(value, valued)))
		case ok && string(scope) != "command":
			k := toldKey(clean(toldKey(string(key))))
			if !onDiskList(string(key)) || strings.Contains(k, "@") {
				return nil, false
			}
			add(string(scope), k+"\n"+told(row, clean(told(row, string(value)))))
		}
	}
	if local && !listed {
		add("local", "core.repositoryformatversion")
	}
	got, gotLocal, err := parsePrograms(b)
	if err != nil || gotLocal != local || !slices.Equal(got, set) || ignoresCase(b) != ignoresCase(out) {
		return nil, false
	}
	return b, true
}

// toldKey is a key as Programs answers it: a url, http or credential key's subsection, an address,
// with no user name or password.
func toldKey(key string) string {
	section, rest, _ := strings.Cut(key, ".")
	sub, name, ok := strings.CutLast(rest, ".")
	if !ok || !slices.ContainsFunc([]string{"url", "http", "credential"}, func(s string) bool { return strings.EqualFold(s, section) }) {
		return key
	}
	return section + "." + noUserinfo(sub) + "." + name
}

// told is the value of a key of row as Programs answers it: none for a header or a credential
// key, either of which can carry a token or a password, and an address with no user name or
// password for a proxy, a remote's url or pushurl, and a url key; any other as it is.
func told(row programKey, value string) string {
	switch row.key {
	case "http.[<url>.]extraHeader", "credential.*":
		return ""
	case "http.[<url>.]proxy", "remote.<name>.proxy", "remote.<name>.url", "remote.<name>.pushurl",
		"url.<base>.insteadOf", "url.<base>.pushInsteadOf":
		return noUserinfo(value)
	}
	return value
}

// noUserinfo is an address, [scheme://][user[:password]@]host[:port][/path] or user@host:path,
// with the user and the password taken out: everything of the authority to its last @.
func noUserinfo(addr string) string {
	scheme, rest, ok := strings.Cut(addr, "://")
	if !ok {
		scheme, rest = "", addr
	}
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	at := strings.LastIndexByte(rest[:end], '@')
	if at < 0 {
		return addr
	}
	if ok {
		return scheme + "://" + rest[at+1:]
	}
	return rest[at+1:]
}
