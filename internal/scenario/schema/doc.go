// Package schema loads and validates version 1 lspdev scenario suites:
// YAML or JSON documents that name a server, a workspace, and cases of
// steps with assertions. It is a document model, not a workflow engine:
// there are no loops, conditionals, or shell commands, and an invalid
// suite never runs.
package schema
