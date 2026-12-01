// Command trapgit is a stand-in git with one step of its own, trap: from that step on, a SIGTERM has
// it write "term" to the step's argument, a path, and exit 0, as a git that removes its locks does.
package main

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/birdtable/go-testkit/fake"
)

func main() {
	fake.Main(map[string]func(string, []string) (int, bool){"trap": trap})
}

// trap has a SIGTERM write "term" to mark and end the stand-in with 0, and goes on with the next step.
func trap(mark string, _ []string) (int, bool) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGTERM)
	go func() {
		<-c
		if err := os.WriteFile(mark, []byte("term"), 0o600); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}()
	return 0, false
}
