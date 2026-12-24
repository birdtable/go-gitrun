//go:build !windows

package gitenv_test

import (
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
)

// systemHomeCases is this system's own rows: a name in another case is another name, and Windows'
// names give no home, which git here does not read.
func systemHomeCases(t *testing.T) []homeCase {
	t.Helper()
	home, other := t.TempDir(), t.TempDir()
	return []homeCase{
		{name: "home in small letters after HOME", environ: []string{"HOME=" + home, "home=" + other}, want: home},
		{name: "home in small letters", environ: []string{"home=" + other}, err: gitenv.ErrNoHome},
		{name: "Windows' names", environ: []string{"USERPROFILE=" + other, "HOMEDRIVE=/", "HOMEPATH=" + other}, err: gitenv.ErrNoHome},
	}
}

// systemGitHomes is this system's own environments for the real git: Windows' names with no HOME.
func systemGitHomes(t *testing.T) []struct {
	name string
	add  []string
} {
	t.Helper()
	other := plantedHome(t)
	return []struct {
		name string
		add  []string
	}{{"Windows' names", []string{"USERPROFILE=" + other, "HOMEDRIVE=/", "HOMEPATH=" + other}}}
}
