// Package lab is the lab language server lspdev tests itself against.
//
// With no flags it is a well-behaved LSP 3.17 server for the toy "lab"
// language (see lang.go). Each --fault flag makes it break one named rule
// on purpose, so every conformance rule can be shown to catch exactly the
// fault it is meant to. --list-faults prints the registry. The lablsp
// command serves it over stdio; tests can serve it in process.
package lab

import (
	"context"
	"flag"
	"fmt"
	"io"
)

// Run parses args and serves the stream until it closes or ctx ends,
// returning the process exit code.
func Run(ctx context.Context, args []string, stream io.ReadWriteCloser, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("lablsp", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var faults faultList
	flags.Var(&faults, "fault", "enable a named fault (repeatable)")
	list := flags.Bool("list-faults", false, "print the known faults and exit")
	// Clients often pass --stdio; it is the only transport, so accept it.
	flags.Bool("stdio", true, "serve over stdin and stdout (the default and only transport)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *list {
		for _, name := range knownFaults() {
			_, _ = fmt.Fprintf(stdout, "%s\t%s\n", name, registry[name].summary)
		}
		return 0
	}
	fs, err := parseFaults(faults)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "lablsp:", err)
		return 2
	}
	return newServer(fs, stderr).serve(ctx, stream)
}
