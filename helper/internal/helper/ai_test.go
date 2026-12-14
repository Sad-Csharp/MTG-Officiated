package helper

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testFile(t *testing.T, n int) ([]byte, string) {
	b := make([]byte, n)
	rand.Read(b)
	h := sha256.Sum256(b)
	return b, hex.EncodeToString(h[:])
}

func TestParallelDownload(t *testing.T) {
	partSize = 1 << 20
	data, sum := testFile(t, 9<<20+12345)
	var reqs int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs++
		http.ServeContent(w, r, "m.gguf", time.Now(), bytes.NewReader(data))
	}))
	defer srv.Close()
	dir := t.TempDir()
	dest := filepath.Join(dir, "m.gguf")
	// An old one-connection partial file of 3.5 parts: the first 3 parts are kept.
	os.WriteFile(dest+".part", data[:3<<20+500], 0o644)
	a := &AI{Dir: dir}
	if err := a.get(download{URL: srv.URL, SHA: sum, Size: int64(len(data))}, dest, "test"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(dest)
	if !bytes.Equal(got, data) {
		t.Fatal("downloaded file differs")
	}
	if _, err := os.Stat(dest + ".part.done"); err == nil {
		t.Fatal("progress file left behind")
	}
	if reqs > 1+7+2 { // probe + 7 missing parts (+ slack)
		t.Fatalf("expected only missing parts to be fetched, got %d requests", reqs)
	}
	if a.progDone != int64(len(data)) {
		t.Fatalf("progress %d of %d", a.progDone, len(data))
	}
}

func TestDownloadWithoutRanges(t *testing.T) {
	data, sum := testFile(t, 3<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data) // ignores Range
	}))
	defer srv.Close()
	dir := t.TempDir()
	dest := filepath.Join(dir, "x.zip")
	a := &AI{Dir: dir}
	if err := a.get(download{URL: srv.URL, SHA: sum}, dest, "test"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, data) {
		t.Fatal("downloaded file differs")
	}
}

func TestBadChecksumDeletes(t *testing.T) {
	partSize = 1 << 20
	data, _ := testFile(t, 2<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "m", time.Now(), bytes.NewReader(data))
	}))
	defer srv.Close()
	dir := t.TempDir()
	dest := filepath.Join(dir, "m")
	a := &AI{Dir: dir}
	if err := a.get(download{URL: srv.URL, SHA: "00"}, dest, "test"); err == nil {
		t.Fatal("expected a checksum error")
	}
	for _, p := range []string{dest, dest + ".part", dest + ".part.done"} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s should not exist", p)
		}
	}
}
