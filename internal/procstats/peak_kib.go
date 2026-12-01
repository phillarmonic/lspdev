//go:build linux || freebsd || netbsd || openbsd || dragonfly

package procstats

import (
	"os"
	"syscall"
)

// peak reads ru_maxrss, which these kernels report in KiB.
func peak(st *os.ProcessState) (uint64, bool) {
	ru, ok := st.SysUsage().(*syscall.Rusage)
	if !ok || ru.Maxrss <= 0 {
		return 0, false
	}
	return uint64(ru.Maxrss) * 1024, true // #nosec G115 -- checked positive above
}
