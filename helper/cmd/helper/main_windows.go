//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"phylactory/internal/helper"
	"phylactory/internal/winx"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClass   = user32.NewProc("RegisterClassExW")
	pCreateWindow    = user32.NewProc("CreateWindowExW")
	pDefWindowProc   = user32.NewProc("DefWindowProcW")
	pGetMessage      = user32.NewProc("GetMessageW")
	pTranslate       = user32.NewProc("TranslateMessage")
	pDispatch        = user32.NewProc("DispatchMessageW")
	pPostQuit        = user32.NewProc("PostQuitMessage")
	pPostMessage     = user32.NewProc("PostMessageW")
	pDestroyWindow   = user32.NewProc("DestroyWindow")
	pLoadIcon        = user32.NewProc("LoadIconW")
	pCreatePopup     = user32.NewProc("CreatePopupMenu")
	pAppendMenu      = user32.NewProc("AppendMenuW")
	pTrackPopup      = user32.NewProc("TrackPopupMenu")
	pDestroyMenu     = user32.NewProc("DestroyMenu")
	pSetForeground   = user32.NewProc("SetForegroundWindow")
	pGetCursorPos    = user32.NewProc("GetCursorPos")
	pRegisterMsg     = user32.NewProc("RegisterWindowMessageW")
	pNotifyIcon      = shell32.NewProc("Shell_NotifyIconW")
	pGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex     = kernel32.NewProc("CreateMutexW")
)

const (
	wmCommand  = 0x0111
	wmDestroy  = 0x0002
	wmNull     = 0x0000
	wmTray     = 0x0401 // WM_USER+1
	wmLUp      = 0x0202
	wmRUp      = 0x0205
	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 1
	nifIcon    = 2
	nifTip     = 4

	idOpen    = 1
	idRemote  = 3
	idTsCopy  = 4
	idAI      = 5
	idData    = 11
	idAuto    = 15
	idUpCheck = 16
	idUpAuto  = 17
	idQuit    = 99
	idQuitNow = 1099
)

type notifyIconData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        [16]byte
	BalloonIcon     uintptr
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type point struct{ X, Y int32 }
type msg struct {
	Wnd     uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

var (
	hwnd       uintptr
	hicon      uintptr
	taskbarMsg uintptr
	srv        *helper.Server
)

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func siteURL() string { return srv.Site + "#ask" }

// boostLine is the speed boost's state for the tray menu.
func boostLine() string {
	b, _ := srv.AI.Status()["boost"].(map[string]any)
	if b == nil {
		return ""
	}
	if d, ok := b["downloading"].(map[string]any); ok {
		done, _ := d["done"].(int64)
		all, _ := d["total"].(int64)
		sp, _ := d["speed"].(int64)
		if all > 0 {
			return fmt.Sprintf("Speed boost: downloading (%d%%, %.0f MB/s)", done*100/all, float64(sp)/1e6)
		}
		return "Speed boost: downloading"
	}
	switch {
	case b["on"] == true:
		return "Speed boost: on"
	case b["off"] != nil:
		return "Speed boost: off (" + fmt.Sprint(b["off"]) + ")"
	case b["ready"] == true:
		return "Speed boost: ready"
	case b["error"] != nil:
		return "Speed boost: download failed, retrying hourly"
	}
	return ""
}

func aiLine() string {
	st := srv.AI.Status()
	switch st["state"] {
	case "missing":
		return "AI: not downloaded yet"
	case "downloading":
		if p, ok := st["progress"].(map[string]any); ok {
			done, _ := p["done"].(int64)
			all, _ := p["total"].(int64)
			if all > 0 {
				sp, _ := p["speed"].(int64)
				return fmt.Sprintf("AI: downloading %v (%d%%, %.0f MB/s)", p["what"], done*100/all, float64(sp)/1e6)
			}
		}
		return "AI: downloading"
	case "loading":
		return "AI: loading onto the graphics card"
	case "running":
		return "AI: " + helper.ModelLabel + " is loaded"
	case "error":
		return "AI: " + fmt.Sprint(st["error"])
	}
	return "AI: " + helper.ModelLabel + " is ready"
}

func tip() string {
	t := "Phylactory Helper " + Version
	if u, _ := tsInfo(); u != "" {
		t += " - " + u
	}
	return t
}

// balloon shows a small notice from the tray icon.
func balloon(title, text string) {
	var n notifyIconData
	n.Size = uint32(unsafe.Sizeof(n))
	n.Wnd = hwnd
	n.ID = 1
	n.Flags = 0x10 // NIF_INFO
	copy(n.Info[:255], syscall.StringToUTF16(text))
	copy(n.InfoTitle[:63], syscall.StringToUTF16(title))
	n.InfoFlags = 1 // NIIF_INFO
	pNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&n)))
}

