package helper

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

// hideCmd keeps a console window from flashing up when the helper runs the AI engine.
func hideCmd(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// hasNvidia: the NVIDIA driver puts nvcuda.dll in System32; with it the AI runs on the graphics card.
func hasNvidia() bool {
	sys := os.Getenv("SystemRoot")
	if sys == "" {
		sys = `C:\Windows`
	}
	_, err := os.Stat(filepath.Join(sys, "System32", "nvcuda.dll"))
	return err == nil
}

var (
	k32          = syscall.NewLazyDLL("kernel32.dll")
	pCreateJob   = k32.NewProc("CreateJobObjectW")
	pSetJobInfo  = k32.NewProc("SetInformationJobObject")
	pAssignJob   = k32.NewProc("AssignProcessToJobObject")
	pOpenProcess = k32.NewProc("OpenProcess")
	jobOnce      sync.Once
	jobHandle    uintptr
)

// tieToApp makes Windows close the AI engine when the helper closes, even after a crash, so it never keeps
// holding graphics card memory on its own.
func tieToApp(c *exec.Cmd) {
	jobOnce.Do(func() {
		h, _, _ := pCreateJob.Call(0, 0)
		if h == 0 {
			return
		}
		var info [144]byte                             // JOBOBJECT_EXTENDED_LIMIT_INFORMATION (x64)
		*(*uint32)(unsafe.Pointer(&info[16])) = 0x2000 // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		if r, _, _ := pSetJobInfo.Call(h, 9, uintptr(unsafe.Pointer(&info[0])), uintptr(len(info))); r == 0 {
			return
		}
		jobHandle = h
	})
	if jobHandle == 0 || c.Process == nil {
		return
	}
	ph, _, _ := pOpenProcess.Call(0x0100|0x0001, 0, uintptr(c.Process.Pid))
	if ph != 0 {
		pAssignJob.Call(jobHandle, ph)
		syscall.CloseHandle(syscall.Handle(ph))
	}
}
