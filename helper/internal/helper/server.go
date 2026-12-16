package helper

// The helper's web API, used by the MTG Officiated app on your phone through Tailscale:
//   GET  /api/ping    -> "phylactory-helper"
//   GET  /api/status  -> version, AI state, data dates
//   POST /api/setup   -> download the AI (once)
//   POST /api/ask     -> answer a rules question, streamed as server-sent events
//   POST /api/warm    -> load the AI now, so the next question does not wait for it
//   GET  /api/deck    -> a deck from an Archidekt link (?url=...), for the app's deck import
//   POST /api/quit    -> close the helper (this PC only; used by the installer)

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Port is the helper's local port (WorkMation uses 8787). Tailscale serves it on https://<pc>.<tailnet>.ts.net:8443.
const (
	Port      = 8790
	HTTPSPort = 8443
	PingReply = "phylactory-helper"
)

// Origins allowed to call the helper from a browser.
var allowedOrigins = []string{"https://sad-csharp.github.io"}

type Server struct {
	Tables *Tables
	Push   *Push
	// TableShare turns the internet door for game tables on or off (Tailscale Funnel; Windows only) and reports it.
	TableShare func(on *bool) (url, state string)
	Root       string
	Version    string
	Site       string
	Store      *Store
	AI         *AI
	Updater    *Updater
	OnQuit     func()

	logMu   sync.Mutex
	lines   []string
	lastUse time.Time
}

func (s *Server) dataDir() string { return filepath.Join(s.Root, "data") }

// Init sets up the knowledge store and the AI. Call before Listen.
func (s *Server) Init() {
	if s.Site == "" {
		s.Site = DefaultSite
	}
	os.MkdirAll(s.dataDir(), 0o755)
	s.Store = NewStore(s.Site, filepath.Join(s.dataDir(), "cache"), s.Logf)
	if s.AI == nil {
		s.AI = &AI{}
	}
	s.AI.Dir = filepath.Join(s.dataDir(), "ai")
	s.AI.Log = s.Logf
	go func() {
		for {
			if err := s.Store.Load(); err != nil {
				s.Logf("%v (trying again in 10 minutes)", err)
				time.Sleep(10 * time.Minute)
				continue
			}
			time.Sleep(12 * time.Hour)
		}
	}()
	go s.AI.Watch()
	if s.Tables == nil {
		s.Tables = NewTables()
	}
	s.Push = &Push{Dir: filepath.Join(s.dataDir(), "push"), Site: s.siteURL, Log: s.Logf, Get: httpGet}
	s.Push.Send = s.Push.DefaultSend
	if err := s.Push.Load(); err != nil {
		s.Logf("Alerts unavailable: %v", err)
		s.Push = nil
	} else {
		go s.Push.Watch()
	}
}

func httpGet(url string) ([]byte, error) {
	c := &http.Client{Timeout: 60 * time.Second}
	r, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("%s: %s", url, r.Status)
	}
	return io.ReadAll(io.LimitReader(r.Body, 32<<20))
}

