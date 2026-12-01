// Command lablsp is the lab language server lspdev tests itself against,
// served over stdio. The server itself is package lab, so tests can also
// run it in process.
package main

import (
	"context"
	"os"

	"github.com/phillarmonic/lspdev/testdata/servers/lablsp/lab"
)

func main() {
	os.Exit(lab.Run(context.Background(), os.Args[1:], stdio{}, os.Stdout, os.Stderr))
}

// stdio joins stdin and stdout into one stream.
type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return os.Stdin.Close() }
