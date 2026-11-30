package secondconsumer_test

import (
	_ "github.com/birdtable/go-gitrun/gitenv"
	_ "github.com/birdtable/go-gitrun/gitenv/gittest"
	_ "github.com/birdtable/go-gitrun/internal/example/secondconsumer"
	_ "github.com/birdtable/go-proc/load" // want layers-internal/example/secondconsumer-tests
	_ "github.com/birdtable/go-proc/proc"
)
