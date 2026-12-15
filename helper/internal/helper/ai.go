package helper

// The local AI: llama.cpp's llama-server running Google's Gemma 4 12B (QAT Q4_0, Apache 2.0) on the PC's graphics
// card. Both are downloaded once, on request, into data/ai and checked against pinned checksums. The model is loaded
// when a question comes in and closed after 30 idle minutes, so it only holds graphics card memory while in use.

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pinned downloads. llama.cpp is the same build WorkMation uses (b12686, CUDA 12.4, which also runs on the CPU).
const llamaTag = "b12686"

type download struct {
	URL, SHA, Name string
	Size           int64
}

var (
	llamaFiles = []download{
		{"https://github.com/ggml-org/llama.cpp/releases/download/" + llamaTag + "/llama-" + llamaTag + "-bin-win-cuda-12.4-x64.zip", "7aeb4f0e9cb0dca334e2eb9bbf9f54422b5427286d27937c5e8592ada4841de2", "llama.zip", 0},
		{"https://github.com/ggml-org/llama.cpp/releases/download/" + llamaTag + "/cudart-llama-bin-win-cuda-12.4-x64.zip", "8c79a9b226de4b3cacfd1f83d24f962d0773be79f1e7b75c6af4ded7e32ae1d6", "cudart.zip", 0},
	}
	modelFile = download{"https://huggingface.co/google/gemma-4-12B-it-qat-q4_0-gguf/resolve/main/gemma-4-12b-it-qat-q4_0.gguf",
		"93567e57a8fe10b23569b9d9ec38cd005deedf71e29477c421a4b83f418a538b", "gemma-4-12b-it-qat-q4_0.gguf", 6975879296}
	// The speed boost: Gemma 4 E2B drafts a few words ahead and the 12B model checks them all in one pass
	// (speculative decoding). Same family and tokenizer, so most drafted words are kept; answers are unchanged.
	draftFile = download{"https://huggingface.co/google/gemma-4-E2B-it-qat-q4_0-gguf/resolve/main/gemma-4-E2B_q4_0-it.gguf",
		"fa401b55b07ee70a54c6dae3903c783a6e65064312529ea57175cb5f8dec6634", "gemma-4-E2B_q4_0-it.gguf", 3349516256}
)

const (
	ModelLabel = "Gemma 4 12B"
	aiIdle     = 30 * time.Minute
	ctxSize    = 16384
)

// AI manages the download, the llama-server process and the questions.
type AI struct {
	Dir string // data/ai
	Log func(format string, a ...any)
	// Overrides for testing on other systems.
	ServerExe string
	ModelPath string

	mu         sync.Mutex
	load       sync.Mutex // one model load at a time
	state      string     // missing, downloading, ready, loading, running, error
	errMsg     string
	progDone   int64
	progAll    int64
	progWhat   string
	speed      float64 // bytes per second
	speedAt    time.Time
	speedBytes int64
	proc       *exec.Cmd
	port       int
	last       time.Time
	gpu        bool
	ask        sync.Mutex // one question at a time

	DraftPath string  // override for testing
	boostDl   bool    // the speed boost is downloading
	boostErr  string  // why the speed boost download failed
	noDraft   bool    // loading with the speed boost failed this session (e.g. not enough graphics memory)
	draftOn   bool    // the running AI uses the speed boost
	tokPerSec float64 // speed of the last answer
	accept    float64 // share of drafted words kept in the last answer
}

func (a *AI) draftPath() string {
	if a.DraftPath != "" {
		return a.DraftPath
	}
	return filepath.Join(a.Dir, draftFile.Name)
}

func (a *AI) draftReady() bool {
	st, err := os.Stat(a.draftPath())
	return err == nil && (a.DraftPath != "" || st.Size() == draftFile.Size)
}

