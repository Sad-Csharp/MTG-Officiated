//go:build windows

// Package winx wraps the few Windows features Phylactory Helper needs, using only the standard library.
package winx

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	pMessageBox      = user32.NewProc("MessageBoxW")
	pShellExecute    = shell32.NewProc("ShellExecuteW")
	pSHGetFolderPath = shell32.NewProc("SHGetFolderPathW")
	pCoInit          = ole32.NewProc("CoInitializeEx")
	pCoCreate        = ole32.NewProc("CoCreateInstance")
	pRegCreate       = advapi32.NewProc("RegCreateKeyExW")
	pRegOpen         = advapi32.NewProc("RegOpenKeyExW")
	pRegSet          = advapi32.NewProc("RegSetValueExW")
	pRegQuery        = advapi32.NewProc("RegQueryValueExW")
	pRegDelKey       = advapi32.NewProc("RegDeleteKeyW")
	pRegDelVal       = advapi32.NewProc("RegDeleteValueW")
	pRegClose        = advapi32.NewProc("RegCloseKey")
	pOpenFile        = comdlg32.NewProc("GetOpenFileNameW")
)

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// MessageBox shows a box and returns the button pressed (IDOK=1, IDYES=6, IDNO=7).
func MessageBox(title, text string, flags uint32) int {
	r, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), uintptr(flags|0x10000))
	return int(r)
}

func shellExec(verb, file, args string, show int) error {
	var v *uint16
	if verb != "" {
		v = u16(verb)
	}
	var a *uint16
	if args != "" {
		a = u16(args)
	}
	r, _, _ := pShellExecute.Call(0, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(u16(file))), uintptr(unsafe.Pointer(a)), 0, uintptr(show))
	if r <= 32 {
		return syscall.Errno(r)
	}
	return nil
}

// OpenURL opens a web address or a folder with the default program.
func OpenURL(u string) { shellExec("open", u, "", 1) }

// RunElevated runs a program as administrator (Windows asks the person first).
func RunElevated(exe, args string) error { return shellExec("runas", exe, args, 0) }

// SpecialDir returns the real Desktop, Start Menu programs or Startup folder (follows OneDrive redirects).
func SpecialDir(name string) string {
	id := map[string]uintptr{"desktop": 0x10, "programs": 0x2, "startup": 0x7}[name]
	buf := make([]uint16, 520)
	r, _, _ := pSHGetFolderPath.Call(0, id, 0, 0, uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func hidden(cmd *exec.Cmd, flags uint32) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
	return cmd
}

// HideRun runs a program with no window and returns its output.
func HideRun(name string, args ...string) ([]byte, error) {
	return hidden(exec.Command(name, args...), 0x08000000).CombinedOutput()
}

// Detach starts a program that keeps running after this one exits.
func Detach(path string, args ...string) error {
	c := exec.Command(path, args...)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200}
	return c.Start()
}

// KillExe force-closes every running program with this file name. It reports whether any was closed.
func KillExe(name string) bool {
	_, err := HideRun("taskkill.exe", "/F", "/FI", "IMAGENAME eq "+name, "/FI", "PID ne "+strconv.Itoa(os.Getpid()))
	return err == nil
}

// KillPid force-closes a process and everything it started.
func KillPid(pid int) { HideRun("taskkill.exe", "/F", "/T", "/PID", strconv.Itoa(pid)) }

// ---- registry (current user) ----

const hkcu = 0x80000001

func regOpen(sub string, create bool) (uintptr, bool) {
	var h uintptr
	var r uintptr
	if create {
		r, _, _ = pRegCreate.Call(hkcu, uintptr(unsafe.Pointer(u16(sub))), 0, 0, 0, 0xF003F, 0, uintptr(unsafe.Pointer(&h)), 0)
	} else {
		r, _, _ = pRegOpen.Call(hkcu, uintptr(unsafe.Pointer(u16(sub))), 0, 0x20019|0x2, uintptr(unsafe.Pointer(&h)))
	}
	return h, r == 0
}

func RegSetString(sub, name, val string) bool {
	h, ok := regOpen(sub, true)
	if !ok {
		return false
	}
	defer pRegClose.Call(h)
	b := utf16.Encode([]rune(val + "\x00"))
	r, _, _ := pRegSet.Call(h, uintptr(unsafe.Pointer(u16(name))), 0, 1, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)*2))
	return r == 0
}

