package gitrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-testkit/fake"
)

// agentLine is gitrun's own ssh line for a run with an AgentSocket.
const agentLine = "core.sshCommand=ssh -o ForwardAgent=no"

// sshURL is an address reached by ssh, whose host no test connects to.
const sshURL = "ssh://git@h.example/r.git"

// sshStub is a program named ssh that adds a line to mark each time it runs, the SSH_AUTH_SOCK it
// was handed, or unset, a bar and its arguments, and fails.
func sshStub(t *testing.T) (prog, mark string) {
	t.Helper()
	dir := t.TempDir()
	prog, mark = filepath.Join(dir, "ssh"), filepath.Join(dir, "mark")
	body := "#!/bin/sh\nprintf '%s|%s\\n' \"${SSH_AUTH_SOCK-unset}\" \"$*\" >> '" + slash(mark) + "'\nexec </dev/null\nexit 1\n"
	writeFile(t, prog, body, 0o700)
	return prog, mark
}

// sshFetch is a caller's fetch of sshURL's HEAD over transports, with pairs as its -c pairs.
func sshFetch(transports []string, pairs ...string) Verb {
	var args []Arg
	for _, p := range pairs {
		args = append(args, Word("-c"), Word(p))
	}
	args = append(args, words("fetch", sshURL, "HEAD")...)
	return Verb{Name: "fetch", Args: args, Max: maxStdout, Writes: true, Transports: transports}
}

// emptyHome is an Input of an empty hooks folder and an empty home, with a.
func emptyHome(t *testing.T, a Access) Input {
	t.Helper()
	return Input{Hooks: value(t, Path(), t.TempDir()), Home: value(t, Path(), t.TempDir()), Access: a}
}

// agents is the entries of env that name SSH_AUTH_SOCK, in any case.
func agents(env []string) []string {
	var out []string
	for _, kv := range env {
		if strings.EqualFold(envKey(kv), agentEnv) {
			out = append(out, kv)
		}
	}
	return out
}

// TestAnAgentSocketReachesTheCallersSSHAlone: a real git's RemoteRefsOf and a caller's fetch, over
// ssh, with a caller's core.sshCommand that names a planted program, a bare one and one of a named
// ssh with -F none, no prompt and one known_hosts:
//   - with an AgentSocket the program is handed it as SSH_AUTH_SOCK, and with none it finds no such
//     variable;
//   - its arguments start with the caller's own, in order, and nothing of gitrun's ssh line is among
//     them;
//   - of the runs the observer saw, the one that talks to the remote has the socket, and the
//     configuration read before the fetch has none.
//
// What it costs when this fails: gragas cannot fetch an ssh address with the agent alone; or the
// agent's socket is handed to a git that asks no remote, or to an ssh its caller gave none.
func TestAnAgentSocketReachesTheCallersSSHAlone(t *testing.T) {
	t.Parallel()
	path := gittest.GitPath(t)
	sock := filepath.Join(t.TempDir(), "agent.sock")
	known := slash(filepath.Join(t.TempDir(), "known_hosts"))
	repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
	for name, opts := range map[string]string{
		"a bare line":         "",
		"a line of its own":   "-F none -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=" + known,
		"a line that forbids": "-o ForwardAgent=no -F none",
	} {
		for _, a := range []Access{{AgentSocket: sock}, {}} {
			want, env := "unset", []string(nil)
			if a.AgentSocket != "" {
				want, env = sock, []string{agentEnv + "=" + sock}
			}
			for _, by := range []string{"RemoteRefsOf", "fetch"} {
				t.Run(fmt.Sprintf("%s, %s, socket %t", by, name, a.AgentSocket != ""), func(t *testing.T) {
					t.Parallel()
					prog, mark := sshStub(t)
					line := strings.TrimSpace("core.sshCommand='" + slash(prog) + "' " + opts)
					r := &runs{}
					g := newGit(t, path, r)
					var err error
					if by == "fetch" {
						_, err = g.Run(t.Context(), repo, sshFetch([]string{"ssh"}, line), emptyHome(t, a))
					} else {
						_, err = g.RemoteRefsOf(t.Context(), sshURL, Transport{Transports: []string{"ssh"}, Config: []string{line}, Access: a}, AllRefs())
					}
					if _, ok := errors.AsType[*Exited](err); !ok {
						t.Errorf("a run whose ssh fails: %v, want git's exit", err)
					}
					b, rerr := os.ReadFile(mark)
					got, args, _ := strings.Cut(strings.TrimSpace(string(b)), "|")
					if rerr != nil || got != want {
						t.Errorf("the planted ssh saw %q, %v, want the socket %q", b, rerr, want)
					}
					if !strings.HasPrefix(args, opts) || !strings.Contains(args, "git@h.example") || strings.Count(args, "ForwardAgent") != strings.Count(opts, "ForwardAgent") {
						t.Errorf("the planted ssh was run with %q, want the caller's %q first, the host, and no ForwardAgent of gitrun's", args, opts)
					}
					seen := r.list()
					last := len(seen) - 1
					if last < 0 || by == "fetch" && last < 1 {
						t.Fatalf("the observer saw %q, want the run, and a read before a fetch", r.verbs())
					}
					for i, x := range seen {
						if got := agents(x.Env); i < last && len(got) != 0 || i == last && !slices.Equal(got, env) {
							t.Errorf("run %d of %d, %s, had %q in its environment", i+1, len(seen), x.Verb, got)
						}
					}
				})
			}
		}
	}
}

