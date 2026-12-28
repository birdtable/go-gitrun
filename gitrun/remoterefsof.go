package gitrun

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Transport is a caller's own way to reach a remote by its URL, for RemoteRefsOf: the transports
// the run may take, and the -c pairs that set them up. Nothing of the account's or of a
// repository's is added to it.
type Transport struct {
	// Transports is the transports the run may take, as Verb's Transports names them (https, ssh,
	// file): at least one, each a transport's name, never ext. The URL's scheme must be one of
	// them.
	Transports []string
	// Config is the caller's -c pairs, each key=value as git's -c takes it, in order, after
	// gitrun's resets: its credential.helper, core.sshCommand with its known_hosts, the CA it
	// trusts (http.sslCAInfo), its proxy (http.proxy=, none) and redirects (http.followRedirects).
	// Each key, in any case, is one of the transport keys Verb names: core.sshCommand, ssh.variant,
	// credential.helper, http.sslVerify, http.sslCAInfo, http.proxy, http.followRedirects,
	// http.extraHeader, http.cookieFile, http.lowSpeedLimit and http.lowSpeedTime.
	Config []string
	// Access is what the run is given of the caller's own logins; its zero value gives nothing.
	Access Access
}

// RemoteRefsOf answers the refs the remote at rawURL advertises for q, by ls-remote over t, the
// caller's transport alone, as RemoteRefs answers them: the same parse, and for TagRef and Ref the
// ref named alone, matched whole. It is RemoteRefs for a remote no repository names, and logs in
// as nobody: it is never a Login verb, and needs no WithHome. It has RemoteRefs' time: 120 seconds, or
// twelve times WithDeadline's, and the end of ctx ends it at once.
//
// The run takes gitrun's resets first, as every Transports verb does (credential.helper= empty,
// core.sshCommand=ssh, core.askPass, GIT_ASKPASS and GIT_PROXY_COMMAND empty, SSH_ASKPASS the null
// device, and --upload-pack=git-upload-pack), then t.Config's pairs. It reads no other configuration: its home
// is an empty folder of its own, so no global configuration, .netrc or .git-credentials of the
// account's is read, nor the system's (GIT_CONFIG_NOSYSTEM); and it runs in an empty folder of its
// own, with GIT_CEILING_DIRECTORIES at that folder's parent, so git finds no repository and reads
// no repository's configuration. No url.<base>.insteadOf of anyone's rewrites rawURL, and no
// credential helper but t.Config's or t.Access's runs. ssh reads its own ~/.ssh/config from the account's home
// as the system's account database names it, not HOME: a caller that wants none passes a
// core.sshCommand with -F and its own known_hosts.
//
// rawURL is checked before anything runs, and is an ErrValue, starting nothing, when it is empty,
// past 4096 bytes, not UTF-8, holds a NUL or other control character, starts with -, is a remote
// helper's <transport>::<address> (ext:: among them), holds a password (user:password@; a login
// comes through the caller's helper), names a host or user starting with -, or names no scheme: a
// URL of scheme://, or an scp-like [user@]host:path, which is ssh. A one-letter host:path is
// refused too, as git on Windows reads it as a drive's path. Its scheme must be one of
// t.Transports. The observer's Ran.Argv shows t.Config's pairs as given, as it shows a caller's
// Verb's: a helper that carries a secret in its text is the caller's to keep from its log. t with
// no transport, a transport ext or no transport's name, a Config entry that is no key=value of a
// transport key or holds a NUL, or an Access t.Transports does not take, is an ErrValue too, before
// anything runs. A Transports name of file runs only on a git with the fix for a local fetch, as
// Run says.
func (g *Git) RemoteRefsOf(ctx context.Context, rawURL string, t Transport, q RefQuery) ([]RemoteRef, error) {
	u, err := remoteURL().Value(rawURL)
	if err != nil {
		return nil, err
	}
	if err := t.check(rawURL); err != nil {
		return nil, err
	}
	v, vals, want, err := q.verb(t.lsRemote)
	if err != nil {
		return nil, err
	}
	out, err := g.noRepository(func(dir string, in Input) ([]byte, error) {
		in.Access = t.Access
		return g.Run(ctx, dir, v, in, append([]Value{u}, vals...)...)
	})
	return remoteAnswer(out, err, q, want)
}

