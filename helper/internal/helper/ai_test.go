package helper

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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

// A phone that stops waiting must stop the AI at once, so the next question isn't told it's busy.
func TestChatStopsWhenCancelled(t *testing.T) {
	stopped := make(chan struct{})
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fl := w.(http.Flusher)
		for i := 0; i < 100; i++ {
			select {
			case <-r.Context().Done():
				close(stopped)
				return
			case <-time.After(50 * time.Millisecond):
			}
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"word \"}}]}\n\n")
			fl.Flush()
		}
	}))
	defer fake.Close()
	port, _ := strconv.Atoi(fake.URL[strings.LastIndex(fake.URL, ":")+1:])
	a := &AI{Dir: t.TempDir(), proc: &exec.Cmd{}, port: port}
	ctx, cancel := context.WithCancel(context.Background())
	got := 0
	t0 := time.Now()
	go func() { time.Sleep(300 * time.Millisecond); cancel() }()
	err := a.Chat(ctx, []chatMsg{{Role: "user", Content: "hi"}}, 100, false, nil, func(string) { got++ })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if time.Since(t0) > 2*time.Second {
		t.Fatalf("Chat kept going for %v after the phone left", time.Since(t0))
	}
	if got == 0 {
		t.Fatal("no words arrived before cancelling")
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("the AI server was not told to stop")
	}
}
