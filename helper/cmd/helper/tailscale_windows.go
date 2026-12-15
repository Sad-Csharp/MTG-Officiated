package main

// The phone reaches the helper through Tailscale: only your own signed-in devices can reach the PC, nothing is opened
// on the router, and Tailscale's HTTPS address lets the app (an https page) call it. The helper uses HTTPS port 8443,
// https://<pc>.<tailnet>.ts.net:8443, so it never touches WorkMation's address on the normal port 443.

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"phylactory/internal/helper"
	"phylactory/internal/winx"
)

var (
	tsMu     sync.Mutex
	tsURL    string // https://pc.tailnet.ts.net once it works
	tsState  string // shown in the tray menu while it is not ready
	tsOpened bool   // the "turn on HTTPS" page was opened once already
	reTsLink = regexp.MustCompile(`https://login\.tailscale\.com/\S+`)
)

func tsCmd(ctx context.Context, exe string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, exe, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // no console window
	return c
}

func tsRun(exe string, d time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return tsCmd(ctx, exe, args...).Output()
}

func setTs(url, state string) {
	tsMu.Lock()
	changed := tsURL != url || tsState != state
	tsURL, tsState = url, state
	tsMu.Unlock()
	if changed && srv != nil {
		if url != "" {
			srv.Logf("Tailscale link is on: %s", url)
		} else {
			srv.Logf("Tailscale: %s", state)
		}
	}
}

func tsInfo() (string, string) {
	tsMu.Lock()
	defer tsMu.Unlock()
	return tsURL, tsState
}

// tsCheck makes sure Tailscale's HTTPS port 8443 points at the helper. Returns true once the link works.
func tsCheck() bool {
	exe := tsExe()
	if exe == "" {
		setTs("", "Tailscale is not installed")
		return false
	}
	out, err := tsRun(exe, 15*time.Second, "status", "--json")
	var st struct {
		BackendState string
		Self         struct{ DNSName string }
	}
	if err != nil && len(out) == 0 || json.Unmarshal(out, &st) != nil {
		setTs("", "Tailscale is not running")
		return false
	}
	name := strings.TrimSuffix(st.Self.DNSName, ".")
	if st.BackendState != "Running" || name == "" {
		setTs("", "Sign in to Tailscale on this PC")
		return false
	}
	target := "127.0.0.1:" + strconv.Itoa(helper.Port)
	link := "https://" + name + ":" + strconv.Itoa(helper.HTTPSPort)
	if cfg, err := tsRun(exe, 15*time.Second, "serve", "status", "--json"); err == nil && strings.Contains(string(cfg), target) {
		if was, _ := tsInfo(); was == "" {
			balloon("Phone address ready", "In MTG Officiated's Ask tab, use "+link+" (right-click this icon to copy it)")
		}
		setTs(link, "")
		return true
	}
	setTs("", "Turning on Tailscale HTTPS...")
	// "tailscale serve" may wait for HTTPS to be turned on for the tailnet; it prints a link for that, which is opened once.
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	c := tsCmd(ctx, exe, "serve", "--bg", "--https="+strconv.Itoa(helper.HTTPSPort), "http://"+target)
	pr, pw := io.Pipe()
	c.Stdout, c.Stderr = pw, pw
	if c.Start() != nil {
		setTs("", "Tailscale could not be set up")
		return false
	}
	go func() { c.Wait(); pw.Close() }()
	sc := bufio.NewScanner(pr)
	for sc.Scan() {
		if m := reTsLink.FindString(sc.Text()); m != "" {
			setTs("", "Turn on HTTPS in Tailscale (page opened)")
			tsMu.Lock()
			first := !tsOpened
			tsOpened = true
			tsMu.Unlock()
			if first {
				winx.OpenURL(m)
			}
		}
	}
	if cfg, err := tsRun(exe, 15*time.Second, "serve", "status", "--json"); err == nil && strings.Contains(string(cfg), target) {
		setTs(link, "")
		balloon("Phone address ready", "In MTG Officiated's Ask tab, use "+link+" (right-click this icon to copy it)")
		return true
	}
	if _, s := tsInfo(); s == "Turning on Tailscale HTTPS..." {
		setTs("", "Tailscale HTTPS is not on yet")
	}
	return false
}

// tsLoop keeps checking: every minute until it works (you may be installing Tailscale right now), then every 10 minutes.
func tsLoop() {
	for {
		if tsCheck() {
			time.Sleep(10 * time.Minute)
		} else {
			time.Sleep(time.Minute)
		}
	}
}