// GetBoost downloads the speed boost model (3.3 GB) in the background, once the main AI is in place.
func (a *AI) GetBoost() {
	a.mu.Lock()
	if a.boostDl || a.state == "downloading" || !a.Installed() || a.draftReady() {
		a.mu.Unlock()
		return
	}
	a.boostDl, a.boostErr = true, ""
	a.progDone, a.progAll, a.speed, a.speedAt, a.speedBytes = 0, 0, 0, time.Now(), 0
	a.mu.Unlock()
	go func() {
		err := a.get(draftFile, a.draftPath(), "the speed boost (Gemma 4 E2B)")
		a.mu.Lock()
		a.boostDl = false
		if err != nil {
			a.boostErr = err.Error()
		}
		a.mu.Unlock()
		if err != nil {
			a.logf("Speed boost download failed: %v", err)
			return
		}
		a.logf("Speed boost downloaded")
		// Reload with it now unless a question is being answered (then it's used at the next load).
		if a.ask.TryLock() {
			a.mu.Lock()
			running := a.proc != nil
			a.mu.Unlock()
			if running {
				a.Stop()
				a.logf("Reloading the AI with the speed boost")
				a.ask.Unlock()
				a.Warm()
			} else {
				a.ask.Unlock()
			}
		}
	}()
}

func (a *AI) logf(f string, v ...any) {
	if a.Log != nil {
		a.Log(f, v...)
	}
}

func (a *AI) serverExe() string {
	if a.ServerExe != "" {
		return a.ServerExe
	}
	name := "llama-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if !fileExists(filepath.Join(a.Dir, "llama", "installed-"+llamaTag+".txt")) {
		return ""
	}
	var found string
	filepath.WalkDir(filepath.Join(a.Dir, "llama"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(d.Name(), name) && found == "" {
			found = p
		}
		return nil
	})
	return found
}

func (a *AI) modelPath() string {
	if a.ModelPath != "" {
		return a.ModelPath
	}
	return filepath.Join(a.Dir, modelFile.Name)
}

// Installed reports whether llama.cpp and the model are both in place.
func (a *AI) Installed() bool {
	st, err := os.Stat(a.modelPath())
	return a.serverExe() != "" && err == nil && (a.ModelPath != "" || st.Size() == modelFile.Size)
}

// Status is what the app and the tray show.
func (a *AI) Status() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := a.state
	if st == "" || st == "missing" || st == "ready" {
		if a.Installed() {
			st = "ready"
		} else {
			st = "missing"
		}
		if a.proc != nil {
			st = "running"
		}
	}
	out := map[string]any{"state": st, "model": ModelLabel, "gpu": hasNvidia(), "downloadGB": 7.7}
	boost := map[string]any{"ready": a.draftReady(), "on": a.proc != nil && a.draftOn}
	if a.boostDl {
		boost["downloading"] = map[string]any{"done": a.progDone, "total": a.progAll, "speed": int64(a.speed)}
	}
	if a.boostErr != "" {
		boost["error"] = a.boostErr
	}
	if a.noDraft {
		boost["off"] = "not enough graphics memory"
	}
	out["boost"] = boost
	if a.tokPerSec > 0 {
		out["speed"] = map[string]any{"tokensPerSec": int(a.tokPerSec + 0.5), "accepted": int(a.accept*100 + 0.5)}
	}
	if a.errMsg != "" {
		out["error"] = a.errMsg
	}
	if a.state == "downloading" {
		out["progress"] = map[string]any{"done": a.progDone, "total": a.progAll, "what": a.progWhat, "speed": int64(a.speed)}
	}
	return out
}

func (a *AI) set(state, msg string) {
	a.mu.Lock()
	a.state, a.errMsg = state, msg
	a.mu.Unlock()
}

// Install downloads llama.cpp and the model (about 7.7 GB together). It runs in the background; Status shows progress.
func (a *AI) Install() {
	a.mu.Lock()
	if a.state == "downloading" {
		a.mu.Unlock()
		return
	}
	a.state, a.errMsg = "downloading", ""
	a.mu.Unlock()
	go func() {
		if err := a.install(); err != nil {
			a.logf("AI download failed: %v", err)
			a.set("error", err.Error())
			return
		}
		a.logf("The AI (%s) is downloaded and ready", ModelLabel)
		a.set("ready", "")
		a.GetBoost()
	}()
}

