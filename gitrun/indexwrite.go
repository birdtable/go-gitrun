package gitrun

import "context"

// writesIndex is whether v, a Writes verb, writes an index: update-index, read-tree, write-tree,
// merge, and worktree add, which writes the new work tree's. Snapshot's stash create and
// WorkDiffers' diff write one too, and read the filters themselves before they start. git reads
// each racily clean entry's file again when it writes an index, through the filter an attribute
// names, so each of them can run a filter whatever its words are.
func writesIndex(v Verb) bool {
	i, _ := configPairs(v.Args, len(v.Transports) > 0)
	if i >= len(v.Args) {
		return false
	}
	switch v.Args[i].word {
	case "update-index", "read-tree", "write-tree", "merge":
		return true
	case "worktree":
		return i+1 < len(v.Args) && v.Args[i+1] == Word("add")
	}
	return false
}

// filtersOff is nil when the repository's own configuration (local or worktree scope), read
// every time as v's run reads it (its Bare, home and account), defines no clean, smudge or process
// filter, the read Programs runs; otherwise a *NotReady, FilterConfig, Found the key, as for
// Status. Nothing read reaches argv. A filter only the global or system scope defines is the
// user's own, as for Status.
func (g *Git) filtersOff(ctx context.Context, path, dir string, v Verb, in Input) error {
	read := verbPrograms()
	read.Bare, read.NoAccount, read.NoHome = v.Bare, v.NoAccount, v.NoHome
	rest, err := fill(read, nil)
	if err != nil {
		return err
	}
	out, err := g.start(ctx, path, dir, read, Input{Home: in.Home, Env: in.Env}, argv(read, Input{}, rest, false))
	if err != nil {
		return answer("git config could not be read", err)
	}
	set, _, err := parsePrograms(out)
	if err != nil {
		return &Failed{What: "git config printed what it does not print", Err: err}
	}
	return defined(set, true, filterRows()...)
}

// filterRows is the key table's rows of a filter a repository can define.
func filterRows() []string {
	return []string{"filter.<driver>.clean", "filter.<driver>.smudge", "filter.<driver>.process"}
}
