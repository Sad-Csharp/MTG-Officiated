package helper

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Backups of the phone app's saved data (settings, decks, games, Judge history), so deleting the
// Home Screen app or switching phones loses nothing. The app sends its data after changes; the newest
// copy is backup.json and an hourly copy is kept too (the newest 24), so a bad save can be undone.

const (
	maxBackup   = 8 << 20 // 8 MB: the app's data is normally well under 100 KB
	keepHourly  = 24
	backupFile  = "backup.json"
	hourlyStamp = "backup-20060102-15.json"
)

type backupDoc struct {
	V    int               `json:"v"`
	App  string            `json:"app"`
	T    int64             `json:"t"` // when the phone made it, ms since 1970
	Keys map[string]string `json:"keys"`
}

func (s *Server) backupDir() string { return filepath.Join(s.dataDir(), "backup") }

// SaveBackup checks and stores one backup. It returns the stored document's size.
func SaveBackup(dir string, body []byte, now time.Time) (int, error) {
	var d backupDoc
	if err := json.Unmarshal(body, &d); err != nil {
		return 0, fmt.Errorf("not a backup: %v", err)
	}
	if d.V != 1 || d.Keys == nil {
		return 0, errors.New("not a backup from the app")
	}
	for k := range d.Keys {
		if !strings.HasPrefix(k, "phy.") && !strings.HasPrefix(k, "mtgr.") {
			return 0, fmt.Errorf("unexpected key %q", k)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	tmp := filepath.Join(dir, backupFile+".tmp")
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, filepath.Join(dir, backupFile)); err != nil {
		return 0, err
	}
	// One copy per hour, newest 24 kept.
	hourly := filepath.Join(dir, now.Format(hourlyStamp))
	if _, err := os.Stat(hourly); errors.Is(err, os.ErrNotExist) {
		os.WriteFile(hourly, body, 0o644)
	}
	old, _ := filepath.Glob(filepath.Join(dir, "backup-*.json"))
	sort.Strings(old)
	for len(old) > keepHourly {
		os.Remove(old[0])
		old = old[1:]
	}
	return len(body), nil
}

// backup: GET returns the newest backup ({"saved": null} when there is none); POST stores one.
func (s *Server) backup(w http.ResponseWriter, r *http.Request) {
	dir := s.backupDir()
	switch r.Method {
	case http.MethodGet:
		b, err := os.ReadFile(filepath.Join(dir, backupFile))
		if err != nil {
			writeJSON(w, map[string]any{"saved": nil})
			return
		}
		st, _ := os.Stat(filepath.Join(dir, backupFile))
		writeJSON(w, map[string]any{"saved": st.ModTime().UTC().Format(time.RFC3339), "size": len(b), "data": json.RawMessage(b)})
	case http.MethodPost:
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBackup+1))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(body) > maxBackup {
			http.Error(w, "backup too large", http.StatusRequestEntityTooLarge)
			return
		}
		n, err := SaveBackup(dir, body, time.Now())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"saved": time.Now().UTC().Format(time.RFC3339), "size": n})
	default:
		http.Error(w, "GET or POST", http.StatusMethodNotAllowed)
	}
}