// TestAnAgentSocketPutsForwardAgentOffInGitrunsOwnLine: from a stand-in that prints its arguments,
// and for RemoteRefsOf from what the observer saw of it:
//   - with an AgentSocket, gitrun's resets are followed by an ssh line that holds ForwardAgent=no, and
//     a caller's own core.sshCommand comes after it, as it was written;
//   - with the zero Access both are what they are today: the three resets, then the caller's pairs,
//     and no SSH_AUTH_SOCK;
//   - the two runs' environments differ in SSH_AUTH_SOCK alone, whose value is the one given, a
//     named pipe's among them, whether or not anything is there.
//
// What it costs when this fails: a ForwardAgent in the account's ~/.ssh/config lends the remote's
// host the use of the agent; or a run that asked for nothing changes.
func TestAnAgentSocketPutsForwardAgentOffInGitrunsOwnLine(t *testing.T) {
	t.Parallel()
	path := standIn(t, fake.When("* version", fake.Out(gitVersion)), unhooked(), fake.PrintArgs())
	resets := []string{"-c", "credential.helper=", "-c", "core.sshCommand=ssh", "-c", "core.askPass="}
	const own = "core.sshCommand=/opt/ssh -F none"
	dir := t.TempDir()
	for _, sock := range []string{filepath.Join(t.TempDir(), "none.sock"), `\\.\pipe\openssh-ssh-agent`} {
		for _, pairs := range [][]string{nil, {own}} {
			var tail []string
			for _, p := range pairs {
				tail = append(tail, "-c", p)
			}
			in := emptyHome(t, Access{})
			for _, by := range []string{"RemoteRefsOf", "fetch"} {
				run := func(a Access) Ran {
					t.Helper()
					r := &runs{}
					g := newGit(t, path, r)
					if by == "fetch" {
						in.Access = a
						if _, err := g.Run(t.Context(), dir, sshFetch([]string{"ssh"}, pairs...), in); err != nil {
							t.Fatalf("a fetch with %+v: %v", a, err)
						}
					} else if _, err := g.RemoteRefsOf(t.Context(), sshURL, Transport{Transports: []string{"ssh"}, Config: pairs, Access: a}, AllRefs()); err == nil {
						t.Fatal("RemoteRefsOf of a stand-in that prints its arguments: <nil>, want them refused as refs")
					}
					seen := r.list()
					if len(seen) == 0 {
						t.Fatalf("%s with %+v ran nothing", by, a)
					}
					return seen[len(seen)-1]
				}
				without, with := run(Access{}), run(Access{AgentSocket: sock})
				today := slices.Concat(resets, tail, []string{"--no-replace-objects"})
				if got := without.Argv[1:]; len(got) < len(today) || !slices.Equal(got[:len(today)], today) {
					t.Errorf("%s with no Access: argv %q, want it to start %q", by, got, today)
				}
				if got := agents(without.Env); len(got) != 0 {
					t.Errorf("%s with no Access: %q in the environment", by, got)
				}
				want := slices.Concat(resets, []string{"-c", agentLine}, without.Argv[1+len(resets):])
				if got := with.Argv[1:]; by == "fetch" && !slices.Equal(got, want) || len(got) < len(resets)+2+len(tail) || !slices.Equal(got[:len(resets)+2+len(tail)], want[:len(resets)+2+len(tail)]) {
					t.Errorf("%s with an AgentSocket: argv %q, want %q", by, got, want)
				}
				if got := agents(with.Env); !slices.Equal(got, []string{agentEnv + "=" + sock}) {
					t.Errorf("%s with the AgentSocket %q: %q in the environment", by, sock, got)
				}
				rest := slices.DeleteFunc(slices.Clone(with.Env), func(kv string) bool { return envKey(kv) == agentEnv })
				if by == "fetch" && !slices.Equal(rest, without.Env) {
					t.Errorf("a fetch's environment changes by more than the socket: %s", envDiff(rest, without.Env))
				}
			}
		}
	}
}