// tables: GET reports whether other phones can reach game tables; POST {"on": true|false} turns that on or off.
func (s *Server) tablesAPI(w http.ResponseWriter, r *http.Request) {
	if s.TableShare == nil {
		writeJSON(w, map[string]any{"on": false, "url": "", "state": "Sharing games needs the helper on Windows."})
		return
	}
	var on *bool
	if r.Method == http.MethodPost {
		var in struct {
			On bool `json:"on"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		on = &in.On
	}
	url, state := s.TableShare(on)
	writeJSON(w, map[string]any{"on": url != "", "url": url, "state": state})
}

// Logf writes to data/helper.log (kept small) and to the recent lines shown in the tray.
func (s *Server) Logf(format string, a ...any) {
	line := time.Now().Format("2006-01-02 15:04:05") + "  " + fmt.Sprintf(format, a...)
	s.logMu.Lock()
	defer s.logMu.Unlock()
	s.lines = append(s.lines, line)
	if len(s.lines) > 200 {
		s.lines = s.lines[len(s.lines)-200:]
	}
	p := filepath.Join(s.dataDir(), "helper.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 2<<20 {
		os.Rename(p, p+".old")
	}
	if f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		f.WriteString(line + "\r\n")
		f.Close()
	}
}

// Idle is how long since anyone asked a question (the updater waits for a quiet moment).
func (s *Server) Idle() time.Duration {
	if s.AI != nil && s.AI.Status()["state"] == "downloading" {
		return 0 // an update would interrupt the AI download
	}
	s.logMu.Lock()
	defer s.logMu.Unlock()
	if s.lastUse.IsZero() {
		return time.Hour
	}
	return time.Since(s.lastUse)
}

func (s *Server) Listen() (net.Listener, error) {
	return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", Port))
}

func (s *Server) Serve(l net.Listener) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, PingReply) })
	mux.HandleFunc("/api/status", s.status)
	mux.HandleFunc("/api/setup", s.setup)
	mux.HandleFunc("/api/ask", s.ask)
	mux.HandleFunc("/api/warm", s.warm)
	mux.HandleFunc("/api/deck", s.deck)
	mux.HandleFunc("/api/backup", s.backup)
	mux.HandleFunc("/api/push/", s.pushAPI)
	mux.HandleFunc("/api/tables", s.tablesAPI)
	mux.HandleFunc("/api/quit", s.quit)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><meta name="viewport" content="width=device-width"><title>Phylactory Helper</title>`+
			`<body style="font:16px system-ui;background:#2e1f14;color:#f5ecdf;padding:24px"><h1>Phylactory Helper %s</h1>`+
			`<p>This is the local AI for MTG Officiated. Open <a style="color:#8fc0ff" href="%s#ask">MTG Officiated</a>, go to the Ask tab, and paste this page's address.</p>`, s.Version, s.Site)
	})
	srv := &http.Server{Handler: s.cors(mux), ReadHeaderTimeout: 20 * time.Second}
	return srv.Serve(l)
}

func (s *Server) cors(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" {
			ok := strings.HasPrefix(o, "http://localhost:") || strings.HasPrefix(o, "http://127.0.0.1:")
			for _, a := range allowedOrigins {
				ok = ok || o == a
			}
			if ok {
				w.Header().Set("Access-Control-Allow-Origin", o)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
				w.Header().Set("Access-Control-Max-Age", "600")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"app": PingReply, "version": s.Version, "ai": s.AI.Status(), "backup": true, "push": s.Push != nil, "tables": true}
	if k := s.Store.Get(); k != nil {
		out["rules"] = k.Effective
		out["cards"] = k.Updated
	}
	writeJSON(w, out)
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if !s.AI.Installed() {
		s.Logf("Downloading the AI (requested from %s)", who(r))
		s.AI.Install()
	}
	writeJSON(w, s.AI.Status())
}

// fromThisPC is true only for requests made on the PC itself, not ones Tailscale passes on from a phone.
func fromThisPC(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return (host == "127.0.0.1" || host == "::1") && r.Header.Get("Tailscale-User-Login") == "" && r.Header.Get("X-Forwarded-For") == ""
}

func who(r *http.Request) string {
	if u := r.Header.Get("Tailscale-User-Login"); u != "" {
		return u
	}
	return "this PC"
}

func (s *Server) quit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !fromThisPC(r) {
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	io.WriteString(w, "bye")
	if s.OnQuit != nil {
		go func() { time.Sleep(200 * time.Millisecond); s.OnQuit() }()
	}
}

type askReq struct {
	Question string   `json:"question"`
	Cards    []string `json:"cards"`
	Think    bool     `json:"think"` // reason step by step first: slower, for tricky stacks
	Deck     string   `json:"deck"`  // the deck the player has open in the app: context only, not searched for sources
	History  []struct {
		Q string `json:"q"`
		A string `json:"a"`
	} `json:"history"`
}

// systemPrompt is the judge's brief. Gemma 4 reasons first only when <|think|> leads the prompt; ask adds it on request.
const systemPrompt = `You are a certified Magic: The Gathering rules judge helping a player during a casual Commander game.

Answer ONLY from the SOURCES given with the question: Comprehensive Rules excerpts, Oracle card text and rulings. Do not rely on memory for card text or rules. If the sources do not settle the question, say exactly what is missing instead of guessing.

Every rules claim must cite its rule number in square brackets, like [702.19b] or [608.2b]. Cite a card ruling as [ruling: Card Name]. Only cite numbers that appear in the SOURCES.

Format the answer in plain text:
**Answer:** one or two sentences with the result.
**How it works:** short numbered steps, each ending with the rule or ruling that supports it. For a stack, list it bottom to top, then resolve from the top down; after each item resolves, note any state-based actions and new triggers (active player's triggers go on the stack first), then who gets priority.
Remember: damage never changes a creature's power or toughness; a creature is destroyed when the damage marked on it is at least its toughness.
Keep it under 250 words. Use the exact card names.`

