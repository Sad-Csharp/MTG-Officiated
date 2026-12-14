package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

// tsExe finds Tailscale's command-line program ("" when Tailscale is not installed).
func tsExe() string {
	if p, err := exec.LookPath("tailscale.exe"); err == nil {
		return p
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		if d := os.Getenv(env); d != "" {
			p := filepath.Join(d, "Tailscale", "tailscale.exe")
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}
