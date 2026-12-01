// Command protogen writes the generated files of one protocol version
// package. Run it through `go generate ./internal/protocol/...`.
package main

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/phillarmonic/lspdev/internal/metamodel"
	"github.com/phillarmonic/lspdev/internal/metamodel/gen"
)

func main() {
	version := flag.String("version", "", "LSP specification version, such as 3.17")
	pkg := flag.String("package", "", "Go package name of the output")
	out := flag.String("out", ".", "output directory")
	flag.Parse()
	if err := run(*version, *pkg, *out); err != nil {
		fmt.Fprintln(os.Stderr, "protogen:", err)
		os.Exit(1)
	}
}

func run(version, pkg, out string) error {
	if version == "" || pkg == "" {
		return errors.New("-version and -package are required")
	}
	m, err := metamodel.Load(version)
	if err != nil {
		return err
	}
	files, err := gen.Generate(m, pkg, version)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := os.WriteFile(filepath.Join(out, name), files[name], 0o600); err != nil {
			return err
		}
	}
	return nil
}
