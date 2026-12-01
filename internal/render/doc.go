// Package render writes command results. Results and JSON envelopes go to
// stdout; human diagnostics go to stderr. Every JSON document is one line of
// deterministic json/v2 output, so the same input always yields the same bytes.
package render
