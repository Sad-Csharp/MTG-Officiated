// PhylactoryHelper-Setup installs or updates Phylactory Helper. It asks nothing: it finds an earlier install, closes it,
// replaces the program, removes everything left from the old version, keeps the downloaded AI (data), and starts it.
package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"phylactory/internal/helper"
	"phylactory/internal/winx"
)

//go:embed PhylactoryHelper.exe.gz
var appGz []byte

// Version is set when the program is built.
var Version = "dev"

const (
	regUninstall = `Software\Microsoft\Windows\CurrentVersion\Uninstall\PhylactoryHelper`
	regRun       = `Software\Microsoft\Windows\CurrentVersion\Run`
	exeName      = "PhylactoryHelper.exe"
	appName      = "Phylactory Helper"
)

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func fail(msg string) {
	winx.MessageBox(appName+" Setup", msg, 0x10)
	os.Exit(1)
}

func main() {
	runtime.LockOSThread()
	silent := false // used by automatic updates: no message at the end
	for _, a := range os.Args[1:] {
		if a == "--silent" || a == "/S" {
			silent = true
		}
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		d, _ := os.UserCacheDir()
		local = d
	}

	// 1. Is it already installed? Ask Windows first, then the usual folder.
	dest := filepath.Join(local, "PhylactoryHelper")
	if loc := winx.RegGetString(regUninstall, "InstallLocation"); loc != "" && fileExists(filepath.Join(loc, exeName)) {
		dest = loc
	}
	exe := filepath.Join(dest, exeName)
	oldVer := ""
	if fileExists(exe) {
		oldVer = winx.RegGetString(regUninstall, "DisplayVersion")
	}
	if oldVer != "" && helper.NewerVersion(oldVer, Version) {
		if !silent {
			winx.MessageBox(appName+" Setup", fmt.Sprintf("Phylactory Helper %s is already installed, and this installer is the older %s.\nNothing was changed.", oldVer, Version), 0x40)
		}
		return
	}

	// 2. Close a running helper (its AI closes with it).
	helper.StopRunning(winx.KillExe)

	// 3. Put the program in place, and remove everything else from the old version. The data folder (the downloaded
	// AI, the rules cache and the log) is kept so the 7.7 GB AI is never downloaded twice.
	if err := os.MkdirAll(dest, 0o755); err != nil {
		fail("Could not create " + dest + ":\n" + err.Error())
	}
	zr, err := gzip.NewReader(bytes.NewReader(appGz))
	if err != nil {
		fail(err.Error())
	}
	prog, _ := io.ReadAll(zr)
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, prog, 0o755); err != nil {
		fail("Could not write the program:\n" + err.Error())
	}
	for i := 0; i < 10; i++ { // Windows may hold the old file for a moment after it closes
		os.Remove(exe)
		if err = os.Rename(tmp, exe); err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err != nil {
		fail("Could not replace the old program (is Phylactory Helper still running?):\n" + err.Error())
	}
	es, _ := os.ReadDir(dest)
	for _, e := range es {
		n := strings.ToLower(e.Name())
		if n == "data" || n == strings.ToLower(exeName) {
			continue
		}
		os.RemoveAll(filepath.Join(dest, e.Name()))
	}

	// 4. Shortcuts and the Windows "Apps" entry.
	var notes []string
	for _, d := range []string{"desktop", "programs"} {
		if dir := winx.SpecialDir(d); dir != "" {
			if err := winx.CreateShortcut(filepath.Join(dir, appName+".lnk"), exe, "", dest, exe, "Local AI rules helper for The Phylactory"); err != nil {
				notes = append(notes, "Could not create the "+d+" shortcut.")
			}
		}
	}
	if winx.RegGetString(regRun, "PhylactoryHelper") != "" {
		winx.RegSetString(regRun, "PhylactoryHelper", `"`+exe+`"`) // keep an existing auto-start pointing at the new program
	}
	winx.RegSetString(regUninstall, "DisplayName", appName)
	winx.RegSetString(regUninstall, "DisplayVersion", Version)
	winx.RegSetString(regUninstall, "Publisher", "The Phylactory")
	winx.RegSetString(regUninstall, "InstallLocation", dest)
	winx.RegSetString(regUninstall, "DisplayIcon", exe)
	winx.RegSetString(regUninstall, "UninstallString", `"`+exe+`" --uninstall`)
	winx.RegSetString(regUninstall, "InstallDate", time.Now().Format("20060102"))
	winx.RegSetDWord(regUninstall, "NoModify", 1)
	winx.RegSetDWord(regUninstall, "NoRepair", 1)

	// 5. Start it.
	winx.Detach(exe)
	if silent {
		return
	}
	msg := "Phylactory Helper " + Version + " is installed and running. Look for its icon by the clock."
	if oldVer != "" {
		msg = "Phylactory Helper was updated to " + Version + " and restarted."
	} else {
		msg += "\n\nNext: right-click the icon and choose Download the AI (about 7.7 GB, once). Then copy the phone address from the same menu into The Phylactory's Ask tab."
	}
	if len(notes) > 0 {
		msg += "\n\n" + strings.Join(notes, "\n")
	}
	winx.MessageBox(appName+" Setup", msg, 0x40)
}
