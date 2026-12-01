// Package shape checks raw JSON against a metaModel type and reports every
// mismatch as a violation addressed by a JSON Pointer. It reads the JSON
// token by token and never decodes into Go structs, so it sees exactly what
// the peer sent: extra members, nulls, out-of-range numbers, and values no
// generated type could hold.
package shape
