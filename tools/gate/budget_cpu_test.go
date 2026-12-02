package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain lets the test binary stand in for a tier's members: run with members:<what> first, and
// what's own arguments after it, it does that and exits, so cpu's tests hand hatch a command whose
// CPU and wall time they know.
func TestMain(m *testing.M) {
	if len(os.Args) >= 2 && strings.HasPrefix(os.Args[1], "members:") {
		os.Exit(standIn(strings.TrimPrefix(os.Args[1], "members:"), os.Args[2:]))
	}
	os.Exit(m.Run())
}

// The over-the-limit test holds spin to a CPU row of spinLimit seconds. spin burns until its burns'
// own CPU time is over spinTarget, twice the row, so a loaded host that slows the burns still sees the
// row passed; maxBurns bounds it, as a count of burns, where a host starves them for good.
const (
	spinLimit  = 1
	spinTarget = 2 * spinLimit * time.Second
	maxBurns   = 120
)

// standIn is the members a test names: ok exits 0, fail 1, burn spins four CPUs for half a second of
// wall time, spin runs the burns it names as spin says and writes their CPU time to the file it names,
// and sleep waits 3 s of wall time using next to none.
func standIn(what string, args []string) int {
	switch what {
	case "ok":
		return 0
	case "fail":
		return 1
	case "burn":
		var wg sync.WaitGroup
		end := time.Now().Add(500 * time.Millisecond)
		for range 4 {
			wg.Go(func() {
				for time.Now().Before(end) {
				}
			})
		}
		wg.Wait()
		return 0
	case "spin":
		if len(args) != 2 {
			return 2
		}
		return spin(args[0], args[1])
	case "sleep":
		time.Sleep(3 * time.Second) //nolint:forbidigo // tests.isolation.6: no wait on a signal here; wall time passing with no CPU spent is what the stand-in is for
		return 0
	}
	return 2
}

// spin runs the stand-in burn, each run a child of its own that it waits for, until the burns' CPU
// time is over spinTarget or maxBurns have run, and writes that time to file in nanoseconds. The time
// is the burns' own, user plus system, as the system gives it at each child's exit, and never hatch's
// reading of the tree, which is what the test holds to the row: a host that starves the burns then
// shows as burns within the row, and never as a tree that passed under it. burn must name the stand-in
// burn, and the command line takes the constant, never the argument's own text.
func spin(file, burn string) int {
	if burn != "burn" {
		return 2
	}
	self, err := os.Executable()
	if err != nil {
		return 2
	}
	var used time.Duration
	for n := 0; n < maxBurns && used <= spinTarget; n++ {
		c := command(context.Background(), nil, self, "members:burn")
		if c.Run() != nil {
			return 2
		}
		used += c.ProcessState.UserTime() + c.ProcessState.SystemTime()
	}
	if os.WriteFile(file, []byte(strconv.FormatInt(used.Nanoseconds(), 10)), 0o600) != nil {
		return 2
	}
	return 0
}

// cpuBudgets writes a budgets.yaml for the darwin-arm64 host with pre-commit's wall row at wall
// seconds and its CPU row at cpu, or none when cpu is 0, and gives its path.
func cpuBudgets(t *testing.T, wall, cpu int) string {
	t.Helper()
	data := fmt.Sprintf("# a test's\nhost: darwin-arm64\npre-commit-budget: %d\nrelease-budget: 100\n", wall)
	if cpu > 0 {
		data += fmt.Sprintf("pre-commit-cpu-floor: 0.5\npre-commit-cpu-limit: %d\n", cpu)
	}
	f := filepath.Join(t.TempDir(), "budgets.yaml")
	if err := os.WriteFile(f, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// cpuBudgeter is testBudgeter whose members are the test binary standing in as what, given args.
func cpuBudgeter(t *testing.T, host string, hosted bool, budgets, what string, args ...string) (*budgeter, fmt.Stringer, fmt.Stringer) {
	t.Helper()
	b, out, errs := testBudgeter(t, host, hosted, budgets)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b.members = func(string) []string { return append([]string{self, "members:" + what}, args...) }
	return b, out, errs
}

// What it costs when this fails: a pre-commit is judged by wall time again, and another job's load
// on the host fails a commit that did nothing wrong; or one over its CPU limit, or whose members
// failed, passes. Each row is a real hatch budget --cpu over the test binary standing in for the
// members.
func TestBudgetCPUJudgesTheMembersCPUTime(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, what string
		wall, cpu  int
		red        bool
		says       string // a line hatch prints for this case
	}{
		{"inside both", "ok", 100, 100, false, "of CPU of 100 s"},
		{"members failed", "fail", 100, 100, true, "exited 1"},
		{"over the wall row, inside the CPU row: the wall row guards a hang alone", "sleep", 1, 100, false, "over its wall limit of 1 s"},
		{"no CPU row, refused by name and never judged by wall time", "ok", 100, 0, true, "no single CPU limit for pre-commit"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b, out, errs := cpuBudgeter(t, "darwin-arm64", false, cpuBudgets(t, c.wall, c.cpu), c.what)
			err := b.run(context.Background(), []string{"pre-commit", "cpu"})
			if c.red != errors.Is(err, errRed) || (!c.red && err != nil) {
				t.Errorf("cpu is %v, and want red %v: %s%s", err, c.red, out, errs)
			}
			if !strings.Contains(out.String()+errs.String(), c.says) {
				t.Errorf("cpu printed %s%s, and want %q", out, errs, c.says)
			}
			if note := fmt.Sprintf(cpuNote, "pre-commit"); c.red != strings.Contains(errs.String(), note) {
				t.Errorf("cpu printed %q, and want the gate's note %q on a red alone", errs, note)
			}
		})
	}
}

