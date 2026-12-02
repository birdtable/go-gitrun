package gitrun

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestArchiveWritesTheCommitsTree: Archive of HEAD writes a tar whose regular files, by name and
// bytes, are Files' and Blobs' of HEAD, in a repository whose configuration sets tar.tar.command
// and whose core.hooksPath and .git/hooks hold reference-transaction and post-index-change. A
// smudge or process filter the repository's own configuration defines, and a smudge filter the
// account's defines under WithHome, for the driver the commit's .gitattributes names, are each a
// *NotReady, FilterConfig; a root below the top is a *NotReady, BelowTop. A commit whose
// .gitattributes gives a.txt export-subst, a.txt holding %G?, with a PGP signature no key made,
// is answered with gpg.program set. A cap of 10 bytes is a *Failed matching ErrPastCap, with no
// more than 10 bytes written. A commit that starts with -, a
// nil writer and a cap of 0 or past 64 MiB are an ErrValue and start nothing; a commit naming
// nothing is a *Missing. No answer leaves a mark.
//
// What it costs when this fails: a hatch check that reads a cloned repository's commit as a tar
// runs a filter, an archive program, a signature program or a hook the repository names, or holds
// a tar past the cap its caller set.
func TestArchiveWritesTheCommitsTree(t *testing.T) {
	t.Parallel()
	g := newGit(t, gittest.GitPath(t), &runs{})

	t.Run("the commit's files, with tar.tar.command", func(t *testing.T) {
		t.Parallel()
		repo, prog, mark := planted(t)
		writeFile(t, filepath.Join(repo, "d", "b.txt"), "b\x00\xff\n", 0o600)
		hostGit(t, repo, "add", "d/b.txt")
		hostGit(t, repo, "commit", "-q", "-m", "a folder")
		appendConfig(t, repo, "[tar \"tar\"]\n\tcommand = "+slash(prog)+"\n")
		hooks := t.TempDir()
		plantConfig(t, repo, hooks)
		plantHooks(t, hooks, mark)
		plantHooks(t, filepath.Join(repo, ".git", "hooks"), mark)
		var buf bytes.Buffer
		err := g.Archive(t.Context(), repo, "HEAD", &buf, maxStream)
		noMark(t, "Archive, with tar.tar.command", mark, err)
		if err != nil {
			t.Fatalf("Archive of HEAD: %v", err)
		}
		files, err := g.Files(t.Context(), repo, "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Path
		}
		blobs, err := g.Blobs(t.Context(), repo, "HEAD", paths)
		if err != nil {
			t.Fatal(err)
		}
		want := make(map[string]string, len(paths))
		for i, p := range paths {
			want[p] = string(blobs[i])
		}
		got := untar(t, buf.Bytes())
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("Archive of HEAD holds %q, want Files' and Blobs' %q", got, want)
		}
	})

	for _, key := range []string{"smudge", "process"} {
		t.Run("a local "+key+" filter", func(t *testing.T) {
			t.Parallel()
			repo, prog, mark := attributed(t, "* filter=x\n")
			appendConfig(t, repo, "[filter \"x\"]\n\t"+key+" = "+slash(prog)+"\n")
			var buf bytes.Buffer
			err := g.Archive(t.Context(), repo, "HEAD", &buf, maxStream)
			noMark(t, "Archive, a local "+key+" filter", mark, err)
			if !isNotReady(err, FilterConfig) || buf.Len() != 0 {
				t.Errorf("Archive, a local %s filter: %v, %d bytes, want a *NotReady, FilterConfig, and none", key, err, buf.Len())
			}
		})
	}

	t.Run("the account's smudge filter, under WithHome", func(t *testing.T) {
		t.Parallel()
		repo, prog, mark := attributed(t, "* filter=x\n")
		home := t.TempDir()
		writeFile(t, filepath.Join(home, ".gitconfig"), "[filter \"x\"]\n\tsmudge = "+slash(prog)+"\n", 0o600)
		homed := newGit(t, gittest.GitPath(t), &runs{}, WithHome(home))
		var buf bytes.Buffer
		err := homed.Archive(t.Context(), repo, "HEAD", &buf, maxStream)
		noMark(t, "Archive, the account's smudge filter", mark, err)
		if !isNotReady(err, FilterConfig) || buf.Len() != 0 {
			t.Errorf("Archive, the account's smudge filter under WithHome: %v, %d bytes, want a *NotReady, FilterConfig, and none", err, buf.Len())
		}
	})

	t.Run("export-subst's %G? on a signed commit", func(t *testing.T) {
		t.Parallel()
		repo, prog, mark := attributed(t, "a.txt export-subst\n")
		writeFile(t, filepath.Join(repo, "a.txt"), "$Format:%G?$\n", 0o600)
		hostGit(t, repo, "add", "a.txt")
		hostGit(t, repo, "commit", "-q", "-m", "a signature check")
		appendConfig(t, repo, fmt.Sprintf("[gpg]\n\tprogram = %[1]s\n[gpg \"openpgp\"]\n\tprogram = %[1]s\n", slash(prog)))
		id := signedCommit(t, g, repo)
		var buf bytes.Buffer
		err := g.Archive(t.Context(), repo, id, &buf, maxStream)
		noMark(t, "Archive, export-subst's %G?", mark, err)
		if err != nil {
			t.Errorf("Archive of a signed commit with export-subst: %v, want a tar", err)
		}
	})

	t.Run("past the cap", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		var buf bytes.Buffer
		err := g.Archive(t.Context(), repo, "HEAD", &buf, 10)
		if _, ok := errors.AsType[*Failed](err); !ok || !errors.Is(err, ErrPastCap) || buf.Len() > 10 {
			t.Errorf("Archive under a cap of 10: %v, %d bytes, want a *Failed matching ErrPastCap and at most 10", err, buf.Len())
		}
	})

	t.Run("a root below the top", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"d/a.txt": "a\n"}, nil)
		var buf bytes.Buffer
		err := g.Archive(t.Context(), filepath.Join(repo, "d"), "HEAD", &buf, maxStream)
		if !isNotReady(err, BelowTop) || buf.Len() != 0 {
			t.Errorf("Archive below the top: %v, %d bytes, want a *NotReady, BelowTop, and none", err, buf.Len())
		}
	})

	t.Run("a commit naming nothing", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		err := g.Archive(t.Context(), repo, "nosuch", io.Discard, maxStream)
		if _, ok := errors.AsType[*Missing](err); !ok {
			t.Errorf("Archive of nosuch: %v, want a *Missing", err)
		}
	})

	t.Run("a dash, no writer or a cap out of range", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Repo(t, map[string]string{"a.txt": "a\n"}, nil)
		logPath, log := logged(t)
		none := &runs{}
		lg := newGit(t, logPath, none)
		for _, c := range []struct {
			what   string
			commit string
			w      io.Writer
			limit  int64
		}{
			{"a commit of -x", "-x", io.Discard, maxStream},
			{"a nil writer", "HEAD", nil, maxStream},
			{"a cap of 0", "HEAD", io.Discard, 0},
			{"a cap past 64 MiB", "HEAD", io.Discard, maxStream + 1},
		} {
			if err := lg.Archive(t.Context(), repo, c.commit, c.w, c.limit); !errors.Is(err, ErrValue) {
				t.Errorf("Archive, %s: %v, want ErrValue", c.what, err)
			}
		}
		startedNothing(t, "Archive handed a dash, no writer or a cap out of range", log, none)
	})
}

// attributed is planted's repository with a commit of .gitattributes holding attrs on top.
func attributed(t *testing.T, attrs string) (repo, prog, mark string) {
	t.Helper()
	repo, prog, mark = planted(t)
	writeFile(t, filepath.Join(repo, ".gitattributes"), attrs, 0o600)
	hostGit(t, repo, "add", ".gitattributes")
	hostGit(t, repo, "commit", "-q", "-m", "attributes")
	return repo, prog, mark
}

// untar is the regular files of the tar b, each name's bytes.
func untar(t *testing.T, b []byte) map[string]string {
	t.Helper()
	got := map[string]string{}
	r := tar.NewReader(bytes.NewReader(b))
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return got
		}
		if err != nil {
			t.Fatalf("reading the tar: %v", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		body, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("reading %q from the tar: %v", h.Name, err)
		}
		got[h.Name] = string(body)
	}
}
