package lspdevtest_test

import (
	"io"
	"testing"

	"github.com/phillarmonic/lspdev/lspdevtest"
)

// A server package tests itself against every suite in testdata, without
// building a binary.
func ExampleRun() {
	var t *testing.T // the test function's t
	lspdevtest.Run(t, "testdata/suites/*.yaml",
		lspdevtest.InProcess(func(r io.Reader, w io.Writer) error {
			return newServer(r, w).Serve() // your server's constructor
		}),
		lspdevtest.WithClientProfile("vscode", "neovim"),
		lspdevtest.WithSpec("3.17", "3.18"),
	)
}

// The same suites, run against a built binary.
func ExampleCommand() {
	var t *testing.T
	lspdevtest.Run(t, "testdata/suites", lspdevtest.Command("./bin/my-server", "--stdio"))
}

// A check needs no suites: it opens the workspace's files and probes
// whatever the server advertises.
func ExampleCheck() {
	var t *testing.T
	lspdevtest.Check(t,
		lspdevtest.Command("./bin/my-server", "--stdio"),
		lspdevtest.WithWorkspace("testdata/examples"),
		lspdevtest.WithFailOn("warning"),
	)
}

type exampleServer struct{}

func newServer(io.Reader, io.Writer) exampleServer { return exampleServer{} }

func (exampleServer) Serve() error { return nil }
