// Package process supervises language server child processes.
//
// It owns argv resolution (never through a shell), environment merge, the
// stdin/stdout byte pipes, a bounded ring buffer of the child's stderr tail,
// and shutdown escalation: close stdin, wait a grace period, interrupt, wait
// again, then kill. The child runs in its own process group on Unix and in
// a kill-on-close job object on Windows, so grandchildren die with it. The
// package never parses stdout; framing belongs to internal/jsonrpc.
package process
