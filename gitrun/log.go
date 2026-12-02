package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
)

// LogEntry is one commit as Log answers it.
type LogEntry struct {
	// ID is the commit's object name.
	ID string
	// Parents is the object names of its parents, in the commit's order: none for a root commit,
	// two or more for a merge.
	Parents []string
	// Author and Committer are the commit's header's, as stored.
	Author, Committer Person
	// Message is the bytes after the header's blank line, as stored, as Message's Text is.
	Message string
}

// Person is a name and an address as a commit's header stores them: no mailmap applied and
// nothing cleaned, so a control character the commit holds is answered.
type Person struct {
	// Name is the text before the address, with the one space git writes before it taken off.
	Name string
	// Email is the text between the address's < and >.
	Email string
}

// Log answers each commit of head that base lacks, as git log base..head walks them, each after
// its parents: its parents, its author and committer, and its message, each read from the
// commit's object as stored. A base of "" is the whole history of head. base and head are each a
// full object name, never a ref name or an option, and each names a commit of the repository by
// exactly that name, or it is ErrBadRev. No mailmap applies, and the stored objects are read,
// never a replacement refs/replace/ names. A commit whose header names an encoding other than
// UTF-8, or whose message holds a NUL, is ErrHidden naming it; in a shallow clone, a *NotReady. A
// range past the cap is a *Failed, never cut. None is an empty list.
func (g *Git) Log(ctx context.Context, root, base, head string) ([]LogEntry, error) {
	h, err := fullName(head)
	if err != nil {
		return nil, err
	}
	ends := []Value{h}
	if base != "" {
		b, err := fullName(base)
		if err != nil {
			return nil, err
		}
		ends = append(ends, b)
	}
	s, err := g.open(ctx, root, true)
	if err != nil {
		return nil, err
	}
	if err := s.notShallow(ctx); err != nil {
		return nil, err
	}
	for _, v := range ends {
		if err := s.isCommit(ctx, v); err != nil {
			return nil, err
		}
	}
	walk := verbCommitsBetween()
	if base == "" {
		walk = verbCommitsFrom()
	}
	out, err := s.run(ctx, walk, Input{}, ends...)
	if err != nil {
		return nil, s.lacking(ctx, "git rev-list failed", err)
	}
	commits, err := parseParents(out)
	if err != nil {
		return nil, &Failed{What: "git rev-list printed what it does not print", Err: err}
	}
	if len(commits) == 0 {
		return []LogEntry{}, nil
	}
	ids := make([]string, len(commits))
	var names strings.Builder
	for i, c := range commits {
		ids[i] = c.ID
		names.WriteString(c.ID + "\n")
	}
	raw, err := s.run(ctx, verbCommits(), Input{Stdin: []byte(names.String())})
	if err != nil {
		return nil, s.lacking(ctx, "git cat-file failed", err)
	}
	objs, err := catCommits(raw, ids)
	if err != nil {
		return nil, &Failed{What: "git cat-file printed what it does not print", Err: err}
	}
	return logEntries(commits, objs)
}

// logEntries is Log's entry of each of commits, read from objs, each commit's object in the same
// order.
func logEntries(commits []Commit, objs [][]byte) ([]LogEntry, error) {
	entries := make([]LogEntry, len(commits))
	for i, c := range commits {
		msg, err := stored(objs[i])
		if err != nil {
			return nil, fmt.Errorf("%w: the commit %s: %w", errHidden, c.ID, err)
		}
		author, committer, err := parseIdents(objs[i])
		if err != nil {
			return nil, &Failed{What: "a commit's header is not what git writes", Err: fmt.Errorf("the commit %s: %w", c.ID, err)}
		}
		entries[i] = LogEntry{ID: c.ID, Parents: c.Parents, Author: author, Committer: committer, Message: msg}
	}
	return entries, nil
}

// parseIdents reads a commit object's author and committer: each the header's first line of its
// name, as git reads it. One missing, or one with no address, is an error.
func parseIdents(obj []byte) (Person, Person, error) {
	head, _, _ := bytes.Cut(obj, []byte("\n\n"))
	found := map[string]Person{}
	for line := range bytes.SplitSeq(head, []byte("\n")) {
		name, rest, ok := bytes.Cut(line, []byte(" "))
		key := string(name)
		if _, seen := found[key]; !ok || seen || (key != "author" && key != "committer") {
			continue
		}
		p, err := parsePerson(rest)
		if err != nil {
			return Person{}, Person{}, fmt.Errorf("its %s line: %w", key, err)
		}
		found[key] = p
	}
	author, a := found["author"]
	committer, c := found["committer"]
	if !a || !c {
		return Person{}, Person{}, errors.New("it has no author or no committer line")
	}
	return author, committer, nil
}

// parsePerson reads an ident line's value, "<name> <<email>> <time> <zone>", as git splits it: the
// address is between the first < and the > after it, and the name is the text before the <, with
// one space before it taken off.
func parsePerson(v []byte) (Person, error) {
	lt := bytes.IndexByte(v, '<')
	if lt < 0 {
		return Person{}, errors.New("an ident line has no <")
	}
	gt := bytes.IndexByte(v[lt+1:], '>')
	if gt < 0 {
		return Person{}, errors.New("an ident line's address has no >")
	}
	return Person{Name: string(bytes.TrimSuffix(v[:lt], []byte(" "))), Email: string(v[lt+1 : lt+1+gt])}, nil
}