func (a *AI) install() error {
	os.MkdirAll(a.Dir, 0o755)
	if a.serverExe() == "" && a.ServerExe == "" {
		lldir := filepath.Join(a.Dir, "llama")
		os.RemoveAll(lldir) // an older or broken copy
		os.MkdirAll(lldir, 0o755)
		for _, d := range llamaFiles {
			p := filepath.Join(a.Dir, d.Name)
			if err := a.get(d, p, "the AI engine (llama.cpp)"); err != nil {
				return err
			}
			if err := unzip(p, lldir); err != nil {
				return fmt.Errorf("could not unpack the AI engine: %v", err)
			}
			os.Remove(p)
		}
		os.WriteFile(filepath.Join(lldir, "installed-"+llamaTag+".txt"), []byte(llamaTag+"\n"), 0o644)
	}
	if st, err := os.Stat(a.modelPath()); err != nil || st.Size() != modelFile.Size {
		if err := a.get(modelFile, a.modelPath(), "the "+ModelLabel+" model"); err != nil {
			return err
		}
	}
	return nil
}

// Downloads are split into parts fetched over several connections at once: one connection to a download server is
// usually capped far below a fast home connection. Finished parts are remembered in <file>.part.done, so an
// interrupted download (or an update of the helper) continues where it stopped.
var (
	partSize int64 = 32 << 20
	conns          = 8
)

// get downloads one file and checks its checksum.
func (a *AI) get(d download, dest, what string) error {
	size, ok := probeRanges(d.URL)
	if !ok || size <= 0 || (d.Size > 0 && size != d.Size) {
		return a.getSingle(d, dest, what)
	}
	part, doneFile := dest+".part", dest+".part.done"
	n := int((size + partSize - 1) / partSize)
	done := make([]bool, n)
	if b, err := os.ReadFile(doneFile); err == nil && len(b) == n {
		for i := range done {
			done[i] = b[i] == '1'
		}
	} else if st, err := os.Stat(part); err == nil {
		// A partial file from a one-connection download: everything before its end is already there.
		for i := range done {
			done[i] = int64(i+1)*partSize <= st.Size()
		}
	}
	f, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	if err := f.Truncate(size); err != nil {
		f.Close()
		return fmt.Errorf("could not make room for %s: %v", what, err)
	}
	var have int64
	for i, ok := range done {
		if ok {
			have += partLen(i, size)
		}
	}
	a.mu.Lock()
	a.progWhat, a.progDone, a.progAll = what, have, size
	a.speedAt, a.speedBytes, a.speed = time.Now(), have, 0
	a.mu.Unlock()

	var mu sync.Mutex
	saveDone := func() {
		b := make([]byte, n)
		for i, ok := range done {
			b[i] = '0'
			if ok {
				b[i] = '1'
			}
		}
		os.WriteFile(doneFile, b, 0o644)
	}
	jobs := make(chan int)
	var firstErr error
	var wg sync.WaitGroup
	for w := 0; w < conns; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				var err error
				for try := 0; try < 4; try++ {
					if err = a.fetchPart(d.URL, f, int64(i)*partSize, partLen(i, size)); err == nil {
						break
					}
					time.Sleep(time.Duration(try+1) * 2 * time.Second)
				}
				mu.Lock()
				if err != nil && firstErr == nil {
					firstErr = err
				}
				if err == nil {
					done[i] = true
					saveDone()
				}
				mu.Unlock()
			}
		}()
	}
	for i := 0; i < n; i++ {
		mu.Lock()
		stop := firstErr != nil
		mu.Unlock()
		if stop {
			break
		}
		if !done[i] {
			jobs <- i
		}
	}
	close(jobs)
	wg.Wait()
	f.Sync()
	f.Close()
	if firstErr != nil {
		return fmt.Errorf("the download of %s was interrupted (%v); try again and it continues where it stopped", what, firstErr)
	}
	a.mu.Lock()
	a.progWhat = "checking " + what
	a.mu.Unlock()
	sum, err := fileSHA(part)
	if err != nil {
		return err
	}
	if sum != d.SHA {
		os.Remove(part)
		os.Remove(doneFile)
		return fmt.Errorf("%s did not match its checksum, so it was deleted; try again", what)
	}
	os.Remove(doneFile)
	os.Remove(dest)
	return os.Rename(part, dest)
}

