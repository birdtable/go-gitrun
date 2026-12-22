package gitrun

import "context"

// TopLevel answers the top folder of the work tree dir is in, dir itself or a folder above it, as
// git rev-parse --show-toplevel names it: absolute, clean and in this system's form, C:\src\x on
// Windows where git prints C:/src/x, so it is a root every method takes. git resolves links in it,
// so it need not start as dir does. In a linked work tree it is that tree's top, not the main one's.
//
// A folder git reads no repository at is a *NotReady, NoRepository: none is there, a bare one is,
// one another user owns, or one of a format git does not know. So NoRepository does not say the
// folder is free to make one in: a repository git will not read may be there or above. A folder
// inside a git dir, or one whose core.worktree names another folder, is a *NotReady,
// OutsideWorkTree, as for Status; so is a bare repository on a git before 2.38, which has no
// safe.bareRepository.
//
// A repository whose configuration git cannot parse is a *Failed, never NoRepository: where git
// exits 128, TopLevel asks git config for the scopes it reads, as Programs does, and that read fails
// there too. A git before 2.26 lists no scopes, so there no repository is a *Failed as well.
//
// It reads no object, so a partial clone on any git has a top.
func (g *Git) TopLevel(ctx context.Context, dir string) (string, error) {
	s, err := g.open(ctx, dir, false)
	if err != nil {
		return "", err
	}
	top, err := s.inWorkTree(ctx)
	if isExit(err, 128) && s.readsNone(ctx) {
		return "", &NotReady{Reason: NoRepository}
	}
	if err != nil {
		return "", err
	}
	return printedPath(top)
}

// readsNone is whether git's list of its configuration at the root holds no row of the local scope,
// so git read no repository's there (Programs); false where the list fails or is not one git prints.
func (s *session) readsNone(ctx context.Context) bool {
	out, err := s.run(ctx, verbPrograms(), Input{})
	if err != nil {
		return false
	}
	_, local, err := parsePrograms(out)
	return err == nil && !local
}
