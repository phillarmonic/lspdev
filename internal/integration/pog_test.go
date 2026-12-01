//go:build integration

package integration

import (
	"testing"

	"github.com/phillarmonic/lspdev/lspdevtest"
)

func TestPogLanguageServer(t *testing.T) {
	dir := checkout(t, "LSPDEV_POG_DIR", "repos/pog/pog")
	bin := build(t, dir, "./cmd/pog", "pog")
	lspdevtest.Run(t, "../../testdata/dogfood/pog", lspdevtest.Command(bin, "--lsp"))
}
