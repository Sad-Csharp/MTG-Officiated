package helper

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Shared game tables: several phones see and change the same life counter. Tables live in memory only and are
// served on their own local port (TablePort). Only that port is opened to the internet (Tailscale Funnel on
// TableHTTPSPort), and only when you turn sharing on in the app, so nothing else on this PC is reachable that way.

const (
	TablePort      = 8791
	TableHTTPSPort = 10000
	maxTables      = 40
	maxTableState  = 64 << 10
	maxOpsPerPost  = 300
	tableIdle      = 12 * time.Hour
)

// A table op changes one value in the game state: "add" a number (life, counters: taps from two phones both count),
// "set" a value, or "del" a key. P is the path, e.g. ["life", 2] or ["p", 0, "name"].
type tableOp struct {
	T string `json:"t"`
	P []any  `json:"p"`
	V any    `json:"v,omitempty"`
}

type table struct {
	code    string
	state   map[string]any
	v       int
	acks    map[string]int // phone id -> last batch applied
	updated time.Time
	subs    map[chan []byte]struct{}
}

type Tables struct {
	mu sync.Mutex
	m  map[string]*table
}

func NewTables() *Tables { return &Tables{m: map[string]*table{}} }

// Codes avoid look-alike letters and digits, so they're easy to read out across a table.
const codeChars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func newCode() string {
	b := make([]byte, 6)
	rand.Read(b)
	for i := range b {
		b[i] = codeChars[int(b[i])%len(codeChars)]
	}
	return string(b)
}

func (t *table) snapshot() []byte {
	b, _ := json.Marshal(map[string]any{"v": t.v, "state": t.state, "acks": t.acks, "phones": len(t.subs)})
	return b
}

func (t *table) broadcast() {
	msg := t.snapshot()
	for c := range t.subs {
		select {
		case c <- msg:
		default: // a slow phone gets the next update instead
		}
	}
}

// applyOps changes the state by each op in turn. A bad op stops the batch with an error; ops before it stay applied.
func applyOps(st map[string]any, ops []tableOp) error {
	for _, op := range ops {
		if len(op.P) == 0 || len(op.P) > 6 {
			return errors.New("bad path")
		}
		var parent any = st
		for _, k := range op.P[:len(op.P)-1] {
			next, err := child(parent, k, true)
			if err != nil {
				return err
			}
			parent = next
		}
		last := op.P[len(op.P)-1]
		switch op.T {
		case "set":
			if err := put(parent, last, op.V); err != nil {
				return err
			}
		case "del":
			if m, ok := parent.(map[string]any); ok {
				if k, ok := last.(string); ok {
					delete(m, k)
				}
			}
		case "add":
			d, ok := op.V.(float64)
			if !ok {
				return errors.New("add needs a number")
			}
			cur, _ := child(parent, last, false)
			n, _ := cur.(float64)
			if err := put(parent, last, n+d); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown op %q", op.T)
		}
	}
	return nil
}

func index(k any) (int, bool) {
	switch v := k.(type) {
	case float64:
		return int(v), v == float64(int(v))
	case string:
		i, err := strconv.Atoi(v)
		return i, err == nil
	}
	return 0, false
}

// child returns parent[k]; with make, a missing map entry is created as an empty map.
func child(parent any, k any, make bool) (any, error) {
	switch p := parent.(type) {
	case map[string]any:
		key := fmt.Sprint(k)
		if v, ok := p[key]; ok && v != nil {
			return v, nil
		}
		if !make {
			return nil, nil
		}
		m := map[string]any{}
		p[key] = m
		return m, nil
	case []any:
		i, ok := index(k)
		if !ok || i < 0 || i >= len(p) {
			return nil, errors.New("index out of range")
		}
		return p[i], nil
	}
	return nil, errors.New("path goes through a value")
}

func put(parent any, k any, v any) error {
	switch p := parent.(type) {
	case map[string]any:
		p[fmt.Sprint(k)] = v
		return nil
	case []any:
		i, ok := index(k)
		if !ok || i < 0 || i >= len(p) {
			return errors.New("index out of range")
		}
		p[i] = v
		return nil
	}
	return errors.New("path goes through a value")
}

func (ts *Tables) get(code string) *table {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.m[strings.ToUpper(code)]
}

// Prune drops tables nobody has touched for 12 hours.
func (ts *Tables) Prune(now time.Time) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for k, t := range ts.m {
		if now.Sub(t.updated) > tableIdle && len(t.subs) == 0 {
			delete(ts.m, k)
		}
	}
}

