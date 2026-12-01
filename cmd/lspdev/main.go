// Command lspdev drives Language Server Protocol servers and checks them
// against the LSP specification.
package main

import (
	"os"

	"github.com/phillarmonic/lspdev/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args, os.Stdout, os.Stderr))
}
