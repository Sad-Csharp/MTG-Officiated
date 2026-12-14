//go:build !windows

// Package winx has stand-ins so the installer logic can be tested on Linux.
package winx

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func MessageBox(title, text string, flags uint32) int {
	fmt.Printf("[box] %s: %s\n", title, text)
	if flags&0xF == 4 {
		if v := os.Getenv("PH_TEST_ANSWER"); v == "no" {
			return 7
		}
		return 6
	}
	return 1
}
func OpenURL(u string)                              { fmt.Println("[open]", u) }
func RunElevated(exe, args string) error            { fmt.Println("[elevated]", exe, args); return nil }
func SpecialDir(name string) string                 { return os.Getenv("PH_TEST_" + strings.ToUpper(name)) }
func HideRun(n string, a ...string) ([]byte, error) { return exec.Command(n, a...).CombinedOutput() }
func Detach(p string, a ...string) error            { fmt.Println("[launch]", p, a); return nil }
func KillExe(name string) bool                      { return false }
func KillPid(pid int)                               {}
func OpenFileDialog(t, d, f string) string          { return os.Getenv("PH_TEST_PICK") }
func CreateShortcut(lnk, target, args, dir, icon, desc string) error {
	os.MkdirAll(filepath.Dir(lnk), 0o755)
	return os.WriteFile(lnk, []byte(target+" "+args), 0o644)
}

func regFile() string { return os.Getenv("PH_TEST_REG") }
func regLoad() map[string]string {
	m := map[string]string{}
	if b, err := os.ReadFile(regFile()); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}
func regSave(m map[string]string) { b, _ := json.Marshal(m); os.WriteFile(regFile(), b, 0o644) }
func RegSetString(sub, name, val string) bool {
	if regFile() == "" {
		return false
	}
	m := regLoad()
	m[sub+"|"+name] = val
	regSave(m)
	return true
}
func RegSetDWord(sub, name string, v uint32) bool { return RegSetString(sub, name, fmt.Sprint(v)) }
func RegGetString(sub, name string) string        { return regLoad()[sub+"|"+name] }
func RegDeleteValue(sub, name string) {
	m := regLoad()
	delete(m, sub+"|"+name)
	regSave(m)
}
func RegDeleteKey(sub string) {
	m := regLoad()
	for k := range m {
		if strings.HasPrefix(k, sub+"|") {
			delete(m, k)
		}
	}
	regSave(m)
}
func SetClipboard(text string) bool { fmt.Println("[clip]", text); return true }