func readJSON(r *http.Request, v any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, maxTableState+1))
	if err != nil {
		return err
	}
	if len(b) > maxTableState {
		return errors.New("too large")
	}
	return json.Unmarshal(b, v)
}

// Handler serves /table/new, /table/{code}, /table/{code}/ops and /table/{code}/live.
func (ts *Tables) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) < 2 || parts[0] != "table" {
			http.NotFound(w, r)
			return
		}
		if parts[1] == "new" && r.Method == http.MethodPost {
			var in struct {
				State map[string]any `json:"state"`
			}
			if err := readJSON(r, &in); err != nil || in.State == nil {
				http.Error(w, "send the game state", http.StatusBadRequest)
				return
			}
			ts.mu.Lock()
			if len(ts.m) >= maxTables {
				ts.mu.Unlock()
				http.Error(w, "too many tables", http.StatusServiceUnavailable)
				return
			}
			code := newCode()
			for ts.m[code] != nil {
				code = newCode()
			}
			t := &table{code: code, state: in.State, v: 1, acks: map[string]int{}, updated: time.Now(), subs: map[chan []byte]struct{}{}}
			ts.m[code] = t
			ts.mu.Unlock()
			writeJSON(w, map[string]any{"code": code, "v": 1})
			return
		}
		t := ts.get(parts[1])
		if t == nil {
			http.Error(w, "no table with that code (it may have ended)", http.StatusNotFound)
			return
		}
		switch {
		case len(parts) == 2 && r.Method == http.MethodGet:
			ts.mu.Lock()
			b := t.snapshot()
			ts.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Write(b)
		case len(parts) == 3 && parts[2] == "ops" && r.Method == http.MethodPost:
			var in struct {
				Ops   []tableOp `json:"ops"`
				Phone string    `json:"phone"`
				Seq   int       `json:"seq"`
			}
			if err := readJSON(r, &in); err != nil || len(in.Ops) > maxOpsPerPost || len(in.Phone) > 40 {
				http.Error(w, "bad ops", http.StatusBadRequest)
				return
			}
			ts.mu.Lock()
			if in.Phone != "" && in.Seq <= t.acks[in.Phone] { // already applied (a retry)
				v := t.v
				ts.mu.Unlock()
				writeJSON(w, map[string]any{"v": v})
				return
			}
			err := applyOps(t.state, in.Ops)
			if b, _ := json.Marshal(t.state); len(b) > maxTableState {
				err = errors.New("game too large")
			}
			if in.Phone != "" {
				if len(t.acks) > 20 {
					t.acks = map[string]int{}
				}
				t.acks[in.Phone] = in.Seq
			}
			t.v++
			t.updated = time.Now()
			t.broadcast()
			v := t.v
			ts.mu.Unlock()
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, map[string]any{"v": v})
		case len(parts) == 3 && parts[2] == "live" && r.Method == http.MethodGet:
			ts.live(w, r, t)
		default:
			http.NotFound(w, r)
		}
	})
}

// live streams the table: the whole state now and after every change, plus a keep-alive every 15 s.
func (ts *Tables) live(w http.ResponseWriter, r *http.Request, t *table) {
	fl, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	c := make(chan []byte, 8)
	ts.mu.Lock()
	t.subs[c] = struct{}{}
	t.broadcast() // everyone sees the new phone count
	first := t.snapshot()
	ts.mu.Unlock()
	defer func() {
		ts.mu.Lock()
		delete(t.subs, c)
		t.broadcast()
		ts.mu.Unlock()
	}()
	fmt.Fprintf(w, "data: %s\n\n", first)
	if fl != nil {
		fl.Flush()
	}
	tk := time.NewTicker(15 * time.Second)
	defer tk.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-c:
			fmt.Fprintf(w, "data: %s\n\n", msg)
		case <-tk.C:
			fmt.Fprint(w, ": ping\n\n")
		}
		if fl != nil {
			fl.Flush()
		}
	}
}

// ListenTables opens the tables' own local port.
func ListenTables() (net.Listener, error) {
	return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", TablePort))
}

// ServeTables serves only the game tables (with the app's CORS rules) on l.
func (s *Server) ServeTables(l net.Listener) error {
	go func() {
		for range time.Tick(30 * time.Minute) {
			s.Tables.Prune(time.Now())
		}
	}()
	srv := &http.Server{Handler: s.cors(s.Tables.Handler()), ReadHeaderTimeout: 20 * time.Second}
	return srv.Serve(l)
}
