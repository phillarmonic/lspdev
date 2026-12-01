// Package transport opens the byte stream lspdev speaks LSP over.
//
// Four modes produce the same Link: Stdio launches the server and uses its
// stdin and stdout, TCPConnect dials a server that is already listening (or
// one it launches), TCPListen listens on a free port and passes it to the
// server through a {port} placeholder in argv, and Pipe connects to a
// server running in the same process. A Link hands its stream to
// jsonrpc.NewConn and owns the shutdown of whatever sits behind it.
package transport