// check is nil when t is a transport RemoteRefsOf takes for rawURL, a URL remoteURL took: at
// least one transport, each a transport's name, rawURL's scheme among them, and each Config entry
// key=value of a transport key, with no NUL, and an Access its transports take.
func (t Transport) check(rawURL string) error {
	if len(t.Transports) == 0 {
		return fmt.Errorf("%w: a Transport takes at least one transport", errValue)
	}
	for _, name := range t.Transports {
		if !transportName(name) {
			return fmt.Errorf("%w: %q is not a transport gitrun lets a run take", errValue, clip(name))
		}
	}
	scheme, err := urlScheme(rawURL)
	if err != nil {
		return err
	}
	if !slices.Contains(t.Transports, scheme) {
		return fmt.Errorf("%w: %q is reached by %s, which the Transport does not take", errValue, clip(rawURL), scheme)
	}
	for _, pair := range t.Config {
		key, ok := configKey(Word(pair))
		if !ok || !slices.Contains(transportKeys(), strings.ToLower(key)) {
			name, _, _ := strings.Cut(pair, "=")
			return fmt.Errorf("%w: a Transport's Config entry %q is no key=value of a transport key", errValue, clip(name))
		}
	}
	if why := t.Access.refusal(t.Transports, words(t.Config...)); why != "" {
		return fmt.Errorf("%w: %s", errValue, why)
	}
	return nil
}

// lsRemote is t's ls-remote of name: t.Config's -c pairs, then ls-remote, opts, --end-of-options,
// the URL and tail. It is a Writes verb, as every Transports verb is, and a Long one, run with NoHome and in no
// repository (noRepo); it updates no ref, and neither it nor upload-pack fires a hook event: it is
// noHook.
func (t Transport) lsRemote(name string, opts []string, tail ...Arg) Verb {
	var pairs []Arg
	for _, p := range t.Config {
		pairs = append(pairs, Word("-c"), Word(p))
	}
	args := slices.Concat(pairs, words("ls-remote"), words(opts...), words("--end-of-options"), []Arg{Slot(remoteURL())}, tail)
	return Verb{
		Name: "url-" + name, Args: args, Max: maxListing, Writes: true, Transports: slices.Clone(t.Transports),
		NoHome: true, Long: true, noHook: true, noRepo: true,
	}
}

// noRepository runs run in an empty folder made for it alone, readable by this account alone, with
// an empty hooks folder and an empty home beside it, and removes all three after it. The folder
// that holds them is the run's GIT_CEILING_DIRECTORIES (a noRepo verb's), so git looks for a
// repository in the run's folder alone and finds none.
func (g *Git) noRepository(run func(dir string, in Input) ([]byte, error)) (_ []byte, err error) {
	root, err := g.tempDir("gitrun-url-")
	if err != nil {
		return nil, fmt.Errorf("the run's folder: %w", err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(root)) }()
	var dirs [3]Value
	for i, name := range []string{"run", "hooks", "home"} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			return nil, fmt.Errorf("the run's %s folder: %w", name, err)
		}
		if dirs[i], err = Path().Value(dir); err != nil {
			return nil, fmt.Errorf("the run's %s folder: %w", name, err)
		}
	}
	return run(dirs[0].text, Input{Hooks: dirs[1], Home: dirs[2]})
}

// remoteURL is the kind of the URL RemoteRefsOf reads, urlScheme's: gitrun's own, so a caller's
// Verb has no slot of it.
func remoteURL() Kind { return Kind{builtin: kindURL} }

// maxURL is the longest URL RemoteRefsOf takes.
const maxURL = 4096

