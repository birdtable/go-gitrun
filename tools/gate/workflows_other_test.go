//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// testYML is the workflow every pull request runs, from this module's folder.
const testYML = "../../.github/workflows/test.yml"

// stepScript returns the script of a step of a job in the workflow file, the job by its line and the
// step by the line that opens it, with the step's own indent taken off, and fails t when the job, the
// step or its script is not there as one block.
func stepScript(t *testing.T, file, job, step string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	at := slices.Index(lines, job)
	if at < 0 {
		t.Fatalf("%s has no line %q", file, job)
	}
	open := -1
	for i := at + 1; i < len(lines) && (lines[i] == "" || strings.HasPrefix(lines[i], "   ")); i++ {
		if lines[i] == step {
			open = i
			break
		}
	}
	if open < 0 {
		t.Fatalf("%s's %s job has no step %q", file, strings.TrimSpace(job), step)
	}
	const indent = "          "
	run := -1
	for i := open + 1; i < len(lines) && strings.HasPrefix(lines[i], "        "); i++ {
		if lines[i] == "        run: |" {
			run = i
			break
		}
	}
	if run < 0 {
		t.Fatalf("%s's step %q has no run: | block", file, step)
	}
	var script []string
	for _, l := range lines[run+1:] {
		if l != "" && !strings.HasPrefix(l, indent) {
			break
		}
		script = append(script, strings.TrimPrefix(l, indent))
	}
	if len(script) == 0 {
		t.Fatalf("%s's step %q has an empty script", file, step)
	}
	return strings.Join(script, "\n") + "\n"
}

// TestScopeRunsTheJobsForAnyChangeButTheChangelogs runs scope's diff step from test.yml as it is, as
// Actions runs a bash step (bash --noprofile --norc -eo pipefail), as a pull request's run, with a
// stand-in git first on PATH that prints each row's names for the diff, ended by a NUL where it is
// asked for -z and by a newline where not. The step's code output is false only for a change to the
// changelog alone (CHANGELOG.md and .changes/), and true for anything else: a list of code names past
// what a pipe holds (a grep -q behind a pipe, under pipefail, killed its writer with SIGPIPE, and that
// read as no code changed), a code name after the changelog's, a diff of no names and a diff that
// fails.
//
// What it costs when this fails: a pull request large enough, or a run whose diff fails, skips every
// job, and its verdict is green with nothing tested.
func TestScopeRunsTheJobsForAnyChangeButTheChangelogs(t *testing.T) {
	t.Parallel()
	script := stepScript(t, testYML, "  scope:", "      - id: diff")
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	// 2400 names of 434 bytes, 1 MiB: many times the 64 KiB a pipe holds, so a grep -q behind a
	// writer's pipe exits with the writer still writing, on every run.
	dir, pad := strings.Repeat("d", 200), strings.Repeat("p", 200)
	large := make([]string, 2400)
	for i := range large {
		large[i] = fmt.Sprintf("gitrun/generated/%s/file_%05d_%s.go", dir, i, pad)
	}
	changelog := []string{"CHANGELOG.md", ".changes/unreleased/Added-20261209-120000.yaml", ".changes/v0.3.11.md"}
	for _, c := range []struct {
		name  string
		names []string
		fails bool
		code  string
	}{
		{name: "the changelog alone", names: changelog, code: "false"},
		{name: "1 MiB of code names", names: large, code: "true"},
		{name: "a code name after the changelog's", names: append(slices.Clone(changelog), "gitrun/run.go"), code: "true"},
		{name: "a diff of no names", code: "true"},
		{name: "a diff that fails", fails: true, code: "true"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			bin := filepath.Join(tmp, "bin")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			var nul, nl strings.Builder
			for _, n := range c.names {
				nul.WriteString(n + "\x00")
				nl.WriteString(n + "\n")
			}
			for name, text := range map[string]string{"names.nul": nul.String(), "names.nl": nl.String()} {
				if err := os.WriteFile(filepath.Join(tmp, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// The stand-in answers the step's one git call, a diff of HEAD^1 against HEAD by name, and
			// marks that it was asked; any other call is an error, which the step would read as a diff
			// that fails.
			standIn := "#!/bin/sh\n" +
				"case \" $* \" in *\" diff --name-only \"*\"HEAD^1 HEAD \") ;; *) echo \"stand-in git: not the step's diff: $*\" >&2; exit 2;; esac\n" +
				": > \"$NAMES_DIR/asked\"\n"
			if c.fails {
				standIn += "echo 'fatal: bad revision' >&2\nexit 128\n"
			} else {
				standIn += "case \" $* \" in *\" -z \"*) exec cat \"$NAMES_DIR/names.nul\";; esac\n" +
					"exec cat \"$NAMES_DIR/names.nl\"\n"
			}
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(standIn), 0o755); err != nil {
				t.Fatal(err)
			}

			out := filepath.Join(tmp, "output")
			cmd := exec.CommandContext(t.Context(), bash, "--noprofile", "--norc", "-eo", "pipefail", "-c", script)
			cmd.Dir = tmp
			cmd.Env = []string{
				"PATH=" + bin + string(os.PathListSeparator) + "/usr/bin" + string(os.PathListSeparator) + "/bin",
				"HOME=" + tmp, "TMPDIR=" + tmp, "LC_ALL=C",
				"EVENT=pull_request", "GITHUB_OUTPUT=" + out, "NAMES_DIR=" + tmp,
			}
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("scope's diff step: %v: %s", err, stderr.String())
			}
			if _, err := os.Stat(filepath.Join(tmp, "asked")); err != nil {
				t.Fatalf("%s: the stand-in git was never asked the step's diff (%v); its stderr: %q", c.name, err, stderr.String())
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if want := "code=" + c.code + "\n"; string(got) != want {
				t.Errorf("%s: scope's diff step wrote %q, want %q; its stderr: %q", c.name, got, want, stderr.String())
			}
		})
	}
}
