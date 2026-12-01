// Package integration dogfoods lspdev against real language servers that
// live outside this repository. Its tests carry the integration build tag
// (run them with xdrun integration), and each one skips when its server's
// source checkout is missing.
package integration
