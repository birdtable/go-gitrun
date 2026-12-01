// Package gittest is a planted gitenv/gittest: its one import of the module that the row does not allow is red,
// and so is go-files but its filestest, which gittest alone imports beside gitrun.
package gittest

import (
	_ "github.com/birdtable/go-files/confine" // want files-gittest
	_ "github.com/birdtable/go-files/filestest"
	_ "github.com/birdtable/go-gitrun/gitenv"
	_ "github.com/birdtable/go-proc/proc" // want layers-gitenv/gittest
)