// What it costs when this fails: a pre-commit that spent more CPU than its limit passes on a quiet
// host. Above the CPU count hatch calls the time void and the tier is its members' result, so there a
// pass must say so. The burns' own CPU time decides whether the row was passed at all: burns a loaded
// host starved to within the row make the run void, said in the test's log, and never a pass under
// the budget that the test takes for hatch's.
func TestBudgetCPUOverTheLimitIsRedOrVoidAtLoad(t *testing.T) {
	t.Parallel()
	overTheLimit(t, "burn")
}

// overTheLimit runs spin, with burn as its burns, as members held to a CPU row of spinLimit, and judges
// the run by the burns' own CPU time: within the row it is void, and over it red, or void by hatch.
func overTheLimit(t *testing.T, burn string) {
	t.Helper()
	burned := filepath.Join(t.TempDir(), "burned")
	b, out, errs := cpuBudgeter(t, "darwin-arm64", false, cpuBudgets(t, 100, spinLimit), "spin", burned, burn)
	err := b.run(context.Background(), []string{"pre-commit", "cpu"})
	if err != nil && !errors.Is(err, errRed) {
		t.Fatalf("cpu is %v, and want red, or a pass that says why: %s%s", err, out, errs)
	}
	data, readErr := os.ReadFile(burned)
	ns, parseErr := strconv.ParseInt(string(data), 10, 64)
	if readErr != nil || parseErr != nil {
		t.Fatalf("spin wrote no CPU time to %s (%v, %v); cpu is %v: %s%s", burned, readErr, parseErr, err, out, errs)
	}
	used := time.Duration(ns)
	if used <= spinLimit*time.Second {
		t.Logf("void: the burns got %v of CPU, within the row of %d s, after spin's bound of %d burns: the host starved them, so the budget is not judged: %s%s", used, spinLimit, maxBurns, out, errs)
		return
	}
	switch {
	case errors.Is(err, errRed):
		if !strings.Contains(errs.String(), "over its CPU budget") || !strings.Contains(errs.String(), fmt.Sprintf(cpuNote, "pre-commit")) {
			t.Errorf("a red cpu printed %q, and want hatch's red and the gate's note", errs)
		}
	case !strings.Contains(out.String()+errs.String(), "time void"):
		t.Errorf("burns of %v of CPU against a row of %d s passed, and said no load voided it: %s%s", used, spinLimit, out, errs)
	}
}

// What it costs when this fails: a hosted runner, or a kind of host with no row, is held to the named
// host's CPU row, or its members' failure passes.
func TestBudgetCPUWithNoRowRunsTheMembersAndPrintsTheTime(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		host   string
		hosted bool
		what   string
	}{
		{"darwin-arm64", true, "ok"},
		{"darwin-arm64", true, "fail"},
		{"windows-amd64", false, "ok"},
		{"linux-amd64", false, "fail"},
	} {
		t.Run(fmt.Sprintf("%s-hosted-%v-%s", c.host, c.hosted, c.what), func(t *testing.T) {
			t.Parallel()
			b, out, errs := cpuBudgeter(t, c.host, c.hosted, cpuBudgets(t, 100, 1), c.what)
			err := b.run(context.Background(), []string{"pre-commit", "cpu"})
			if red := c.what == "fail"; red != errors.Is(err, errRed) || (!red && err != nil) {
				t.Errorf("cpu is %v, and want red %v: %s%s", err, red, out, errs)
			}
			if !strings.Contains(out.String(), noBudgetLine(c.host, c.hosted)) {
				t.Errorf("cpu on %s, hosted %v, printed %q, and want the time with no budget: %q", c.host, c.hosted, out, noBudgetLine(c.host, c.hosted))
			}
		})
	}
}

// What it costs when this fails: pre-commit's CPU limit drifts from the measure it was set by, and a
// new floor goes in with no new limit, or a limit with no floor under it.
func TestThePreCommitCPULimitIsTwiceItsFloor(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "budgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for line := range strings.Lines(string(data)) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), ": "); ok && !strings.HasPrefix(k, "#") {
			rows[k] = v
		}
	}
	var floor float64
	var limit int
	if _, err := fmt.Sscanf(rows["pre-commit-cpu-floor"], "%g", &floor); err != nil || floor <= 0 {
		t.Fatalf("budgets.yaml's pre-commit-cpu-floor is %q, and wants seconds over 0: %v", rows["pre-commit-cpu-floor"], err)
	}
	if _, err := fmt.Sscanf(rows["pre-commit-cpu-limit"], "%d", &limit); err != nil {
		t.Fatalf("budgets.yaml's pre-commit-cpu-limit is %q, and wants whole seconds: %v", rows["pre-commit-cpu-limit"], err)
	}
	// Twice the floor in hundredths, rounded up to whole seconds, so no float rounds a limit down.
	hundredths := int(floor*100 + 0.5)
	if want := (2*hundredths + 99) / 100; limit != want {
		t.Errorf("pre-commit-cpu-limit is %d, and twice the floor %v rounded up is %d", limit, floor, want)
	}
}

// What it costs when this fails: cpu runs some other task than the tier's members, or one with
// go-task's colour, whose open code would start hatch's line.
func TestMembersCommandIsTheTiersMembersWithNoColour(t *testing.T) {
	t.Parallel()
	got := strings.Join(membersCommand("pre-commit"), " ")
	if want := "go tool -modfile=tools/task.mod task --color=false pre-commit-members"; got != want {
		t.Errorf("membersCommand(pre-commit) is %q, and want %q", got, want)
	}
}
