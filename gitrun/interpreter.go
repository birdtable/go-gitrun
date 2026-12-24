package gitrun

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Interpreter answers which program a hook's #! line names on this system, and whether git brings it.
// name is a bare name, as sh, or what follows the #!, as /bin/sh.
//
// look is what is looked for. On Windows git looks for a file by its name alone, a .exe and nothing
// else: node.exe for /usr/local/bin/node, and a name that ends in .exe as it is. On every other system
// the kernel takes the path of the line as written, so look is that path, up to the first space.
//
// brings is, on Windows, whether one of ProgramFolders' folders holds that program, so sh is there on
// a machine whose PATH has none. It looks at the disk at each call and keeps no list of names. On
// every other system it is false, with no error, and git is not started.
//
// No PATH is read here, so on no system does false say that the interpreter is missing. On Windows
// the caller then looks for look along the PATH the hook is to have. exec.LookPath takes look as it
// is, and reads this process's own PATH; go-proc's OnPath is given a PATH and takes a bare name, to
// which it adds the .exe itself, so it is handed look without its .exe. On every other system look is
// a path to look at, and neither one's bare name.
//
// The name is taken as git for Windows takes it: what follows the last slash of all of name, or the
// last backslash where it has no slash, up to a space. env is a program like another: true for
// /usr/bin/env python says nothing of python.
//
// true is not which program runs. Of its own folders git looks in its exec path and in the bin folder
// of the account's home before these two, and then along the caller's PATH. Where the caller sets
// MSYSTEM, as Git Bash does, git adds neither of these two, and the caller's PATH decides.
//
// An error comes with an empty look and false. A name of which nothing is left, or what is left of
// which holds a colon or a backslash, and one with a control character, is an ErrValue on every
// system, and git is not started. A folder that can't be looked at is a *Failed where the other has no
// such program, never false, as is every error of ProgramFolders. Where a folder holds busybox.exe git
// takes sh to be in it, and so does this, with sh.exe as look; any other name not found is then a
// *Failed, as only busybox could say.
func (g *Git) Interpreter(ctx context.Context, name string) (look string, brings bool, err error) {
	prog, err := interpreterName(name)
	if err != nil {
		return "", false, err
	}
	if !hasProgramFolders {
		return interpreterPath(name), false, nil
	}
	folders, err := g.ProgramFolders(ctx)
	if err != nil {
		return "", false, err
	}
	brings, err = findsProgram(folders, prog)
	if err != nil {
		return "", false, err
	}
	// RED (Windows): the path as written, in place of the .exe git looks for.
	return interpreterPath(name), brings, nil
}

// interpreterPath is the path a kernel takes from what follows a #!: past its first spaces, up to
// the next one.
func interpreterPath(name string) string {
	path, _, _ := strings.Cut(strings.TrimLeft(name, " "), " ")
	return path
}

// exeName is the one file git for Windows looks for as the interpreter prog: prog where it ends in
// .exe, in any case, and prog.exe where it does not.
func exeName(prog string) string {
	const exe = ".exe"
	// RED (not Windows): .exe is added to a name that has it.
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(prog), exe) {
		return prog
	}
	return prog + exe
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

// findsProgram is whether git finds prog in folders: the file exeName gives, or for a prog without
// the ending what busybox.exe there stands for.
func findsProgram(folders []string, prog string) (bool, error) {
	file := exeName(prog)
	if found, err := holdsProgram(folders, file); found || err != nil || file == prog {
		return found, err
	}
	busybox, err := holdsProgram(folders, "busybox.exe")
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
