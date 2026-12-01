// Command reqgen regenerates the requirement catalogs in
// internal/spec/requirements from an upstream language-server-protocol
// checkout. Run it through `go generate ./internal/spec` with
// LSPDEV_SPEC_ROOT set to the checkout.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/phillarmonic/lspdev/internal/metamodel/data"
	"github.com/phillarmonic/lspdev/internal/spec"
	"github.com/phillarmonic/lspdev/internal/spec/extract"
)

func main() {
	root := flag.String("spec-root", "", "path to a language-server-protocol checkout")
	out := flag.String("out", "requirements", "output directory")
	flag.Parse()
	if err := run(*root, *out); err != nil {
		fmt.Fprintln(os.Stderr, "reqgen:", err)
		os.Exit(1)
	}
}

func run(root, out string) error {
	if root == "" {
		return errors.New("-spec-root is required (set LSPDEV_SPEC_ROOT for go generate)")
	}
	commit, err := headCommit(root)
	if err != nil {
		return err
	}
	if commit != data.UpstreamCommit {
		return fmt.Errorf("checkout is at %s, but the vendored metaModels come from %s; check out that commit first", commit, data.UpstreamCommit)
	}
	src := spec.Source{Repository: data.UpstreamRepository, Commit: commit, License: "CC-BY-4.0"}
	fsys := os.DirFS(root)
	for _, v := range data.Versions() {
		c, err := extract.Build(fsys, extract.Options{Version: v, Source: src})
		if err != nil {
			return err
		}
		b, err := extract.Marshal(c)
		if err != nil {
			return err
		}
		// #nosec G306 -- generated source file committed to the repository.
		if err := os.WriteFile(filepath.Join(out, v+".json"), b, 0o644); err != nil {
			return err
		}
		fmt.Printf("%s: %d requirements\n", v, len(c.Requirements))
	}
	return nil
}

func headCommit(root string) (string, error) {
	// #nosec G204 -- fixed git argv; root is the developer-supplied checkout path.
	b, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", fmt.Errorf("read commit of %s: %w", root, err)
	}
	return strings.TrimSpace(string(b)), nil
}
