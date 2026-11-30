package gitrun_test

import (
	_ "github.com/birdtable/go-gitrun/gitenv"
	_ "github.com/birdtable/go-gitrun/gitenv/gittest"
	_ "github.com/birdtable/go-gitrun/gitrun"
	_ "github.com/birdtable/go-proc/load" // want layers-gitrun-tests
	_ "github.com/birdtable/go-proc/proc"
)
