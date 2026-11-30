package cli

import (
	"fmt"
	"log"
	"os"

	"github.com/Emmanuelmelvin/rest-in-peace/internal/lsp"
)

// runLSP serves the Language Server Protocol on stdin and stdout
// (Requirement 17.7). Editors start it; it is not meant to be run by hand.
// Its own errors go to stderr, which editors show in their output panel.
func runLSP(args []string) int {
	for _, a := range args {
		if a == "--stdio" {
			continue // editors often pass it; stdio is the only transport
		}
		fmt.Fprintf(os.Stderr, "?SYNTAX ERROR — rip lsp takes no arguments, got %q\n", a)
		return 2
	}
	logger := log.New(os.Stderr, "rip lsp: ", log.LstdFlags)
	if err := lsp.Run(os.Stdin, os.Stdout, lsp.Options{Log: logger, Version: version()}); err != nil {
		logger.Print(err)
		return 1
	}
	return 0
}
