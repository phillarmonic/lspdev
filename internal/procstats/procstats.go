// Package procstats reads how much memory a language server process used.
//
// The figure is the peak resident set size the operating system records
// for a process once it has exited, so it covers the whole session,
// including spikes between samples that polling would miss. Platforms
// that do not record it report false, and lspdev leaves the figure out
// rather than guess.
package procstats

import "os"

// Peak returns the peak resident set size, in bytes, of a process that
// has exited, or false when st is nil or the platform does not record it.
func Peak(st *os.ProcessState) (uint64, bool) {
	if st == nil {
		return 0, false
	}
	return peak(st)
}