// TestAnAccessARunDoesNotTakeStartsNothing: an AgentSocket is refused, and no git started, with
// ErrSlots from Run and with ErrValue from RemoteRefsOf:
//   - by a run whose transports are https, or ssh and another, and by a verb with no Transports;
//   - by a Login verb;
//   - with no Input.Home, with one that holds a file, is a file, or is not there;
//   - when it holds a NUL, a newline or an escape;
//   - beside an Input.Env that names SSH_AUTH_SOCK, in any case. That entry alone is taken, as it is
//     with no Access.
//
// What it costs when this fails: an https run, or a credential helper, is handed the agent; git
// reads a configuration beside a login it was given; or a caller believes a socket in use that was
// passed over.
func TestAnAccessARunDoesNotTakeStartsNothing(t *testing.T) {
	t.Parallel()
	path, log := logged(t)
	r := &runs{}
	g := newGit(t, path, r, WithHome(t.TempDir()))
	agent := Access{AgentSocket: filepath.Join(t.TempDir(), "agent.sock")}
	ssh := []string{"ssh"}
	with := func(f func(*Input)) Input { in := emptyHome(t, agent); f(&in); return in }
	same := func(*Input) {}
	full := t.TempDir()
	writeFile(t, filepath.Join(full, ".gitconfig"), "", 0o600)
	login := sshFetch(ssh)
	login.Login = true
	for name, c := range map[string]struct {
		v  Verb
		in Input
	}{
		"https alone":        {sshFetch([]string{"https"}), with(same)},
		"https beside ssh":   {sshFetch([]string{"ssh", "https"}), with(same)},
		"file beside ssh":    {sshFetch([]string{"file", "ssh"}), with(same)},
		"no Transports":      {Verb{Name: "hash-object", Args: words("hash-object", "-w", "a"), Max: maxStdout, Writes: true}, with(same)},
		"Login":              {login, with(func(in *Input) { in.Home = Value{} })},
		"no Home":            {sshFetch(ssh), with(func(in *Input) { in.Home = Value{} })},
		"a Home with a file": {sshFetch(ssh), with(func(in *Input) { in.Home = value(t, Path(), full) })},
		"a file as its Home": {sshFetch(ssh), with(func(in *Input) { in.Home = value(t, Path(), filepath.Join(full, ".gitconfig")) })},
		"a Home not there":   {sshFetch(ssh), with(func(in *Input) { in.Home = value(t, Path(), filepath.Join(full, "none")) })},
		"a NUL":              {sshFetch(ssh), with(func(in *Input) { in.Access.AgentSocket = "/a\x00b" })},
		"a newline":          {sshFetch(ssh), with(func(in *Input) { in.Access.AgentSocket = "/a\nb" })},
		"an escape":          {sshFetch(ssh), with(func(in *Input) { in.Access.AgentSocket = "/a\x1bb" })},
		"SSH_AUTH_SOCK":      {sshFetch(ssh), with(func(in *Input) { in.Env = []string{"SSH_AUTH_SOCK=/b"} })},
		"Ssh_Auth_Sock":      {sshFetch(ssh), with(func(in *Input) { in.Env = []string{"Ssh_Auth_Sock=/b"} })},
	} {
		if _, err := g.Run(t.Context(), t.TempDir(), c.v, c.in); !errors.Is(err, ErrSlots) {
			t.Errorf("an AgentSocket and %s: %v, want ErrSlots", name, err)
		}
	}
	for name, c := range map[string]struct {
		url string
		t   Transport
	}{
		"https alone":      {"https://h.example/r.git", Transport{Transports: []string{"https"}, Access: agent}},
		"https beside ssh": {sshURL, Transport{Transports: []string{"ssh", "https"}, Access: agent}},
		"a NUL":            {sshURL, Transport{Transports: ssh, Access: Access{AgentSocket: "/a\x00b"}}},
		"a newline":        {sshURL, Transport{Transports: ssh, Access: Access{AgentSocket: "/a\nb"}}},
	} {
		if _, err := g.RemoteRefsOf(t.Context(), c.url, c.t, AllRefs()); !errors.Is(err, ErrValue) {
			t.Errorf("RemoteRefsOf with an AgentSocket and %s: %v, want ErrValue", name, err)
		}
	}
	startedNothing(t, "an Access a run does not take", log, r)

	in := with(func(in *Input) { in.Access, in.Env = Access{}, []string{"SSH_AUTH_SOCK=/b"} })
	if _, err := g.Run(t.Context(), t.TempDir(), sshFetch(ssh), in); err != nil {
		t.Errorf("SSH_AUTH_SOCK in Input.Env with no Access: %v, want it taken", err)
	}
}
