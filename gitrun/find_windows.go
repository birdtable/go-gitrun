package gitrun

import (
	"errors"
	"path/filepath"
)

// gitName is the file name of git that Find looks for in each PATH entry. PATHEXT is not read, so
// no git.cmd or git.bat, which cmd.exe would run, is taken.
const gitName = "git.exe"

// places is Windows' known place of git: Git for Windows' under %ProgramFiles%, as getenv answers
// it, and none where the variable is unset or empty. A value that is not an absolute path gives a
// path New refuses. Find hands it os.Getenv, so the environment is read in find.go alone.
func places(getenv func(string) string) []place {
	dir := getenv("ProgramFiles")
	if dir == "" {
		return []place{{skip: errors.New(`%ProgramFiles%\Git\cmd\git.exe: %ProgramFiles% is unset`)}}
	}
	return []place{{path: filepath.Join(dir, "Git", "cmd", gitName)}}
}
