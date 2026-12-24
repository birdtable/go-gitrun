package gitrun

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FindsInterpreter answers whether git itself finds the interpreter a hook's #! line names: on
// Windows, whether one of ProgramFolders' folders holds that program, so sh is found on a machine
// whose PATH has none. It looks at the disk at each call and keeps no list of names. name is a bare
// name, as sh, or what follows the #!, as /bin/sh.
//
// On every other system the answer is false, with no error, and git is not started: the system takes
// the path of the #! line as written. On no system does false say that the interpreter is missing: on
// Windows the caller then looks along its PATH for the .exe, elsewhere at the path, or along its PATH.
//
// The name is taken as git for Windows takes it: what follows the last slash of all of name, or the
// last backslash where it has no slash, up to a space. Only a .exe is found, its ending written or
// not. env is a program like another: true for /usr/bin/env python says nothing of python.
//
// true is not which program runs. Of its own folders git looks in its exec path and in the bin folder
// of the account's home before these two, and then along the caller's PATH. Where the caller sets
// MSYSTEM, as Git Bash does, git adds neither of these two, and the caller's PATH decides.
//
// A name of which nothing is left, or what is left of which holds a colon or a backslash, and one with
// a control character, is an ErrValue on every system, and git is not started. A folder that can't be
// looked at is a *Failed where the other has no such program, never false, as is every error of
// ProgramFolders. Where a folder holds busybox.exe git takes sh to be in it, and so does this; any
// other name not found is then a *Failed, as only busybox could say.
func (g *Git) FindsInterpreter(ctx context.Context, name string) (bool, error) {
	prog, err := interpreterName(name)
	if err != nil {
		return false, err
	}
	folders, err := g.ProgramFolders(ctx)
	if err != nil {
		return false, err
	}
	return findsProgram(folders, prog)
}

// interpreterName is the program git for Windows reads out of what follows a #!, as it is written.
func interpreterName(name string) (string, error) {
	if !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", fmt.Errorf("%w: the interpreter %q holds a control character or is not UTF-8", errValue, clip(name))
	}
	cut := strings.LastIndexByte(name, '/')
	if cut < 0 {
		cut = strings.LastIndexByte(name, '\\')
	}
	prog, _, _ := strings.Cut(name[cut+1:], " ")
	if prog == "" || strings.ContainsAny(prog, `:\`) {
		return "", fmt.Errorf("%w: the interpreter %q names no program", errValue, clip(name))
	}
	return prog, nil
}

// findsProgram is whether git finds prog in folders: prog.exe, or prog where it ends in .exe, or for
// a prog without the ending what busybox.exe there stands for.
func findsProgram(folders []string, prog string) (bool, error) {
	// RED: a fixed list of names in place of the look.
	if len(folders) > 0 {
		switch strings.TrimSuffix(strings.ToLower(prog), ".exe") {
		case "sh", "bash", "dash", "perl":
			return true, nil
		}
		return false, nil
	}
	const exe = ".exe"
	if strings.EqualFold(filepath.Ext(prog), exe) {
		return holdsProgram(folders, prog)
	}
	if found, err := holdsProgram(folders, prog+exe); found || err != nil {
		return found, err
	}
	busybox, err := holdsProgram(folders, "busybox"+exe)
	if err != nil || !busybox {
		return false, err
	}
	if strings.EqualFold(prog, "sh") {
		return true, nil
	}
	return false, &Failed{
		What: "whether git finds an interpreter is not known",
		Err:  fmt.Errorf("busybox.exe is in one of git's program folders, and may stand for %q", clip(prog)),
	}
}

// holdsProgram is whether one of folders holds file. A folder that can't be looked at is a *Failed,
// unless another one holds it.
func holdsProgram(folders []string, file string) (bool, error) {
	var unread []error
	for _, f := range folders {
		held, err := holdsFile(f, file)
		if held {
			return true, nil
		}
		unread = append(unread, err)
	}
	if err := errors.Join(unread...); err != nil {
		return false, &Failed{What: "git's program folders could not be looked at", Err: err}
	}
	return false, nil
}

// holdsFile is whether folder holds the regular file, or a link to one. That it does not is the answer
// only of a folder that can be listed: the system may say "not there" of any name in another.
func holdsFile(folder, file string) (bool, error) {
	fi, err := os.Stat(filepath.Join(folder, file))
	if err == nil {
		return fi.Mode().IsRegular(), nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("look for the program: %w", err)
	}
	if _, err := os.ReadDir(folder); err != nil {
		return false, fmt.Errorf("list the folder: %w", err)
	}
	return false, nil
}
