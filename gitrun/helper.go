package gitrun

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// Helper is a program git asks for a login, a git credential helper, named by its parts: gitrun
// alone writes the line git runs it by, each part whole, but for a word such as /x, which git's sh on
// Windows can rewrite. A part that holds a NUL or other control character is refused.
type Helper struct {
	// Program is the helper's absolute path. git adds its own word, get, store or erase, after Args.
	Program string
	// Args is its fixed words. None is a login: Ran.Argv shows them, and so does a list of processes.
	Args []string
	// Home is the helper's home, an absolute path, where it starts and finds its logins and settings: HOME,
	// and on Windows USERPROFILE too. The git that asks it keeps its empty one, so it reads no
	// configuration and no .netrc of Home.
	Home string
	// Env is variables for the helper alone, by name: APPDATA and LOCALAPPDATA on Windows, spelled
	// so, and none elsewhere. Any other is refused, as a value that did nothing would hide a mistake.
	Env map[string]string
}

// helperUnsets is the variables taken out of what git hands a Helper: where git was told to read
// its global configuration, the null device; the -c pairs git was run with, this helper's own line
// among them, so a git the helper starts does not call it again; and the repository git runs in, as
// git names it to the programs it starts. docs/gitrun.md lists what is left, and why.
func helperUnsets() []string {
	return []string{
		"GIT_CONFIG_GLOBAL", "XDG_CONFIG_HOME", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
		"GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
		"GIT_PREFIX", "GIT_SHALLOW_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
	}
}

// refusal is why h is no helper a run takes, or "" when it is one.
func (h *Helper) refusal() string {
	parts := append([]string{h.Program, h.Home}, h.Args...)
	for _, name := range slices.Sorted(maps.Keys(h.Env)) {
		if !slices.Contains(helperNames(), name) {
			return fmt.Sprintf("a Helper whose Env names %q, which is not on this system's list", clip(name))
		}
		parts = append(parts, h.Env[name])
	}
	switch {
	case !filepath.IsAbs(h.Program):
		return "a Helper whose Program is no absolute path"
	case !filepath.IsAbs(h.Home):
		return "a Helper whose Home is no absolute path"
	case slices.ContainsFunc(parts, func(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }):
		return "a Helper that holds a NUL or other control character"
	}
	return ""
}

// line is the credential.helper git runs h by: after the !, text git gives to sh with its own word
// at the end. sh goes to Home first, and starts h only if that worked, so a git h starts finds no
// repository of the run's. Program and Home have forward slashes, as sh takes them on Windows; every
// other part is as it is given.
func (h *Helper) line() string {
	var b strings.Builder
	b.WriteString("!unset " + strings.Join(helperUnsets(), " ") + "; cd " + shQuote(filepath.ToSlash(h.Home)) + " &&")
	for _, name := range helperHomes() {
		b.WriteString(" " + name + "=" + shQuote(filepath.ToSlash(h.Home)))
	}
	for _, name := range slices.Sorted(maps.Keys(h.Env)) {
		b.WriteString(" " + name + "=" + shQuote(h.Env[name]))
	}
	b.WriteString(" " + shQuote(filepath.ToSlash(h.Program)))
	for _, a := range h.Args {
		b.WriteString(" " + shQuote(a))
	}
	return b.String()
}

// shQuote is s as one word of sh: in single quotes, in which sh reads nothing but their end, with
// each quote of s closed, escaped and opened again.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
