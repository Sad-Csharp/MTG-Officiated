package main

import (
	"os"
	"path/filepath"
	"strings"

	"phylactory/internal/helper"
	"phylactory/internal/winx"
)

const (
	regUninstall = `Software\Microsoft\Windows\CurrentVersion\Uninstall\PhylactoryHelper`
	regRun       = `Software\Microsoft\Windows\CurrentVersion\Run`
	appName      = "Phylactory Helper"
)

// uninstall removes the helper. The downloaded AI (about 7.7 GB) is kept unless the person says otherwise.
func uninstall() {
	root := appRoot()
	if winx.MessageBox("Uninstall "+appName, "Remove Phylactory Helper from this PC?", 0x4|0x20) != 6 {
		return
	}
	deleteData := winx.MessageBox("Uninstall "+appName, "Also delete the downloaded AI and its files (about 7.7 GB), and the backups of your MTG Officiated app?\n\nYes = delete everything\nNo = keep them in "+root+" for a later reinstall", 0x4|0x30) == 6
	self, _ := os.Executable()
	helper.StopRunning(winx.KillExe)
	for _, d := range []string{"desktop", "programs", "startup"} {
		if p := winx.SpecialDir(d); p != "" {
			os.Remove(filepath.Join(p, appName+".lnk"))
		}
	}
	winx.RegDeleteValue(regRun, "PhylactoryHelper")
	winx.RegDeleteKey(regUninstall)
	// Tailscale keeps serving port 8443 until told otherwise: turn that off.
	if ts := tsExe(); ts != "" {
		winx.HideRun(ts, "serve", "--https=8443", "off")
	}
	// This program cannot delete itself while it runs, so a hidden helper finishes the job a moment after it exits.
	var cmd string
	if deleteData {
		cmd = `ping -n 3 127.0.0.1 >nul & rmdir /s /q "` + root + `"`
	} else {
		cmd = `ping -n 3 127.0.0.1 >nul & del /f /q "` + self + `"`
		es, _ := os.ReadDir(root)
		for _, e := range es {
			n := e.Name()
			if strings.EqualFold(n, "data") || strings.EqualFold(n, filepath.Base(self)) {
				continue
			}
			os.RemoveAll(filepath.Join(root, n))
		}
	}
	winx.Detach("cmd.exe", "/c", cmd)
	winx.MessageBox(appName, "Phylactory Helper was removed.", 0x40)
}
