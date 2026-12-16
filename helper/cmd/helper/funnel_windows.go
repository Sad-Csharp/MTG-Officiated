package main

// Shared game tables: when you turn on "Share games with other phones" in the app, Tailscale Funnel opens one public
// HTTPS port (10000) that leads only to the game-table server on its own local port. The helper's other features (the
// Judge, backups, alerts) stay reachable only from your own Tailscale devices. Turning sharing off closes the port.

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"phylactory/internal/helper"
	"phylactory/internal/winx"
)

var (
	fnMu     sync.Mutex
	fnURL    string
	fnState  = "Off"
	fnOpened bool
)

func fnFile() string { return filepath.Join(srv.Root, "data", "tables.json") }

func fnWanted() bool {
	var c struct{ On bool }
	b, err := os.ReadFile(fnFile())
	return err == nil && json.Unmarshal(b, &c) == nil && c.On
}

func fnSet(url, state string) {
	fnMu.Lock()
	defer fnMu.Unlock()
	if fnURL != url || fnState != state {
		if url != "" {
			srv.Logf("Game tables are open to other phones: %s", url)
		} else {
			srv.Logf("Game tables: %s", state)
		}
	}
	fnURL, fnState = url, state
}

// funnelShare is called by the app (through /api/tables). on == nil only reports.
func funnelShare(on *bool) (string, string) {
	if on != nil {
		b, _ := json.Marshal(map[string]bool{"On": *on})
		os.WriteFile(fnFile(), b, 0o644)
		if *on {
			go funnelEnsure()
			fnSet("", "Opening...")
		} else {
			funnelOff()
		}
	}
	fnMu.Lock()
	defer fnMu.Unlock()
	return fnURL, fnState
}

func funnelOff() {
	if exe := tsExe(); exe != "" {
		tsRun(exe, 20*time.Second, "funnel", "--https="+strconv.Itoa(helper.TableHTTPSPort), "off")
	}
	fnSet("", "Off")
}

// funnelEnsure turns the public port on if it isn't. Returns true when other phones can reach the tables.
func funnelEnsure() bool {
	exe := tsExe()
	if exe == "" {
		fnSet("", "Tailscale is not installed")
		return false
	}
	name, _ := tsInfo()
	if name == "" {
		fnSet("", "Waiting for Tailscale")
		return false
	}
	host := strings.Split(strings.TrimPrefix(name, "https://"), ":")[0]
	link := "https://" + host + ":" + strconv.Itoa(helper.TableHTTPSPort)
	target := "127.0.0.1:" + strconv.Itoa(helper.TablePort)
	open := func() bool {
		cfg, err := tsRun(exe, 15*time.Second, "serve", "status", "--json")
		return err == nil && strings.Contains(string(cfg), target) && strings.Contains(string(cfg), ":"+strconv.Itoa(helper.TableHTTPSPort)+"\":true")
	}
	if open() {
		fnSet(link, "")
		return true
	}
	// Funnel has to be allowed for the tailnet once; Tailscale prints a link for that, which is opened once.
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	c := tsCmd(ctx, exe, "funnel", "--bg", "--https="+strconv.Itoa(helper.TableHTTPSPort), "http://"+target)
	pr, pw := io.Pipe()
	c.Stdout, c.Stderr = pw, pw
	if c.Start() != nil {
		fnSet("", "Tailscale could not open it")
		return false
	}
	go func() { c.Wait(); pw.Close() }()
	sc := bufio.NewScanner(pr)
	for sc.Scan() {
		if m := reTsLink.FindString(sc.Text()); m != "" {
			fnSet("", "Allow Funnel in Tailscale (page opened on your PC)")
			fnMu.Lock()
			first := !fnOpened
			fnOpened = true
			fnMu.Unlock()
			if first {
				winx.OpenURL(m)
			}
		}
	}
	if open() {
		fnSet(link, "")
		return true
	}
	if _, st := funnelShare(nil); st == "Opening..." {
		fnSet("", "Tailscale Funnel is not on yet")
	}
	return false
}

// funnelLoop keeps the door open while sharing is on (after restarts, or once Funnel gets allowed).
func funnelLoop() {
	time.Sleep(20 * time.Second)
	for {
		ok := false
		if fnWanted() {
			ok = funnelEnsure()
		}
		if ok {
			time.Sleep(15 * time.Minute)
		} else {
			time.Sleep(time.Minute)
		}
	}
}
