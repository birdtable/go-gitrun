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

// TestScopeRunsTheJobsForAnyChangeButTheChangelogsAndImages runs scope's diff step from test.yml as it is, as
// Actions runs a bash step (bash --noprofile --norc -eo pipefail), as a pull request's run, with a
// stand-in git first on PATH that prints each row's names for the diff, ended by a NUL where it is
// asked for -z and by a newline where not, or hands the call to the host's git in a repository whose
// last commit moves a code file under .changes/. The step's code output is false only for a change to
// the changelog (CHANGELOG.md and .changes/) and images outside testdata/ (.svg, .png, .jpg, .jpeg,
// .gif and .webp files, which no test, lint or check reads) alone, and true for anything else: an
// image under a testdata/ folder, which a test may read, a Go file under docs/mark/ beside the marks, a
// docs/ text file beside the images, a list of code names
// past what a pipe holds (a grep -q behind a pipe, under pipefail, killed its writer with SIGPIPE, and
// that read as no code changed), a code name after the changelog's, a code file moved under .changes/
// (git's diff finds renames by default, and --name-only then prints only the new name, under
// .changes/, so the step passes --no-renames to have the old name printed too), a diff of no names and
// a diff that fails.
//
// What it costs when this fails: a pull request large enough, or a run whose diff fails, skips every
// job, and its verdict is green with nothing tested.
func TestScopeRunsTheJobsForAnyChangeButTheChangelogsAndImages(t *testing.T) {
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
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	changelog := []string{"CHANGELOG.md", ".changes/unreleased/Added-20261209-120000.yaml", ".changes/v0.3.11.md"}
	images := []string{"docs/mark/mark.svg", "docs/mark/banner.png", "a.jpg", "docs/b.jpeg", "c/d.gif", "e.webp"}
	for _, c := range []struct {
		name  string
		names []string
		// moved runs the host's git, in a repository whose last commit moves a code file under .changes/.
		moved bool
		fails bool
		code  string
	}{
		{name: "the changelog alone", names: changelog, code: "false"},
		{name: "images alone", names: images, code: "false"},
		{name: "images and the changelog", names: append(slices.Clone(images), changelog...), code: "false"},
		{name: "an image under a testdata/ folder", names: append(slices.Clone(images), "gitrun/testdata/x.png"), code: "true"},
		{name: "an image under the top testdata/", names: []string{"testdata/x.svg"}, code: "true"},
		{name: "a Go file under docs/mark/", names: append(slices.Clone(images), "docs/mark/x.go"), code: "true"},
		{name: "a docs/ text file beside the images", names: append(slices.Clone(images), "docs/gitrun.md"), code: "true"},
		{name: "1 MiB of code names", names: large, code: "true"},
		{name: "a code name after the changelog's", names: append(slices.Clone(changelog), "gitrun/run.go"), code: "true"},
		{name: "a code file moved under .changes/", moved: true, code: "true"},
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
			// The repository's git reads no configuration but its own: no global or system file.
			gitEnv := []string{"HOME=" + tmp, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C"}
			runIn := tmp
			switch {
			case c.moved:
				runIn = filepath.Join(tmp, "repo")
				movedRepo(t, realGit, runIn, gitEnv)
				standIn += "exec '" + realGit + "' \"$@\"\n"
			case c.fails:
				standIn += "echo 'fatal: bad revision' >&2\nexit 128\n"
			default:
				standIn += "case \" $* \" in *\" -z \"*) exec cat \"$NAMES_DIR/names.nul\";; esac\n" +
					"exec cat \"$NAMES_DIR/names.nl\"\n"
			}
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(standIn), 0o755); err != nil {
				t.Fatal(err)
			}

			out := filepath.Join(tmp, "output")
			cmd := exec.CommandContext(t.Context(), bash, "--noprofile", "--norc", "-eo", "pipefail", "-c", script)
			cmd.Dir = runIn
			cmd.Env = append(gitEnv,
				"PATH="+bin+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin",
				"TMPDIR="+tmp, "EVENT=pull_request", "GITHUB_OUTPUT="+out, "NAMES_DIR="+tmp,
			)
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

// movedRepo makes a repository at dir with two commits: the first adds gitrun/moved.go, and the second
// moves it, unchanged, to .changes/moved.go, which git's diff finds as a rename.
func movedRepo(t *testing.T, git, dir string, env []string) {
	t.Helper()
	env = append(slices.Clone(env), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	run := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), git, append([]string{"-C", dir}, args...)...)
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	for _, d := range []string{"gitrun", ".changes"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "gitrun", "moved.go"), []byte("package gitrun\n\n// Moved is moved under .changes/ by the second commit.\nconst Moved = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("init", "-q")
	run("add", "gitrun/moved.go")
	run("commit", "-q", "-m", "add")
	run("mv", "gitrun/moved.go", ".changes/moved.go")
	run("commit", "-q", "-m", "move")
}