func notify(op uintptr) {
	var n notifyIconData
	n.Size = uint32(unsafe.Sizeof(n))
	n.Wnd = hwnd
	n.ID = 1
	n.Flags = nifMessage | nifIcon | nifTip
	n.CallbackMessage = wmTray
	n.Icon = hicon
	copy(n.Tip[:127], syscall.StringToUTF16(tip()))
	pNotifyIcon.Call(op, uintptr(unsafe.Pointer(&n)))
}

func autoStartOn() bool { return winx.RegGetString(regRun, "PhylactoryHelper") != "" }

func setAutoStart(on bool) {
	if on {
		exe, _ := os.Executable()
		winx.RegSetString(regRun, "PhylactoryHelper", `"`+exe+`"`)
	} else {
		winx.RegDeleteValue(regRun, "PhylactoryHelper")
	}
}

func addItem(m uintptr, flags uintptr, id uintptr, label string) {
	pAppendMenu.Call(m, flags, id, uintptr(unsafe.Pointer(u16(label))))
}

func showMenu() {
	m, _, _ := pCreatePopup.Call()
	addItem(m, 0, idOpen, "Open MTG Officiated")
	addItem(m, 0x800, 0, "")
	addItem(m, 0x3, 0, "Phylactory Helper "+Version+" is running")
	addItem(m, 0x3, 0, aiLine())
	if b := boostLine(); b != "" {
		addItem(m, 0x3, 0, b)
	}
	if st := srv.AI.Status()["state"]; st == "missing" || st == "error" {
		addItem(m, 0, idAI, "Download the AI now (about 7.7 GB)")
	}
	if u, st := tsInfo(); u != "" {
		addItem(m, 0x3, 0, "Phone address: "+u)
		addItem(m, 0, idTsCopy, "Copy the phone address")
	} else if st != "" {
		addItem(m, 0x3, 0, "Phone address: "+st)
	}
	addItem(m, 0x800, 0, "")
	fl := uintptr(0)
	if autoStartOn() {
		fl = 0x8
	}
	addItem(m, fl, idAuto, "Start with Windows")
	addItem(m, 0, idData, "Open data folder")
	addItem(m, 0x800, 0, "")
	addItem(m, 0, idUpCheck, "Check for updates")
	ua := uintptr(0)
	if srv.Updater.Auto() {
		ua = 0x8
	}
	addItem(m, ua, idUpAuto, "Install updates automatically")
	addItem(m, 0x800, 0, "")
	addItem(m, 0, idQuit, "Quit Phylactory Helper")
	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForeground.Call(hwnd)
	pTrackPopup.Call(m, 0x2|0x20, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	pPostMessage.Call(hwnd, wmNull, 0, 0)
	pDestroyMenu.Call(m)
}

func quitApp() {
	pPostMessage.Call(hwnd, wmCommand, idQuitNow, 0) // quit without asking (used by the installer)
}

func command(id int) {
	root := appRoot()
	switch id {
	case idOpen:
		winx.OpenURL(siteURL())
	case idAI:
		srv.AI.Install()
		balloon("Downloading the AI", "About 7.7 GB. It continues in the background; right-click this icon to see progress.")
		go func() {
			for i := 0; i < 24*60*6; i++ {
				time.Sleep(10 * time.Second)
				switch srv.AI.Status()["state"] {
				case "ready":
					balloon("The AI is ready", "Ask rules questions from MTG Officiated's Ask tab.")
					return
				case "error":
					balloon("The AI download stopped", fmt.Sprint(srv.AI.Status()["error"]))
					return
				}
			}
		}()
	case idTsCopy:
		if u, _ := tsInfo(); u != "" {
			if winx.SetClipboard(u) {
				balloon("Phone address copied", u)
			}
		}
	case idData:
		os.MkdirAll(filepath.Join(root, "data"), 0o755)
		winx.OpenURL(filepath.Join(root, "data"))
	case idAuto:
		setAutoStart(!autoStartOn())
	case idUpAuto:
		srv.Updater.SetConfig(!srv.Updater.Auto(), "")
	case idUpCheck:
		go func() {
			u := srv.Updater
			if err := u.Check(); err != nil {
				winx.MessageBox("Phylactory Helper updates", "Could not check for updates.\n\n"+err.Error(), 0x30)
				return
			}
			st := u.Status()
			if st["newer"] != true {
				winx.MessageBox("Phylactory Helper updates", "Phylactory Helper "+Version+" is the newest version.", 0x40)
				return
			}
			balloon("Updating Phylactory Helper", fmt.Sprintf("Downloading version %v. The helper restarts by itself in about a minute.", st["latest"]))
			if err := u.Install(); err != nil {
				winx.MessageBox("Phylactory Helper updates", "The update could not be installed.\n\n"+err.Error(), 0x30)
			}
		}()
	case idQuit:
		if winx.MessageBox("Quit Phylactory Helper", "Stop the helper? The Ask tab can't answer until it is started again.", 0x4|0x20) == 6 {
			pDestroyWindow.Call(hwnd)
		}
	case idQuitNow:
		pDestroyWindow.Call(hwnd)
	}
}

func wndProc(h, m, wp, lp uintptr) uintptr {
	switch uint32(m) {
	case wmTray:
		switch uint32(lp) {
		case wmLUp, wmRUp:
			showMenu()
		}
		return 0
	case wmCommand:
		command(int(wp & 0xFFFF))
		return 0
	case wmDestroy:
		srv.Logf("Phylactory Helper is closing")
		notify(nimDelete)
		srv.AI.Stop()
		pPostQuit.Call(0)
		return 0
	}
	if uintptr(m) == taskbarMsg && taskbarMsg != 0 { // Explorer restarted: put the icon back
		notify(nimAdd)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(h, m, wp, lp)
	return r
}

func main() {
	runtime.LockOSThread()
	for _, a := range os.Args[1:] {
		if a == "--uninstall" {
			uninstall()
			return
		}
	}
	root := appRoot()

	// Only one copy runs. Starting it again just shows a note.
	_, _, e := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(u16(`Local\PhylactoryHelper`))))
	if e == syscall.Errno(183) {
		winx.MessageBox(appName, "Phylactory Helper is already running. Look for its icon by the clock.", 0x40)
		return
	}

	srv = newServer(quitApp)
	l, err := srv.Listen()
	if err != nil {
		winx.MessageBox(appName, fmt.Sprintf("Phylactory Helper could not start on port %d.\nIs something else using that port?\n\n%v", helper.Port, err), 0x10)
		return
	}
	srv.Logf("Phylactory Helper %s started (data in %s)", Version, filepath.Join(root, "data"))
	go srv.Serve(l)
	if tl, err := helper.ListenTables(); err == nil {
		go srv.ServeTables(tl)
	} else {
		srv.Logf("Game tables could not start on port %d: %v", helper.TablePort, err)
	}
	srv.TableShare = funnelShare
	go tsLoop()
	go funnelLoop()

	inst, _, _ := pGetModuleHandle.Call(0)
	hicon, _, _ = pLoadIcon.Call(inst, 1)
	taskbarMsg, _, _ = pRegisterMsg.Call(uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
	cls := u16("PhylactoryHelperTray")
	wc := wndClassEx{Instance: inst, Icon: hicon, WndProc: syscall.NewCallback(wndProc), ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ = pCreateWindow.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(appName))), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	notify(nimAdd)

	// After an update, say so once; on the very first start, say where to go next.
	seen := filepath.Join(root, "data", "version-seen.txt")
	if b, err := os.ReadFile(seen); err == nil && strings.TrimSpace(string(b)) != Version {
		balloon("Phylactory Helper updated", "Updated to "+Version+".")
	} else if err != nil && !srv.AI.Installed() {
		balloon("Phylactory Helper is running", "Right-click this icon to download the AI, or tap Download in MTG Officiated's Ask tab.")
	}
	os.MkdirAll(filepath.Join(root, "data"), 0o755)
	os.WriteFile(seen, []byte(Version), 0o644)
	if Version != "dev" {
		srv.Updater.Start()
	}

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
