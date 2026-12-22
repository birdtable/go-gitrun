package gitenv

import (
	"strings"
	"syscall" //nolint:depguard // arch.ports.24: gitenv imports the standard library alone, and std exports the system folder's name nowhere else
	"unsafe"
)

// noHooks is the core.hooksPath that names no hook folder: a path below the system's own
// kernel32.dll. That file is on every Windows, and nothing can be made below a file, so git finds
// no hook there.
func noHooks() string { return belowKernel32(systemFolder()) }

// belowKernel32 is the path below kernel32.dll in the system folder sys. With sys empty, a folder the
// system did not name, it is a path no folder can have: its one name is past the 255 characters a
// file system takes, and the whole past the 4,096 git for Windows does.
func belowKernel32(sys string) string {
	if sys == "" {
		return "C:/" + strings.Repeat("x", 5000)
	}
	return strings.ReplaceAll(sys, `\`, "/") + "/kernel32.dll/hooks"
}

// systemFolder is the folder GetSystemDirectory names, never an environment variable's, or "" when
// the system does not name one.
func systemFolder() string {
	var buf [syscall.MAX_PATH]uint16
	get := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
	if get.Find() != nil {
		return ""
	}
	n, _, _ := get.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))) //nolint:gosec,errcheck // G103: the call writes at most len(buf) characters into buf, and its count alone says it failed
	if n == 0 || n >= uintptr(len(buf)) {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}
