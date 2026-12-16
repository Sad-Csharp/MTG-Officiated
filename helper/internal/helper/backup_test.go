package helper

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveBackupKeepsNewestAndHourly(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 30; i++ {
		body := []byte(`{"v":1,"app":"v1.1.0","t":1,"keys":{"phy.set":"{\"bg\":\"black\"}","phy.decks":"[` + string(rune('0'+i%10)) + `]"}}`)
		if _, err := SaveBackup(dir, body, base.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := os.ReadFile(filepath.Join(dir, backupFile))
	if !bytes.Contains(got, []byte(`[9]`)) {
		t.Fatalf("newest backup not kept: %s", got)
	}
	old, _ := filepath.Glob(filepath.Join(dir, "backup-*.json"))
	if len(old) != keepHourly {
		t.Fatalf("want %d hourly copies, got %d", keepHourly, len(old))
	}
}

func TestSaveBackupRejectsJunk(t *testing.T) {
	dir := t.TempDir()
	for _, b := range []string{`nope`, `{"v":2,"keys":{}}`, `{"v":1}`, `{"v":1,"keys":{"other":"x"}}`} {
		if _, err := SaveBackup(dir, []byte(b), time.Now()); err == nil {
			t.Errorf("accepted %s", b)
		}
	}
}

func TestBackupEndpoint(t *testing.T) {
	s := &Server{Root: t.TempDir()}
	h := http.HandlerFunc(s.backup)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/backup", nil))
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"saved":null`)) {
		t.Fatalf("empty backup: %s", rec.Body)
	}
	body := `{"v":1,"app":"v1.1.0","t":5,"keys":{"phy.decks":"[1,2]"}}`
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/backup", bytes.NewBufferString(body)))
	if rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/backup", nil))
	var got struct {
		Saved string    `json:"saved"`
		Data  backupDoc `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Saved == "" || got.Data.Keys["phy.decks"] != "[1,2]" {
		t.Fatalf("read back: %v %s", err, rec.Body)
	}
}
