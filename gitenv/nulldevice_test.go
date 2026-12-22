package gitenv_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
)

// A file at dev/null below the root of the repository's drive is not what git reads for the null
// device: NoGlobalConfig's GIT_CONFIG_GLOBAL reads no configuration from it, and GIT_GRAFT_FILE at
// os.DevNull, as gitrun sets it, no graft. The controls name the file by its own path, and git reads
// it as each. On Linux and macOS the root is a folder of the test's own.
//
// What it costs when this fails: a file at a drive's root is the global configuration of a git that
// is to read none, or gives a commit other parents.
func TestAPlantedDevNullFileIsNoConfigurationAndNoGraft(t *testing.T) {
	t.Parallel()
	root := driveRoot(t)
	dir, file := filepath.Join(root, "repo"), filepath.Join(root, "dev", "null")
	setup(t, "init", "-q", "-b", "main", dir)
	for _, m := range []string{"one", "two"} {
		if out, err := gitIn(t, gitenv.Env(os.Environ(), who()...), "-C", dir, "commit", "-q", "--allow-empty", "-m", m); err != nil {
			t.Fatalf("git commit: %v\n%s", err, out)
		}
	}
	head, err := gitIn(t, gitenv.Env(os.Environ()), "-C", dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	config := []string{"-C", dir, "config", "--default", "none", "--get", "probe.key"}
	count := []string{"-C", dir, "-c", "advice.graftFileDeprecated=false", "rev-list", "--count", "HEAD"}
	ran := 0
	for _, tc := range []struct {
		name, holds, add string
		args             []string
		want             string
	}{
		{"the file as the configuration", "[probe]\n\tkey = planted\n", "GIT_CONFIG_GLOBAL=" + file, config, "planted"},
		{"NoGlobalConfig", "[probe]\n\tkey = planted\n", gitenv.NoGlobalConfig()[0], config, "none"},
		{"the file as the grafts", strings.TrimSpace(head) + "\n", "GIT_GRAFT_FILE=" + file, count, "1"},
		{"the null device as the grafts", strings.TrimSpace(head) + "\n", "GIT_GRAFT_FILE=" + os.DevNull, count, "2"},
	} {
		ran++
		if err := os.WriteFile(file, []byte(tc.holds), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := gitIn(t, gitenv.Env(os.Environ(), tc.add), tc.args...)
		if err != nil || strings.TrimSpace(out) != tc.want {
			t.Errorf("%s: git answered %q, %v, want %q", tc.name, out, err, tc.want)
		}
	}
	if ran != 4 {
		t.Fatalf("ran %d of 4 cases", ran)
	}
}
