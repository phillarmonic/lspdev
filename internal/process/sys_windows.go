//go:build windows

package process

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

// Job object constants from winnt.h.
const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x2000
	processSetQuota                   = 0x0100
	processTerminate                  = 0x0001
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
)

var errNoInterrupt = errors.New("process: windows has no console interrupt for a detached child")

// The three structs below mirror winnt.h byte for byte; their field order
// is the C layout and must never be realigned.

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type basicLimitInformation struct { //nolint:govet // fieldalignment: C layout of JOBOBJECT_BASIC_LIMIT_INFORMATION
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type extendedLimitInformation struct {
	BasicLimitInformation basicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// sysState holds the kill-on-close job object the child runs in.
type sysState struct {
	mu  sync.Mutex
	job syscall.Handle
}

// prepare gives the child its own process group, the Windows analogue of
// Setpgid, so console signals aimed at lspdev do not reach it.
func (*sysState) prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// attach places the child in a job object that kills every process in it
// when the job is terminated or its last handle closes.
func (s *sysState) attach(p *os.Process) error {
	job, _, err := procCreateJobObjectW.Call(0, 0)
	if job == 0 {
		return err
	}
	var info extendedLimitInformation
	info.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	ok, _, err := procSetInformationJobObject.Call(job, jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)) //nolint:gosec // G103: Windows reads this fixed C-layout struct during the call.
	if ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return err
	}
	if p.Pid < 0 || uint64(p.Pid) > uint64(^uint32(0)) {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return errors.New("process: PID does not fit a Windows process ID")
	}
	h, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(p.Pid))
	if err != nil {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return err
	}
	defer func() { _ = syscall.CloseHandle(h) }()
	ok, _, err = procAssignProcessToJobObject.Call(job, uintptr(h))
	if ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(job))
		return err
	}
	s.mu.Lock()
	s.job = syscall.Handle(job)
	s.mu.Unlock()
	return nil
}

// release closes the job handle, which also kills anything still in it.
func (s *sysState) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != 0 {
		_ = syscall.CloseHandle(s.job)
		s.job = 0
	}
}

// interrupt is unavailable: a detached child has no console to signal, so
// shutdown escalates straight to killTree.
func (*sysState) interrupt(*os.Process) error { return errNoInterrupt }

// killTree terminates every process in the job.
func (s *sysState) killTree(p *os.Process) error {
	s.mu.Lock()
	job := s.job
	s.mu.Unlock()
	if job != 0 {
		ok, _, err := procTerminateJobObject.Call(uintptr(job), 1)
		if ok == 0 {
			return err
		}
		return nil
	}
	if p == nil {
		return nil
	}
	if err := p.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}