func RegSetDWord(sub, name string, val uint32) bool {
	h, ok := regOpen(sub, true)
	if !ok {
		return false
	}
	defer pRegClose.Call(h)
	r, _, _ := pRegSet.Call(h, uintptr(unsafe.Pointer(u16(name))), 0, 4, uintptr(unsafe.Pointer(&val)), 4)
	return r == 0
}

func RegGetString(sub, name string) string {
	h, ok := regOpen(sub, false)
	if !ok {
		return ""
	}
	defer pRegClose.Call(h)
	var n uint32 = 2048
	buf := make([]uint16, n/2)
	r, _, _ := pRegQuery.Call(h, uintptr(unsafe.Pointer(u16(name))), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func RegDeleteValue(sub, name string) {
	if h, ok := regOpen(sub, false); ok {
		pRegDelVal.Call(h, uintptr(unsafe.Pointer(u16(name))))
		pRegClose.Call(h)
	}
}

func RegDeleteKey(sub string) { pRegDelKey.Call(hkcu, uintptr(unsafe.Pointer(u16(sub)))) }

// ---- shortcuts (COM) ----

type guid struct {
	a uint32
	b uint16
	c uint16
	d [8]byte
}

var (
	clsidShellLink = guid{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = guid{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = guid{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

func vcall(obj uintptr, idx int, args ...uintptr) uintptr {
	vt := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vt + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// CreateShortcut writes a .lnk file.
func CreateShortcut(lnk, target, args, dir, icon, desc string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pCoInit.Call(0, 2)
	var link uintptr
	hr, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if hr != 0 || link == 0 {
		return syscall.Errno(hr)
	}
	defer vcall(link, 2)
	vcall(link, 20, uintptr(unsafe.Pointer(u16(target))))
	if args != "" {
		vcall(link, 11, uintptr(unsafe.Pointer(u16(args))))
	}
	if dir != "" {
		vcall(link, 9, uintptr(unsafe.Pointer(u16(dir))))
	}
	if desc != "" {
		vcall(link, 7, uintptr(unsafe.Pointer(u16(desc))))
	}
	if icon != "" {
		vcall(link, 17, uintptr(unsafe.Pointer(u16(icon))), 0)
	}
	var pf uintptr
	if r := vcall(link, 0, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&pf))); r != 0 || pf == 0 {
		return syscall.Errno(r)
	}
	defer vcall(pf, 2)
	if r := vcall(pf, 6, uintptr(unsafe.Pointer(u16(lnk))), 1); r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// ---- open-file dialog ----

type openFileName struct {
	StructSize    uint32
	Owner         uintptr
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	Hook          uintptr
	TemplateName  *uint16
	PvReserved    uintptr
	DwReserved    uint32
	FlagsEx       uint32
}

// OpenFileDialog lets the person pick a file. filter is like "Backups (*.zip)\x00*.zip\x00".
func OpenFileDialog(title, initialDir, filter string) string {
	buf := make([]uint16, 1024)
	f := utf16.Encode([]rune(filter + "\x00"))
	o := openFileName{Filter: &f[0], File: &buf[0], MaxFile: 1024, InitialDir: u16(initialDir), Title: u16(title), Flags: 0x00001000 | 0x00000800 | 0x00080000}
	o.StructSize = uint32(unsafe.Sizeof(o))
	if r, _, _ := pOpenFile.Call(uintptr(unsafe.Pointer(&o))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

var (
	kernel32      = syscall.NewLazyDLL("kernel32.dll")
	pOpenClip     = user32.NewProc("OpenClipboard")
	pEmptyClip    = user32.NewProc("EmptyClipboard")
	pSetClipData  = user32.NewProc("SetClipboardData")
	pCloseClip    = user32.NewProc("CloseClipboard")
	pGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	pGlobalLock   = kernel32.NewProc("GlobalLock")
	pGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	pGlobalFree   = kernel32.NewProc("GlobalFree")
)

// SetClipboard puts text on the Windows clipboard.
func SetClipboard(text string) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w := utf16.Encode([]rune(text + "\x00"))
	if r, _, _ := pOpenClip.Call(0); r == 0 {
		return false
	}
	defer pCloseClip.Call()
	pEmptyClip.Call()
	h, _, _ := pGlobalAlloc.Call(0x0002, uintptr(len(w)*2)) // GMEM_MOVEABLE
	if h == 0 {
		return false
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		pGlobalFree.Call(h)
		return false
	}
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(w)), w)
	pGlobalUnlock.Call(h)
	if r, _, _ := pSetClipData.Call(13, h); r == 0 { // CF_UNICODETEXT; the system owns the memory on success
		pGlobalFree.Call(h)
		return false
	}
	return true
}