func (s *Server) ask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var q askReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&q); err != nil || strings.TrimSpace(q.Question) == "" {
		http.Error(w, "send a question", http.StatusBadRequest)
		return
	}
	q.Question = strings.TrimSpace(q.Question)
	if len(q.Question) > 4000 {
		q.Question = q.Question[:4000]
	}
	fl, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	var wmu sync.Mutex // the keep-alive below writes from another goroutine
	send := func(v map[string]any) {
		b, _ := json.Marshal(v)
		wmu.Lock()
		defer wmu.Unlock()
		fmt.Fprintf(w, "data: %s\n\n", b)
		if fl != nil {
			fl.Flush()
		}
	}
	// Keep-alive: a comment line every 10 s, so the phone can tell a slow answer (model loading, thinking)
	// from a PC that went to sleep. The app ignores lines that don't start with "data: ".
	stopPing := make(chan struct{})
	defer close(stopPing)
	go func() {
		tk := time.NewTicker(10 * time.Second)
		defer tk.Stop()
		for {
			select {
			case <-stopPing:
				return
			case <-r.Context().Done():
				return
			case <-tk.C:
				wmu.Lock()
				fmt.Fprint(w, ": ping\n\n")
				if fl != nil {
					fl.Flush()
				}
				wmu.Unlock()
			}
		}
	}()
	fail := func(msg string) { send(map[string]any{"t": "error", "text": msg}) }

	if !s.AI.ask.TryLock() {
		fail("The helper is answering another question. Try again in a moment.")
		return
	}
	defer s.AI.ask.Unlock()
	s.logMu.Lock()
	s.lastUse = time.Now()
	s.logMu.Unlock()

	if !s.AI.Installed() {
		fail("The AI is not downloaded yet. Tap Download the AI first.")
		return
	}
	if s.Store.Get() == nil {
		if err := s.Store.Load(); err != nil {
			fail("The helper could not load the rules: " + err.Error())
			return
		}
	}
	send(map[string]any{"t": "status", "text": "Looking up the rules and cards"})
	budget, maxTokens, prompt := 20000, 1200, systemPrompt // fast: fewer sources to read, no reasoning pass
	if q.Think {
		budget, maxTokens, prompt = 30000, 4096, "<|think|>"+systemPrompt
	}
	ctx := s.Store.Gather(q.Question, q.Cards, budget)
	cards, rules := []string{}, []string{} // never null in the JSON the app reads
	var src strings.Builder
	src.WriteString("SOURCES\n\n")
	if len(ctx.Cards) > 0 {
		src.WriteString("## Cards (Oracle text)\n")
		for _, c := range ctx.Cards {
			cards = append(cards, c.Name)
			src.WriteString(CardText(c, 12) + "\n")
		}
	}
	src.WriteString("## Comprehensive Rules\n")
	for _, ru := range ctx.Rules {
		if !strings.HasPrefix(ru.ID, "Glossary") {
			rules = append(rules, ru.ID)
		}
		src.WriteString("[" + ru.ID + "] " + ru.Text + "\n")
	}
	send(map[string]any{"t": "sources", "cards": cards, "rules": rules})
	s.Logf("Question from %s: %q (%d cards, %d rules)", who(r), trim(q.Question, 120), len(cards), len(rules))

	msgs := []chatMsg{{Role: "system", Content: prompt}}
	for i, h := range q.History {
		if i >= 3 {
			break
		}
		msgs = append(msgs, chatMsg{Role: "user", Content: trim(h.Q, 1500)}, chatMsg{Role: "assistant", Content: trim(h.A, 2500)})
	}
	deck := ""
	if d := strings.TrimSpace(q.Deck); d != "" {
		// The list is background, so it is not searched for rules or card text (that would fill the sources
		// with cards the question isn't about); cards named in the question are looked up as usual.
		deck = "MY DECK (background only; card text is in the SOURCES only for cards the question names):\n" + trim(d, 4000) + "\n\n"
	}
	msgs = append(msgs, chatMsg{Role: "user", Content: src.String() + "\n" + deck + "QUESTION: " + q.Question})

	if s.AI.Status()["state"] != "running" {
		send(map[string]any{"t": "status", "text": "Waking up the AI on your PC (a few seconds)"})
	}
	thinkingSent := false
	t0 := time.Now()
	n := 0
	var full strings.Builder
	err := s.AI.Chat(r.Context(), msgs, maxTokens, q.Think, func() {
		if !thinkingSent {
			thinkingSent = true
			send(map[string]any{"t": "status", "text": "Thinking it through"})
		}
	}, func(delta string) {
		n += len(delta)
		full.WriteString(delta)
		send(map[string]any{"t": "text", "text": delta})
	})
	if r.Context().Err() != nil {
		s.Logf("The phone stopped waiting; answer cancelled after %.1f s", time.Since(t0).Seconds())
		return
	}
	if err != nil {
		s.Logf("Answer failed: %v", err)
		fail(err.Error())
		return
	}
	if n == 0 {
		fail("The AI did not write an answer. Try asking again.")
		return
	}
	// Accuracy check: every rule number must exist and be among the rules it was given. If not, it rewrites once.
	if bad := s.badCitations(full.String(), rules); len(bad) > 0 {
		s.Logf("Answer cited rules it wasn't given (%s); rewriting", strings.Join(bad, ", "))
		send(map[string]any{"t": "status", "text": "Double-checking the rule numbers"})
		fix := append(msgs, chatMsg{Role: "assistant", Content: full.String()},
			chatMsg{Role: "user", Content: "These rule numbers are not in the SOURCES: " + strings.Join(bad, ", ") + ". Rewrite your whole answer in the same format, citing only rule numbers that appear in the SOURCES. Keep everything else that is correct."})
		started := false
		if err := s.AI.Chat(r.Context(), fix, maxTokens, false, nil, func(delta string) {
			if !started {
				started = true
				send(map[string]any{"t": "replace"})
			}
			send(map[string]any{"t": "text", "text": delta})
		}); err != nil {
			s.Logf("Rewrite failed: %v", err)
		}
	}
	s.Logf("Answered in %.1f s (think: %v)", time.Since(t0).Seconds(), q.Think)
	send(map[string]any{"t": "done"})
}

