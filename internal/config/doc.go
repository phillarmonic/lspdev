// Package config reads lspdev.toml: named server profiles that say how to
// launch or reach a language server and how lspdev should talk to it.
//
// The file format is the small subset of TOML that mcpdev also reads:
// top-level keys, [profiles.NAME] and [profiles.NAME.env] tables, and
// string, array-of-string, integer, and boolean values. Strings are basic
// ("...") or literal ('...'); literal strings make inline JSON readable.
package config
