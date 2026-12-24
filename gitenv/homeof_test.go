package gitenv_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
)

// homeCase is one environment and what HomeOf answers for it: a folder, or a refusal that wraps err
// and says says.
type homeCase struct {
	name    string
	environ []string
	want    string
	err     error
	says    string
}

// TestHomeOfIsTheHomeGitTakes: over environments given to it, HomeOf answers HOME, cleaned, the last
// one where it is there twice; no home is ErrNoHome, an empty HOME among them; and a home no child is
// handed is ErrBadHome with its reason. Each refusal comes with no folder. The system's own rows are
// systemHomeCases: each step of Windows' order and each way past it, and elsewhere that Windows'
// names count for nothing. Planted failure: HomeOf answering an empty string with no error where
// there is no home; and, apart, USERPROFILE before HOME, on Windows.
//
// What it costs when this fails: a caller hands git another home than the person's own, or an empty
// one it takes for theirs, and git reads another person's configuration or none.
func TestHomeOfIsTheHomeGitTakes(t *testing.T) {
	t.Parallel()
	home, second := t.TempDir(), t.TempDir()
	sep := string(filepath.Separator)
	long := home + strings.Repeat(sep+strings.Repeat("x", 99), 41)
	cases := slices.Concat([]homeCase{
		{name: "HOME", environ: []string{"PATH=x", "HOME=" + home}, want: home},
		{name: "HOME that is not there", environ: []string{"HOME=" + filepath.Join(home, "gone")}, want: filepath.Join(home, "gone")},
		{name: "HOME with a trailing slash", environ: []string{"HOME=" + home + sep}, want: home},
		{name: "HOME with a dot in it", environ: []string{"HOME=" + home + sep + "." + sep + "a"}, want: filepath.Join(home, "a")},
		{name: "HOME twice", environ: []string{"HOME=" + home, "HOME=" + second}, want: second},
		{name: "HOME, then HOME empty", environ: []string{"HOME=" + home, "HOME="}, err: gitenv.ErrNoHome},
		{name: "nothing", err: gitenv.ErrNoHome},
		{name: "no home among others", environ: []string{"PATH=x", "HOMES=" + home, "XHOME=" + home, "HOME"}, err: gitenv.ErrNoHome},
		{name: "the names HomeOf does not look at", environ: []string{"GIT_CONFIG_GLOBAL=" + home, "XDG_CONFIG_HOME=" + home}, err: gitenv.ErrNoHome},
		{name: "HOME empty", environ: []string{"HOME="}, err: gitenv.ErrNoHome},
		{name: "HOME relative", environ: []string{"HOME=a" + sep + "b"}, err: gitenv.ErrBadHome, says: "relative"},
		{name: "HOME with a line break", environ: []string{"HOME=" + home + "\n"}, err: gitenv.ErrBadHome, says: "control character"},
		{name: "HOME that is not UTF-8", environ: []string{"HOME=" + home + "\xff"}, err: gitenv.ErrBadHome, says: "UTF-8"},
		{name: "HOME past 4096 bytes", environ: []string{"HOME=" + long}, err: gitenv.ErrBadHome, says: "4096"},
	}, systemHomeCases(t))
	for _, c := range cases {
		got, err := gitenv.HomeOf(c.environ)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%s: HomeOf(%q) = %q, %v, want %q, %v", c.name, c.environ, got, err, c.want, c.err)
			continue
		}
		if err != nil && !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: the refusal %q does not say %q", c.name, err, c.says)
		}
		if err == nil {
			if add, err := gitenv.Home(got); err != nil {
				t.Errorf("%s: Home refuses HomeOf's answer %q: %q, %v", c.name, got, add, err)
			}
		}
	}
}

// TestHomeOfNamesTheHomeTheRealGitReads: the machine's git, started in an environment, prints the key
// of the .gitconfig in the folder HomeOf names for that environment, and of no other home there; and
// where HomeOf names none it prints none of theirs. Each home of an environment holds a key of its own. Planted
// failure: USERPROFILE before HOME, on Windows.
//
// What it costs when this fails: HomeOf's order is not git's, and the caller's git reads another
// configuration than the person's own.
func TestHomeOfNamesTheHomeTheRealGitReads(t *testing.T) {
	t.Parallel()
	home, second := plantedHome(t), plantedHome(t)
	cases := slices.Concat([]struct {
		name string
		add  []string
	}{
		{"HOME", []string{"HOME=" + home}},
		{"HOME twice", []string{"HOME=" + home, "HOME=" + second}},
		{"HOME not set", nil},
	}, systemGitHomes(t))
	for _, c := range cases {
		environ := gitenv.Env(os.Environ(), c.add...)
		want := ""
		dir, err := gitenv.HomeOf(environ)
		switch {
		case err == nil:
			want = "probe.home=" + filepath.Base(dir)
		case !errors.Is(err, gitenv.ErrNoHome):
			t.Errorf("%s: HomeOf: %v", c.name, err)
			continue
		}
		out, gitErr := gitIn(t, environ, "config", "--global", "--list")
		if want != "" && (gitErr != nil || out != want) {
			t.Errorf("%s: HomeOf names %q, and git prints %q, %v, want %q", c.name, dir, out, gitErr, want)
		}
		if want == "" && strings.Contains(out, "probe.home=") {
			t.Errorf("%s: HomeOf names no home, and git prints %q", c.name, out)
		}
	}
}

// plantedHome is a folder with a .gitconfig that holds the folder's own name, which no other has.
func plantedHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(t.TempDir(), "home") //nolint:usetesting // a name no other home of the test has: TempDir's last part is a number each test counts from 001
	if err != nil {
		t.Fatal(err)
	}
	plant(t, dir, ".gitconfig", "[probe]\n\thome = "+filepath.Base(dir)+"\n")
	return dir
}
