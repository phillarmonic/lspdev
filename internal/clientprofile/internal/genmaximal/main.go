// Command genmaximal writes internal/clientprofile/profiles/maximal.json
// from the metaModel. Run it with go generate ./internal/clientprofile.
package main

import (
	"fmt"
	"os"

	"github.com/phillarmonic/lspdev/internal/clientprofile"
)

func main() {
	b, err := clientprofile.MaximalFile()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "genmaximal:", err)
		os.Exit(1)
	}
	if err := os.WriteFile("profiles/maximal.json", b, 0o644); err != nil { //nolint:gosec // G306: a committed source file, readable like any other
		_, _ = fmt.Fprintln(os.Stderr, "genmaximal:", err)
		os.Exit(1)
	}
}
