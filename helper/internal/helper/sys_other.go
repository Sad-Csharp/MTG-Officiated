//go:build !windows

package helper

import (
	"os"
	"os/exec"
)

func hideCmd(c *exec.Cmd)  {}
func tieToApp(c *exec.Cmd) {}
func hasNvidia() bool      { return os.Getenv("PH_TEST_GPU") != "" }
