// Package lspdevtest runs lspdev scenario suites and conformance checks
// from go test, so a language server written in Go can lock its
// behaviour in ordinary tests:
//
//	func TestServer(t *testing.T) {
//		lspdevtest.Run(t, "testdata/suites/*.yaml",
//			lspdevtest.InProcess(func(r io.Reader, w io.Writer) error {
//				return myserver.New(r, w).Serve()
//			}))
//	}
//
// Every case of every suite, in every client profile and LSP version it
// runs as, becomes its own subtest, and a failure is reported with the
// assertion, the diff, and the conformance rule it broke. Check runs the
// zero-authoring probe battery of lspdev check the same way.
//
// The server is chosen with Command, InProcess, or TCP. Without one, each
// suite runs against the target it names itself.
package lspdevtest