// urlScheme is the transport git reaches s by, a URL RemoteRefsOf takes: its scheme, for one of
// scheme://, or ssh, for an scp-like [user@]host:path; or the ErrValue that says why s is none.
func urlScheme(s string) (string, error) {
	refuse := func(why string) (string, error) {
		return "", fmt.Errorf("%w: %q %s", errValue, clip(s), why)
	}
	switch {
	case s == "" || len(s) > maxURL:
		return refuse(fmt.Sprintf("is not 1 to %d bytes", maxURL))
	case !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl):
		return refuse("is not UTF-8, or holds a NUL or other control character")
	case s[0] == '-':
		return refuse("starts with -, as an option does")
	case helperForm(s):
		return refuse("names a remote helper, <transport>::<address>, which runs a program of its own")
	}
	if scheme, _, ok := strings.Cut(s, "://"); ok && transportName(scheme) {
		u, err := url.Parse(s)
		if err != nil {
			return refuse("is no URL git reads")
		}
		if _, set := u.User.Password(); set {
			return refuse("holds a password: a login comes through the Transport's credential helper")
		}
		if strings.HasPrefix(u.Hostname(), "-") || strings.HasPrefix(u.User.Username(), "-") {
			return refuse("names a host or user that starts with -, as an option does")
		}
		return scheme, nil
	}
	colon, slash := strings.IndexByte(s, ':'), strings.IndexByte(s, '/')
	if colon < 0 || slash >= 0 && slash < colon || strings.Contains(s, "://") {
		return refuse("names no scheme: a URL is scheme://..., or an ssh remote's [user@]host:path")
	}
	host, first, _ := strings.Cut(s, ":")
	first, _, _ = strings.Cut(first, "/")
	if strings.Contains(first, "@") {
		// user:password@host:path, which git would read as host user and path password@host:path.
		return refuse("holds a password: a login comes through the Transport's credential helper")
	}
	who, name, hasUser := strings.Cut(strings.TrimPrefix(host, "["), "@")
	if !hasUser {
		name, who = who, ""
	}
	switch {
	case len(host) == 1:
		return refuse("is a one-letter host:path, which git on Windows reads as a drive's path")
	case name == "" || strings.HasPrefix(name, "-") || strings.HasPrefix(who, "-"):
		return refuse("names an empty host, or a host or user that starts with -, as an option does")
	}
	return "ssh", nil
}

// helperForm is whether s is a remote helper's <transport>::<address>, as git reads one: a run of
// letters, digits and -._~+ from its start, then ::.
func helperForm(s string) bool {
	i := strings.IndexFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("-._~+", r)
	})
	return i >= 0 && strings.HasPrefix(s[i:], "::")
}

// TagsOf answers every tag of the bare repository at gitDir, the rows and order Tags gives: each by
// name, with the commit it names, a tag of a tag peeled to its commit. It runs each read as a Bare
// verb, with GIT_DIR at gitDir; every other read keeps safe.bareRepository=explicit, so no
// repository found in a folder is read as bare. It is Ready first, with gitDir's configuration read
// for a promisor remote as a Bare verb's is, and a shallow repository is a *NotReady, as for Tags.
// A gitDir that is no Path is ErrBadPath; one that is missing is an error matching fs.ErrNotExist;
// a file, or a folder git reads as no bare repository (a work tree, its .git, a folder that is no
// repository, or one another user owns) is a *NotReady, NoRepository; each before any tag is read.
func (g *Git) TagsOf(ctx context.Context, gitDir string) ([]Tag, error) {
	if err := checkPath(gitDir); err != nil {
		return nil, fmt.Errorf("the git dir: %w", err)
	}
	if fi, err := os.Stat(gitDir); err != nil {
		return nil, fmt.Errorf("the git dir: %w", err)
	} else if !fi.IsDir() {
		return nil, &NotReady{Reason: NoRepository}
	}
	path, err := g.program(ctx)
	if err != nil {
		return nil, err
	}
	s := &session{g: g, path: path, dir: gitDir, bare: true}
	switch out, err := s.run(ctx, verbIsBare(), Input{}); {
	case err == nil && string(out) == "true\n":
	case err == nil && string(out) == "false\n", isExit(err, 128):
		return nil, &NotReady{Reason: NoRepository}
	case err != nil:
		return nil, answer("git rev-parse --is-bare-repository failed", err)
	default:
		return nil, &Failed{What: "git rev-parse --is-bare-repository printed what it does not print", Err: fmt.Errorf("%q", clip(string(out)))}
	}
	if err := s.beReady(ctx); err != nil {
		return nil, err
	}
	return s.tags(ctx)
}

// isExit is whether err is git's exit with code.
func isExit(err error, code int) bool {
	ex, ok := errors.AsType[*Exited](err)
	return ok && ex.Code == code
}

// verbIsBare reads whether the repository is bare.
func verbIsBare() Verb {
	return Verb{Name: "is-bare", Args: words("rev-parse", "--is-bare-repository"), Max: maxStdout}
}
