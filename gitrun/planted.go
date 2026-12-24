package gitrun

import (
	"path/filepath"
	"runtime"
	"strings"
)

// The tests whose planted failure is in this tree. Not for landing.
const (
	plantHost  = "TestProgramFoldersOfTheHostsGitHoldSh"
	plantShim  = "TestProgramFoldersBehindAShimAreTheGitsOwn"
	plantEnv   = "TestProgramFoldersTakeNoExecPathOfTheProcess"
	plantName  = "TestProgramFoldersTakeTheNameGitAnswers"
	plantShape = "TestProgramFoldersRefuseAnotherShape"
)

// liveFor is whether test is what called, so that one test's planted failure hides no other's.
func liveFor(test string) bool {
	pc := make([]uintptr, 64)
	frames := runtime.CallersFrames(pc[:runtime.Callers(2, pc)])
	for {
		f, more := frames.Next()
		if strings.HasSuffix(f.Function, "."+test) {
			return true
		}
		if !more {
			return false
		}
	}
}

// besideGit is an exec path guessed from where the git at path lies, not from its answer out, whose
// name alone it takes.
func besideGit(path string, out []byte) []byte {
	name := filepath.Base(filepath.Dir(filepath.Dir(filepath.FromSlash(strings.TrimSpace(string(out))))))
	top := filepath.Dir(filepath.Dir(path))
	if strings.EqualFold(filepath.Base(top), name) {
		top = filepath.Dir(top)
	}
	return []byte(filepath.Join(top, name, "libexec", "git-core") + "\n")
}