func partLen(i int, size int64) int64 {
	start := int64(i) * partSize
	if start+partSize > size {
		return size - start
	}
	return partSize
}

var dlClient = &http.Client{Timeout: 0, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConnsPerHost: 16,
	ResponseHeaderTimeout: time.Minute, IdleConnTimeout: 90 * time.Second}}

// probeRanges asks for the first byte to learn the file size and whether the server can send parts.
func probeRanges(url string) (int64, bool) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "PhylactoryHelper")
	req.Header.Set("Range", "bytes=0-0")
	resp, err := dlClient.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 16))
	if resp.StatusCode != http.StatusPartialContent {
		return 0, false
	}
	cr := resp.Header.Get("Content-Range") // bytes 0-0/12345
	i := strings.LastIndex(cr, "/")
	if i < 0 {
		return 0, false
	}
	size, err := strconv.ParseInt(cr[i+1:], 10, 64)
	return size, err == nil
}

// fetchPart downloads bytes [off, off+n) into f.
func (a *AI) fetchPart(url string, f *os.File, off, n int64) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "PhylactoryHelper")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, off+n-1))
	resp, err := dlClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("the server answered %d", resp.StatusCode)
	}
	buf := make([]byte, 256<<10)
	var got int64
	for got < n {
		k, rerr := resp.Body.Read(buf)
		if k > 0 {
			if int64(k) > n-got {
				k = int(n - got)
			}
			if _, werr := f.WriteAt(buf[:k], off+got); werr != nil {
				a.addProgress(-got)
				return werr
			}
			got += int64(k)
			a.addProgress(int64(k))
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			a.addProgress(-got)
			return rerr
		}
	}
	if got != n {
		a.addProgress(-got)
		return fmt.Errorf("a part ended early (%d of %d bytes)", got, n)
	}
	return nil
}

// addProgress counts downloaded bytes and keeps a smoothed speed for the status.
func (a *AI) addProgress(n int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.progDone += n
	if dt := time.Since(a.speedAt); dt >= 2*time.Second {
		inst := float64(a.progDone-a.speedBytes) / dt.Seconds()
		if a.speed == 0 {
			a.speed = inst
		} else {
			a.speed = 0.6*a.speed + 0.4*inst
		}
		a.speedAt, a.speedBytes = time.Now(), a.progDone
	}
}

// getSingle downloads over one connection (used when the server cannot send parts), resuming a partial file.
func (a *AI) getSingle(d download, dest, what string) error {
	part := dest + ".part"
	var have int64
	if st, err := os.Stat(part); err == nil {
		have = st.Size()
	}
	req, _ := http.NewRequest("GET", d.URL, nil)
	req.Header.Set("User-Agent", "PhylactoryHelper")
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	resp, err := (&http.Client{Timeout: 0}).Do(req)
	if err != nil {
		return fmt.Errorf("could not download %s: %v", what, err)
	}
	defer resp.Body.Close()
	flag := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	switch resp.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK:
		have = 0
		flag = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	case http.StatusRequestedRangeNotSatisfiable:
		have = 0
		os.Remove(part)
		return a.getSingle(d, dest, what)
	default:
		return fmt.Errorf("could not download %s (the server answered %d)", what, resp.StatusCode)
	}
	total := have + resp.ContentLength
	if resp.ContentLength < 0 {
		total = d.Size
	}
	f, err := os.OpenFile(part, flag, 0o644)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.progWhat, a.progDone, a.progAll = what, have, total
	a.speedAt, a.speedBytes, a.speed = time.Now(), have, 0
	a.mu.Unlock()
	buf := make([]byte, 1<<20)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return fmt.Errorf("could not save %s: %v", what, werr)
			}
			a.addProgress(int64(n))
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return fmt.Errorf("the download of %s was cut off; try again and it continues where it stopped", what)
		}
	}
	f.Close()
	a.mu.Lock()
	a.progWhat = "checking " + what
	a.mu.Unlock()
	sum, err := fileSHA(part)
	if err != nil {
		return err
	}
	if sum != d.SHA {
		os.Remove(part)
		return fmt.Errorf("%s did not match its checksum, so it was deleted; try again", what)
	}
	os.Remove(dest)
	return os.Rename(part, dest)
}

