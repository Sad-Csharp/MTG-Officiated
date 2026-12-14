package helper

// The local AI: llama.cpp's llama-server running Google's Gemma 4 12B (QAT Q4_0, Apache 2.0) on the PC's graphics
// card. Both are downloaded once, on request, into data/ai and checked against pinned checksums. The model is loaded
// when a question comes in and closed after 15 idle minutes, so it only holds graphics card memory while in use.

import (
	"archive/zip"
	"bufio"
	"bytes"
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
)

const (
	ModelLabel = "Gemma 4 12B"
	aiIdle     = 15 * time.Minute
	ctxSize    = 16384
)

// AI manages the download, the llama-server process and the questions.
type AI struct {
	Dir string // data/ai
	Log func(format string, a ...any)
	// Overrides for testing on other systems.
	ServerExe string
	ModelPath string

	mu       sync.Mutex
	state    string // missing, downloading, ready, loading, running, error
	errMsg   string
	progDone int64
	progAll  int64
	progWhat string
	proc     *exec.Cmd
	port     int
	last     time.Time
	gpu      bool
	ask      sync.Mutex // one question at a time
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
	if a.errMsg != "" {
		out["error"] = a.errMsg
	}
	if a.state == "downloading" {
		out["progress"] = map[string]any{"done": a.progDone, "total": a.progAll, "what": a.progWhat}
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

// get downloads one file (resuming a partial download) and checks its checksum.
func (a *AI) get(d download, dest, what string) error {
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
		return a.get(d, dest, what)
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
	a.mu.Unlock()
	buf := make([]byte, 1<<20)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return fmt.Errorf("could not save %s: %v", what, werr)
			}
			a.mu.Lock()
			a.progDone += int64(n)
			a.mu.Unlock()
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

// ensure starts llama-server if it is not running and waits until the model is loaded.
func (a *AI) ensure() (int, error) {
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
	for _, layers := range []string{"99", "24", "0"} {
		port, err := a.start(exe, layers)
		if err == nil {
			return port, nil
		}
		lastErr = err
		a.logf("Loading the AI with %s graphics card layers failed: %v", layers, err)
	}
	return 0, lastErr
}

func (a *AI) start(exe, layers string) (int, error) {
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
	c := exec.Command(exe, "-m", a.modelPath(), "-ngl", layers, "-c", strconv.Itoa(ctxSize), "-np", "1", "--jinja",
		"--host", "127.0.0.1", "--port", strconv.Itoa(port))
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
	a.proc, a.port, a.last, a.gpu = c, port, time.Now(), layers != "0"
	a.mu.Unlock()
	a.logf("AI loaded in %.1f s (%s graphics card layers)", time.Since(t0).Seconds(), layers)
	return port, nil
}

// Watch closes the AI after aiIdle without a question, freeing the graphics card.
func (a *AI) Watch() {
	for {
		time.Sleep(time.Minute)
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
func (a *AI) Chat(msgs []chatMsg, maxTokens int, onThinking func(), onText func(string)) error {
	port, err := a.ensure()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{
		"messages": msgs, "stream": true, "temperature": 0.7, "top_p": 0.95, "top_k": 64, "max_tokens": maxTokens,
		"chat_template_kwargs": map[string]any{"enable_thinking": true},
	})
	resp, err := http.Post(fmt.Sprintf("http://127.0.0.1:%d/v1/chat/completions", port), "application/json", bytes.NewReader(body))
	if err != nil {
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
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					Reasoning string `json:"reasoning_content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil || len(ev.Choices) == 0 {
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
