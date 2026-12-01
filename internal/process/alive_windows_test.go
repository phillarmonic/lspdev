//go:build windows

package process

import "syscall"

const synchronize = 0x00100000

func alive(pid int) bool {
	h, err := syscall.OpenProcess(synchronize, false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = syscall.CloseHandle(h) }()
	ev, _ := syscall.WaitForSingleObject(h, 0)
	return ev != syscall.WAIT_OBJECT_0
}
