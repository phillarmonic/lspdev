// Package client is lspdev's side of an LSP session. A Client owns one
// JSON-RPC connection to a server and walks it through the lifecycle
// (initialize, initialized, shutdown, exit) as an explicit state machine
// that refuses out-of-order steps. It sends the capabilities of a client
// profile, keeps the documents it opened in an in-memory workspace, and
// answers the requests a server sends back: configuration, dynamic
// registration, progress, message prompts, and workspace edits.
//
// Every frame passes a tap that observers can subscribe to, and both
// directions run under pprof labels naming the LSP method.
package client
