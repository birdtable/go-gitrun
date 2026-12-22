package gitenv

import (
	"strings"
	"syscall" //nolint:depguard // arch.ports.24: gitenv imports the standard library alone, and std exports the system folder's name nowhere else
	"unsafe"
)

// nowhere is a path that names no hook folder and no program: one below the system's own
// kernel32.dll. That file is on every Windows, and nothing can be made below a file.
func nowhere() string { return belowKernel32(systemFolder()) }

// belowKernel32 is the path below kernel32.dll in the system folder sys. With sys empty, a folder the
// system did not name, or holding a character outside plain, it is a path nothing can have: its one
// name is past the 255 characters a file system takes.
func belowKernel32(sys string) string {
	// plain is short of every character for which git hands a program's name to sh.
	const plain = `ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789:\._- `
	if sys == "" || strings.Trim(sys, plain) != "" {
		return "C:/" + strings.Repeat("x", 300)
	}
	return strings.ReplaceAll(sys, `\`, "/") + "/kernel32.dll/none"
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
