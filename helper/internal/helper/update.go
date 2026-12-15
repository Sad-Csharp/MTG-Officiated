package helper

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// NewerVersion reports whether version a is newer than b (MAJOR.MINOR.PATCH). Early date-style
// numbers (2026.xx.xx) count as older than any real version.
func NewerVersion(a, b string) bool {
	x, ok1 := parseVer(a)
	y, ok2 := parseVer(b)
	if !ok1 || !ok2 {
		return false
	}
	if x[0] >= 2000 {
		return false
	}
	if y[0] >= 2000 {
		return true
	}
	for i := 0; i < 3; i++ {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parseVer(s string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(s), "v"), ".")
	if len(parts) < 2 || len(parts) > 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// Updater checks the GitHub releases of the MTG Officiated repo (tags helper-vX.Y.Z) and installs a newer PhylactoryHelper-Setup.exe.
type Updater struct {
	Repo    string // owner/name
	Current string
	Root    string
	API     string                   // GitHub API base (changed only for tests)
	Launch  func(setup string) error // runs the downloaded installer silently
	Idle    func() time.Duration     // how long since anyone asked a question
	Log     func(kind, text string)  // the activity log (server window), when set

	mu        sync.Mutex
	latest    string
	assetURL  string // API url of the installer asset
	assetName string
	lastCheck time.Time
	msg       string
	ok        bool
	busy      bool
}

type updCfg struct {
	Token string `json:"token,omitempty"`
	Auto  *bool  `json:"auto,omitempty"`
}

func (u *Updater) cfgPath() string { return filepath.Join(u.Root, "data", "update.json") }

func (u *Updater) loadCfg() updCfg {
	var c updCfg
	if b, err := os.ReadFile(u.cfgPath()); err == nil {
		json.Unmarshal(b, &c)
	}
	return c
}

// Auto reports whether updates install by themselves (on unless turned off).
func (u *Updater) Auto() bool { c := u.loadCfg(); return c.Auto == nil || *c.Auto }

// SetConfig saves the auto setting and, when token is not empty, a new access key ("-" removes it).
func (u *Updater) SetConfig(auto bool, token string) error {
	c := u.loadCfg()
	c.Auto = &auto
	switch strings.TrimSpace(token) {
	case "":
	case "-":
		c.Token = ""
	default:
		c.Token = strings.TrimSpace(token)
	}
	b, _ := json.Marshal(c)
	os.MkdirAll(filepath.Dir(u.cfgPath()), 0o755)
	return writeAtomic(u.cfgPath(), b)
}

func (u *Updater) api() string {
	if u.API != "" {
		return u.API
	}
	return "https://api.github.com"
}

func (u *Updater) req(url, accept string) (*http.Response, error) {
	r, _ := http.NewRequest("GET", url, nil)
	r.Header.Set("Accept", accept)
	r.Header.Set("User-Agent", "PhylactoryHelper-Updater")
	r.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if t := u.loadCfg().Token; t != "" {
		r.Header.Set("Authorization", "Bearer "+t)
	}
	cl := http.Client{Timeout: 5 * time.Minute}
	return cl.Do(r)
}

// Status is what the tray shows.
func (u *Updater) Status() map[string]any {
	u.mu.Lock()
	defer u.mu.Unlock()
	st := map[string]any{"current": u.Current, "latest": u.latest, "newer": u.latest != "" && NewerVersion(u.latest, u.Current), "auto": u.Auto(), "hasToken": u.loadCfg().Token != "", "message": u.msg, "ok": u.ok}
	if !u.lastCheck.IsZero() {
		st["lastCheck"] = u.lastCheck.UnixMilli()
	}
	return st
}

// Check asks GitHub for the newest release.
func (u *Updater) log(kind, f string, a ...any) {
	if u.Log != nil {
		u.Log(kind, fmt.Sprintf(f, a...))
	}
}

func (u *Updater) Check() error {
	err := u.check()
	u.mu.Lock()
	latest, msg := u.latest, u.msg
	u.mu.Unlock()
	switch {
	case err != nil:
		u.log(KindError, "Update check: %s", msg)
	case NewerVersion(latest, u.Current):
		u.log(KindUpdate, "Checked GitHub: version %s is available (this PC runs %s)", latest, u.Current)
	default:
		u.log(KindUpdate, "Checked GitHub: %s is the newest version", u.Current)
	}
	return err
}

func (u *Updater) check() error {
	resp, err := u.req(u.api()+"/repos/"+u.Repo+"/releases/latest", "application/vnd.github+json")
	u.mu.Lock()
	defer u.mu.Unlock()
	u.lastCheck = time.Now()
	u.ok = false
	if err != nil {
		u.msg = "Could not reach GitHub (" + err.Error() + ")."
		return errors.New(u.msg)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 404:
		if u.loadCfg().Token == "" {
			u.msg = "No helper releases were found yet."
		} else {
			u.msg = "No releases found, or the access key cannot read the repo."
		}
		return errors.New(u.msg)
	case 401, 403:
		u.msg = "GitHub refused the access key (it may have expired)."
		return errors.New(u.msg)
	default:
		u.msg = fmt.Sprintf("GitHub answered %d.", resp.StatusCode)
		return errors.New(u.msg)
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		u.msg = "GitHub sent something unexpected."
		return errors.New(u.msg)
	}
	u.latest = strings.TrimPrefix(strings.TrimPrefix(rel.Tag, "helper-"), "v")
	u.assetURL, u.assetName = "", ""
	for _, a := range rel.Assets {
		n := strings.ToLower(a.Name)
		if n == "phylactoryhelper-setup.exe" || (n == "phylactoryhelper-setup.zip" && u.assetURL == "") {
			u.assetURL, u.assetName = a.URL, n
		}
	}
	u.ok = true
	u.msg = ""
	if NewerVersion(u.latest, u.Current) && u.assetURL == "" {
		u.msg = "The newest release has no PhylactoryHelper-Setup file attached."
	}
	return nil
}

// Install downloads the newer installer and starts it. The installer closes this program, updates it and starts it again.
func (u *Updater) Install() error {
	u.mu.Lock()
	if u.busy {
		u.mu.Unlock()
		return errors.New("An update is already being installed.")
	}
	latest, url, name := u.latest, u.assetURL, u.assetName
	if latest == "" || !NewerVersion(latest, u.Current) {
		u.mu.Unlock()
		return errors.New("The helper is already up to date.")
	}
	if url == "" {
		u.mu.Unlock()
		return errors.New("The newest release has no PhylactoryHelper-Setup file attached.")
	}
	u.busy = true
	u.mu.Unlock()
	defer func() { u.mu.Lock(); u.busy = false; u.mu.Unlock() }()
	u.log(KindUpdate, "Downloading version %s", latest)

	resp, err := u.req(url, "application/octet-stream")
	if err != nil {
		return fmt.Errorf("Could not download the update: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Could not download the update (GitHub answered %d).", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	if err != nil {
		return fmt.Errorf("The download was cut off: %v", err)
	}
	if strings.HasSuffix(name, ".zip") {
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return errors.New("The downloaded zip is damaged.")
		}
		b = nil
		for _, f := range zr.File {
			if strings.EqualFold(filepath.Base(f.Name), "PhylactoryHelper-Setup.exe") {
				rc, err := f.Open()
				if err == nil {
					b, _ = io.ReadAll(io.LimitReader(rc, 200<<20))
					rc.Close()
				}
			}
		}
	}
	if len(b) < 1<<20 || b[0] != 'M' || b[1] != 'Z' {
		return errors.New("The downloaded installer does not look right, so it was not run.")
	}
	p := filepath.Join(os.TempDir(), "PhylactoryHelper-Setup-"+latest+".exe")
	if err := os.WriteFile(p, b, 0o755); err != nil {
		return err
	}
	if u.Launch == nil {
		return errors.New("Installing is not available here.")
	}
	u.log(KindUpdate, "Starting the installer for %s; the helper restarts by itself in about a minute", latest)
	return u.Launch(p)
}

// Start checks a couple of minutes after starting and then every hour. When automatic updates are on,
// a newer version is installed once nobody has asked a question for a few minutes.
func (u *Updater) Start() {
	go func() {
		time.Sleep(2 * time.Minute)
		for {
			wait := time.Hour
			if u.Check() == nil && u.Auto() {
				u.mu.Lock()
				newer := u.latest != "" && NewerVersion(u.latest, u.Current) && u.assetURL != ""
				u.mu.Unlock()
				if newer {
					if u.Idle == nil || u.Idle() >= 3*time.Minute {
						if err := u.Install(); err != nil {
							u.mu.Lock()
							u.msg = err.Error()
							u.mu.Unlock()
							u.log(KindError, "The update could not be installed: %v", err)
						}
					} else {
						u.log(KindUpdate, "Waiting to install the new version until nobody has asked a question for 3 minutes")
					}
					wait = 10 * time.Minute // try again soon if it was busy or failed
				}
			}
			time.Sleep(wait)
		}
	}()
}

// Log kinds used by the updater.
const (
	KindUpdate = "update"
	KindError  = "error"
)