var ruleRef = regexp.MustCompile(`\b\d{3}\.\d+[a-z]?\b`)

// badCitations lists rule numbers in an answer that aren't among the rules the AI was given (and so may be made up).
func (s *Server) badCitations(answer string, given []string) []string {
	ok := map[string]bool{}
	for _, id := range given {
		ok[id] = true
		ok[strings.TrimRight(id, "abcdefghijklmnopqrstuvwxyz")] = true // citing 702.19 when given 702.19b is fine
	}
	k := s.Store.Get()
	var bad []string
	seen := map[string]bool{}
	for _, id := range ruleRef.FindAllString(answer, -1) {
		if seen[id] {
			continue
		}
		seen[id] = true
		if ok[id] || ok[strings.TrimRight(id, "abcdefghijklmnopqrstuvwxyz")] {
			continue
		}
		if k != nil && k.HasRule(id) {
			continue // a real rule it knew from the rules text it was given (e.g. a cross-reference)
		}
		bad = append(bad, id)
	}
	return bad
}

// warm loads the AI in the background when the app opens, so the first question is answered right away.
func (s *Server) warm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{"warming": s.AI.Warm()})
}

func trim(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// StopRunning asks a running helper on this PC to close, then force-closes it with kill. It reports whether one was running.
func StopRunning(kill func(exe string) bool) bool {
	cl := http.Client{Timeout: 2 * time.Second}
	was := false
	base := fmt.Sprintf("http://127.0.0.1:%d", Port)
	if r, err := cl.Get(base + "/api/ping"); err == nil {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
		r.Body.Close()
		if strings.TrimSpace(string(b)) == PingReply {
			was = true
			if q, err := cl.Post(base+"/api/quit", "text/plain", strings.NewReader("")); err == nil {
				q.Body.Close()
			}
			for i := 0; i < 20; i++ {
				if r, err := cl.Get(base + "/api/ping"); err == nil {
					r.Body.Close()
					time.Sleep(300 * time.Millisecond)
					continue
				}
				break
			}
		}
	}
	if kill != nil && kill("PhylactoryHelper.exe") {
		was = true
		time.Sleep(time.Second)
	}
	return was
}