func fileSHA(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func unzip(zp, dir string) error {
	zr, err := zip.OpenReader(zp)
	if err != nil {
		return err
	}
	defer zr.Close()
	root := filepath.Clean(dir) + string(os.PathSeparator)
	for _, f := range zr.File {
		p := filepath.Join(dir, f.Name)
		if !strings.HasPrefix(filepath.Clean(p)+string(os.PathSeparator), root) && filepath.Clean(p) != filepath.Clean(dir) {
			continue // never write outside the folder
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(p, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(p)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(w, rc)
		rc.Close()
		w.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// Warm starts loading the AI in the background, so the next question doesn't wait for it.
// It reports false when the AI isn't downloaded yet.
func (a *AI) Warm() bool {
	if !a.Installed() {
		return false
	}
	go func() {
		if _, err := a.ensure(); err != nil {
			a.logf("Warming up the AI failed: %v", err)
		}
	}()
	return true
}

// ensure starts llama-server if it is not running and waits until the model is loaded.
// A question that arrives while a warm-up is loading waits for it instead of starting a second copy.
func (a *AI) ensure() (int, error) {
	a.load.Lock()
	defer a.load.Unlock()
	a.mu.Lock()
	if a.proc != nil {
		a.last = time.Now()
		p := a.port
		a.mu.Unlock()
		return p, nil
	}
	a.mu.Unlock()
	exe := a.serverExe()
	if exe == "" || !a.Installed() {
		return 0, errors.New("the AI is not downloaded yet")
	}
	// Full graphics card first; if that fails (another program, such as WorkMation's reader, may hold the memory),
	// part of the model goes to the graphics card and the rest runs on the processor.
	var lastErr error
	if a.draftReady() && !a.noDraft && hasNvidia() {
		port, err := a.start(exe, "99", true)
		if err == nil {
			return port, nil
		}
		a.noDraft = true // most likely not enough graphics memory with something else running; plain load from here on
		a.logf("Loading the AI with the speed boost failed (%v); loading it without", err)
	}
	for _, layers := range []string{"99", "24", "0"} {
		port, err := a.start(exe, layers, false)
		if err == nil {
			return port, nil
		}
		lastErr = err
		a.logf("Loading the AI with %s graphics card layers failed: %v", layers, err)
	}
	return 0, lastErr
}

func (a *AI) start(exe, layers string, draft bool) (int, error) {
	t0 := time.Now()
	a.set("loading", "")
	defer func() {
		a.mu.Lock()
		if a.state == "loading" {
			a.state = ""
		}
		a.mu.Unlock()
	}()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	args := []string{"-m", a.modelPath(), "-ngl", layers, "-c", strconv.Itoa(ctxSize), "-np", "1", "--jinja",
		"--host", "127.0.0.1", "--port", strconv.Itoa(port)}
	if draft {
		args = append(args, "-md", a.draftPath(), "-ngld", "99", "--spec-draft-n-max", "8")
	}
	c := exec.Command(exe, args...)
	c.Dir = filepath.Dir(exe)
	hideCmd(c)
	os.MkdirAll(a.Dir, 0o755)
	logf, _ := os.Create(filepath.Join(a.Dir, "ai.log"))
	if logf != nil {
		c.Stdout, c.Stderr = logf, logf
	}
	if err := c.Start(); err != nil {
		return 0, fmt.Errorf("the AI could not start: %v", err)
	}
	tieToApp(c)
	done := make(chan struct{})
	go func() {
		c.Wait()
		if logf != nil {
			logf.Close()
		}
		close(done)
		a.mu.Lock()
		if a.proc == c {
			a.proc = nil
		}
		a.mu.Unlock()
	}()
	deadline := time.Now().Add(4 * time.Minute)
	cl := http.Client{Timeout: 2 * time.Second}
	for {
		select {
		case <-done:
			return 0, errors.New("the AI stopped while loading")
		default:
		}
		if r, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port)); err == nil {
			r.Body.Close()
			if r.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(deadline) {
			c.Process.Kill()
			return 0, errors.New("the AI took too long to load")
		}
		time.Sleep(500 * time.Millisecond)
	}
	a.mu.Lock()
	a.proc, a.port, a.last, a.gpu, a.draftOn = c, port, time.Now(), layers != "0", draft
	a.mu.Unlock()
	boost := ""
	if draft {
		boost = ", speed boost on"
	}
	a.logf("AI loaded in %.1f s (%s graphics card layers%s)", time.Since(t0).Seconds(), layers, boost)
	return port, nil
}

// Watch closes the AI after aiIdle without a question, freeing the graphics card.
func (a *AI) Watch() {
	for i := 0; ; i++ {
		time.Sleep(time.Minute)
		if i == 1 || i%60 == 0 { // two minutes after start, then hourly (retries a failed download)
			a.GetBoost()
		}
		a.mu.Lock()
		if a.proc != nil && time.Since(a.last) > aiIdle {
			a.proc.Process.Kill()
			a.proc = nil
			go a.logf("Closed the AI after %d idle minutes (graphics card freed)", int(aiIdle.Minutes()))
		}
		a.mu.Unlock()
	}
}

// Stop closes the AI now.
func (a *AI) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.proc != nil {
		a.proc.Process.Kill()
		a.proc = nil
	}
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Chat streams an answer. onText gets the visible answer as it grows; onThinking is called while the model reasons.
// Cancelling ctx (the phone went away) stops the AI at once, so it is free for the next question.
func (a *AI) Chat(ctx context.Context, msgs []chatMsg, maxTokens int, think bool, onThinking func(), onText func(string)) error {
	port, err := a.ensure()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{
		"messages": msgs, "stream": true, "temperature": 0.3, "top_p": 0.9, "top_k": 40, "max_tokens": maxTokens, // low temperature: steadier, more literal rules answers
		"chat_template_kwargs": map[string]any{"enable_thinking": think}, "cache_prompt": true,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("the AI did not answer: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
		return fmt.Errorf("the AI answered %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var raw strings.Builder
	shown := 0
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}
		var ev struct {
			Timings *struct {
				PerSec   float64 `json:"predicted_per_second"`
				Draft    int     `json:"draft_n"`
				Accepted int     `json:"draft_n_accepted"`
			} `json:"timings"`
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					Reasoning string `json:"reasoning_content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		if t := ev.Timings; t != nil && t.PerSec > 0 {
			a.mu.Lock()
			a.tokPerSec, a.accept = t.PerSec, 0
			if t.Draft > 0 {
				a.accept = float64(t.Accepted) / float64(t.Draft)
			}
			a.mu.Unlock()
		}
		if len(ev.Choices) == 0 {
			continue
		}
		d := ev.Choices[0].Delta
		if d.Reasoning != "" && onThinking != nil {
			onThinking()
		}
		if d.Content == "" {
			continue
		}
		raw.WriteString(d.Content)
		vis, thinking := visible(raw.String())
		if thinking && onThinking != nil {
			onThinking()
		}
		if len(vis) > shown {
			onText(vis[shown:])
			shown = len(vis)
		}
		a.mu.Lock()
		a.last = time.Now()
		a.mu.Unlock()
	}
	return sc.Err()
}

// visible removes Gemma's thought block (<|channel>thought ... <channel|>) when the server leaves it in the text.
// It reports whether the model is still thinking.
func visible(s string) (string, bool) {
	const open, closeTag = "<|channel>", "<channel|>"
	t := strings.TrimLeft(s, " \n")
	if strings.HasPrefix(t, open) || (len(t) < len(open) && strings.HasPrefix(open, t)) {
		i := strings.Index(t, closeTag)
		if i < 0 {
			return "", true
		}
		return strings.TrimLeft(t[i+len(closeTag):], " \n"), false
	}
	return s, false
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
