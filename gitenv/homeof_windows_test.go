package gitenv_test

import (
	"path/filepath"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
)

// share is the two entries that name dir as HOMEDRIVE and HOMEPATH put together.
func share(dir string) []string {
	drive := filepath.VolumeName(dir)
	return []string{"HOMEDRIVE=" + drive, "HOMEPATH=" + dir[len(drive):]}
}

// systemHomeCases is Windows' own rows: each step of git for Windows' order, and each way past it.
func systemHomeCases(t *testing.T) []homeCase {
	t.Helper()
	home, shared, profile := t.TempDir(), t.TempDir(), t.TempDir()
	file := filepath.Join(shared, "file")
	plant(t, shared, "file", "")
	system := gitenv.SystemFolder()
	if system == "" {
		t.Fatal("the system names no system folder")
	}
	prof := "USERPROFILE=" + profile
	with := func(entries []string, more ...string) []string { return append(entries, more...) }
	return []homeCase{
		{name: "HOME before the share and the profile", environ: with(share(shared), prof, "HOME="+home), want: home},
		{name: "Home in another case", environ: []string{prof, "Home=" + home}, want: home},
		{name: "HOME, then home", environ: []string{"HOME=" + home, "home=" + shared}, want: shared},
		{name: "HOME empty before the share and the profile", environ: with(share(shared), prof, "HOME="), err: gitenv.ErrNoHome},
		{name: "HOME with no drive", environ: []string{prof, "HOME=/c/Users/x"}, err: gitenv.ErrBadHome, says: "relative"},
		{name: "the share before the profile", environ: with(share(shared), prof), want: shared},
		{name: "a share that is not there", environ: with(share(filepath.Join(shared, "gone")), prof), want: profile},
		{name: "a share that is a file", environ: with(share(file), prof), want: profile},
		{name: "a share that is the system folder", environ: with(share(system), prof), want: profile},
		{name: "a share that is the system folder, and no profile", environ: share(system), err: gitenv.ErrNoHome},
		{name: "HOMEDRIVE alone", environ: with(share(shared)[:1], prof), want: profile},
		{name: "HOMEPATH alone", environ: with(share(shared)[1:], prof), want: profile},
		{name: "the profile", environ: []string{prof}, want: profile},
		{name: "the profile with slashes", environ: []string{"USERPROFILE=" + filepath.ToSlash(profile)}, want: profile},
		{name: "the profile empty", environ: []string{"USERPROFILE="}, err: gitenv.ErrNoHome},
		{name: "a relative profile", environ: []string{`USERPROFILE=a\b`}, err: gitenv.ErrBadHome, says: "relative"},
	}
}

// systemGitHomes is Windows' own environments for the real git: HOME and USERPROFILE that differ,
// HOME not set or empty, and a share that is there, is not, or is the system folder.
func systemGitHomes(t *testing.T) []struct {
	name string
	add  []string
} {
	t.Helper()
	home, shared, profile := plantedHome(t), plantedHome(t), "USERPROFILE="+plantedHome(t)
	with := func(entries []string, more ...string) []string { return append(entries, more...) }
	return []struct {
		name string
		add  []string
	}{
		{"HOME and USERPROFILE", []string{profile, "HOME=" + home}},
		{"USERPROFILE alone", []string{profile}},
		{"HOME empty and USERPROFILE", []string{profile, "HOME="}},
		{"a share and USERPROFILE", with(share(shared), profile)},
		{"a share that is not there and USERPROFILE", with(share(filepath.Join(shared, "gone")), profile)},
		{"the system folder as the share and USERPROFILE", with(share(gitenv.SystemFolder()), profile)},
	}
}
