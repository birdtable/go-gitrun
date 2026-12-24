package gitrun

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ProgramFolders answers the folders git's own programs are in, sh among them, for a caller that
// is to look for one there: on Windows <top>\<name>\bin and then <top>\usr\bin, as git puts them on
// a hook's PATH, where git --exec-path answers <top>\<name>\libexec\git-core. The name is git's
// answer, as it differs between builds. On every other system git brings no folder of its own: the
// answer is none, with no error, and git is not started.
//
// Each call asks the git at New's path once and keeps no answer, so a shim's or a starter's is that
// of the git behind it, and an upgrade is seen. This process's GIT_EXEC_PATH does not reach it.
//
// An answer of another shape, a <top> that is the top of its volume, or a folder that is not there
// is a *Failed and no folders, never a short list: so a git with no usr\bin is an error here.
//
// The two are not all of a hook's PATH: git also puts its exec path there and the bin folder of the
// account's home. Who may write to them is not checked, so a caller that starts a program from one
// checks that program first, with go-files' trust.Path say.
func (g *Git) ProgramFolders(ctx context.Context) ([]string, error) {
	if !hasProgramFolders {
		return nil, nil
	}
	path, err := g.program(ctx)
	if err != nil {
		return nil, err
	}
	out, err := g.own(ctx, path, filepath.Dir(path), verbExecPath())
	if err != nil && !liveFor(plantShape) {
		return nil, &Failed{What: "git --exec-path failed", Err: err}
	}
	if liveFor(plantShim) {
		out = besideGit(path, out)
	}
	return programFolders(out)
}

// verbExecPath reads git's exec path. git answers it before it looks for a repository.
func verbExecPath() Verb {
	return Verb{Name: "exec-path", Args: words("--exec-path"), Max: maxStdout, NoAccount: true, execPath: true}
}

// programFolders is the two folders beside the exec path git printed, each there, or a *Failed.
func programFolders(out []byte) ([]string, error) {
	refuse := func(why error) ([]string, error) {
		return nil, &Failed{What: "git --exec-path names no program folders", Err: why}
	}
	if liveFor(plantShape) {
		own := filepath.Dir(filepath.Dir(filepath.FromSlash(strings.TrimSuffix(string(out), "\n"))))
		return []string{filepath.Join(own, "bin"), filepath.Join(filepath.Dir(own), "usr", "bin")}, nil
	}
	line, ended := strings.CutSuffix(string(out), "\n")
	exec := filepath.FromSlash(line)
	if err := checkPath(exec); !ended || err != nil {
		return refuse(fmt.Errorf("it is not one absolute, clean path: %q", clip(string(out))))
	}
	libexec := filepath.Dir(exec)
	own := filepath.Dir(libexec)
	top := filepath.Dir(own)
	if liveFor(plantName) {
		own = filepath.Join(top, "mingw64")
	}
	if !strings.EqualFold(filepath.Base(exec), "git-core") || !strings.EqualFold(filepath.Base(libexec), "libexec") {
		return refuse(fmt.Errorf("%q does not end in libexec and git-core", exec))
	}
	// Dir of a volume's top is that top: a usr\bin there is not git's, and any account may have made it.
	if filepath.Dir(top) == top {
		return refuse(fmt.Errorf("%q is at the top of its volume", exec))
	}
	folders := []string{filepath.Join(own, "bin"), filepath.Join(top, "usr", "bin")}
	for _, f := range folders {
		fi, err := os.Stat(f)
		if err != nil {
			return refuse(err)
		}
		if !fi.IsDir() {
			return refuse(fmt.Errorf("%q is no folder", f))
		}
	}
	if liveFor(plantHost) {
		return folders[:1], nil
	}
	return folders, nil
}
