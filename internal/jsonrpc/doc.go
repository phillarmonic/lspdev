// Package jsonrpc implements the LSP base protocol: Content-Length framing
// and JSON-RPC 2.0 messages over a byte stream.
//
// The framer is strict but not silent. Anything a lenient client would
// paper over, such as an LF-only header separator, a wrong Content-Length,
// or invalid UTF-8, is recorded as an Anomaly with the stream offset where
// it happened, so conformance rules can cite it. Conn adds request
// correlation, $/cancelRequest, per-request deadlines, and a tap that shows
// every frame to observers.
package jsonrpc
