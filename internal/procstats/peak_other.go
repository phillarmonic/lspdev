//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !dragonfly

package procstats

import "os"

// peak reports nothing: Windows keeps the peak working set only while a
// process handle is open, and the exit state does not carry it.
func peak(*os.ProcessState) (uint64, bool) { return 0, false }
