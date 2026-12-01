package procstats

import (
	"os"
	"syscall"
)

// peak reads ru_maxrss, which macOS reports in bytes.
func peak(st *os.ProcessState) (uint64, bool) {
	ru, ok := st.SysUsage().(*syscall.Rusage)
	if !ok || ru.Maxrss <= 0 {
		return 0, false
	}
	return uint64(ru.Maxrss), true
}
