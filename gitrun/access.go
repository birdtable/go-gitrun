package gitrun

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"
)

// Access is what a remote run is given of its caller's own logins: Transport's for RemoteRefsOf, and
// Input's for a caller's Verb. Its zero value gives nothing, and leaves the run's argv and
// environment as they are without it.
//
// Only the git that talks to the remote is given it: no read gitrun starts before the run has any of
// it. That git's own home stays an empty folder: RemoteRefsOf makes one, and a caller's Verb is
// handed one as Input.Home, which Run looks into before anything starts. Ran.Argv and Ran.Env show
// an Access as it is given: it holds paths, and never a login.
type Access struct {
	// AgentSocket is the ssh agent's socket, handed to the run as SSH_AUTH_SOCK, for a run whose
	// Transports are ssh alone: beside any other the run is refused, so no https run is handed an
	// agent, and a caller that uses both makes two runs. It is handed on as it is and not looked
	// for, as an ssh on Windows may take a named pipe; one that holds a NUL or other control
	// character is refused, and so is an Input.Env that names SSH_AUTH_SOCK beside it.
	//
	// gitrun's own ssh line then says ForwardAgent=no, over a ForwardAgent of ~/.ssh/config that
	// would lend the agent to the remote's host. A caller's own core.sshCommand is run as it is
	// written, with the socket in its environment, and has to hold that option itself.
	//
	// ssh takes ~ from the account and never from HOME, so it reads the account's ~/.ssh, whose
	// config can start programs (ProxyCommand) and name another agent (IdentityAgent): a caller that
	// takes addresses from others gives its own line, with -F and its own known_hosts. So does one
	// whose Verb runs in a repository others can write: a url.<base>.insteadOf of its configuration
	// can send the run to another ssh host, where the agent then signs in.
	AgentSocket string
	// Helper is the one credential helper of a run whose Transports are https alone, as over http the
	// login would go in the clear: beside any other the run is refused. Every helper a configuration
	// names is dropped before it, and a credential.helper of the caller's own beside it is refused.
	//
	// git asks it for a login to the address it reaches: in a repository others can write, a
	// url.<base>.insteadOf can name another host, and an http.sslVerify=false or a proxy of its own
	// can put the login in other hands, so such a repository takes no Helper. The helper starts in its
	// Home, or not at all, so a git it starts reads nothing of that repository.
	Helper *Helper
}

// agentEnv is the variable ssh finds its agent by.
const agentEnv = "SSH_AUTH_SOCK"

// refusal is why a run over transports, with the -c pairs of args, takes no a, or "" when it does.
func (a Access) refusal(transports []string, args []Arg) string {
	other := func(than string) bool {
		return len(transports) == 0 || slices.ContainsFunc(transports, func(s string) bool { return s != than })
	}
	switch {
	case a.AgentSocket != "" && other("ssh"):
		return "an AgentSocket for a run whose transports are not ssh alone"
	case strings.ContainsFunc(a.AgentSocket, unicode.IsControl):
		return "an AgentSocket that holds a NUL or other control character"
	case a.Helper == nil:
		return ""
	case !slices.Contains(transports, "https"):
		return "a Helper for a run whose transports are not https alone"
	case slices.ContainsFunc(args, func(arg Arg) bool {
		key, ok := configKey(arg)
		return ok && key == "credential.helper"
	}):
		return "a Helper beside a credential.helper of the caller's own"
	}
	return a.Helper.refusal()
}

// resets is the -c pairs that follow transportResets for a: gitrun's own ssh line for a run with an
// agent, which a caller's own core.sshCommand, after it, stands over; and a's Helper, after the
// empty credential.helper that drops every one git read before it, for all urls or for one.
func (a Access) resets() []string {
	var out []string
	if a.AgentSocket != "" {
		out = append(out, "-c", "core.sshCommand=ssh -o ForwardAgent=no")
	}
	if a.Helper != nil {
		out = append(out, "-c", "credential.helper="+a.Helper.line())
	}
	return out
}

// env is what a adds to the environment of the run it is given to.
func (a Access) env() []string {
	if a.AgentSocket == "" {
		return nil
	}
	return []string{agentEnv + "=" + a.AgentSocket}
}

// fitsAccess is why v takes no in.Access, or "" when it does.
func fitsAccess(v Verb, in Input) string {
	switch {
	case in.Access == (Access{}):
		return ""
	case v.Login:
		return "an Access for a Login verb, which logs in as the account"
	case in.Home == (Value{}):
		return "an Access with no Input.Home, the empty folder that is git's home"
	case in.Access.AgentSocket != "" && slices.ContainsFunc(in.Env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return strings.EqualFold(name, agentEnv)
	}):
		return "an Access beside an Env that names " + agentEnv
	}
	i, _ := configPairs(v.Args, len(v.Transports) > 0)
	return in.Access.refusal(v.Transports, v.Args[:i])
}

// homeEmpty is nil when in has no Access, or its Home is a folder that holds nothing.
func homeEmpty(v Verb, in Input) error {
	if in.Access == (Access{}) {
		return nil
	}
	refuse := func(err error) error {
		return fmt.Errorf("%w: %q: an Access takes an Input.Home that is an empty folder: %w", errSlots, v.Name, err)
	}
	// A named pipe's open waits for a writer, so only a folder is opened.
	st, err := os.Stat(in.Home.text)
	if err != nil {
		return refuse(err)
	}
	if !st.IsDir() {
		return refuse(errors.New("it is no folder"))
	}
	d, err := os.Open(in.Home.text)
	if err != nil {
		return refuse(err)
	}
	names, err := d.Readdirnames(1)
	if cerr := d.Close(); cerr != nil {
		return refuse(cerr)
	}
	switch {
	case errors.Is(err, io.EOF):
		return nil
	case err != nil:
		return refuse(err)
	}
	return refuse(fmt.Errorf("it holds %q", clip(names[0])))
}
