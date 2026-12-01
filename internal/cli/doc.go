// Package cli parses lspdev argv, dispatches to one registered command, and
// maps the outcome to an exit class. Each command lives in its own
// cmd_<name>.go file and registers itself from init, so adding a command never
// edits a shared list.
package cli
