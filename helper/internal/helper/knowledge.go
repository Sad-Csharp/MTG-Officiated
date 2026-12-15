package helper

// The knowledge the helper answers from: the Comprehensive Rules, the glossary and every card's Oracle text and
// official rulings. It is the same data the app uses, downloaded from the app's site and kept in data/cache, so the
// helper and the app always agree. It is refreshed once a day; card details are fetched per card as needed.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DefaultSite is where the app (and its data) is published.
// The repo keeps its old name for now, so this is still the old address.
const DefaultSite = "https://sad-csharp.github.io/The-Phylactory/"

// FallbackSite is the address the app moves to if the repo is renamed to MTG-Officiated.
const FallbackSite = "https://sad-csharp.github.io/MTG-Officiated/"

type Rule struct {
	ID   string
	Text string // rule text plus its examples
}

type Face struct {
	Name    string `json:"n"`
	Mana    string `json:"m"`
	Type    string `json:"t"`
	Oracle  string `json:"o"`
	PT      string `json:"p,omitempty"`
	Loyalty string `json:"l,omitempty"`
	Defense string `json:"d,omitempty"`
}

type Card struct {
	ID       string     `json:"id"`
	Name     string     `json:"n"`
	Faces    []Face     `json:"f"`
	Identity string     `json:"ci"`
	Legality string     `json:"lg"`
	Keywords []string   `json:"kw"`
	Rulings  [][]string `json:"r"` // [date, source, text]
	GC       bool       `json:"gc,omitempty"`
}

type cardRef struct {
	Name  string
	Shard int
}

// Knowledge holds everything loaded from the data files.
type Knowledge struct {
	Effective string
	Updated   string
	Rules     []Rule
	byID      map[string]int
	Glossary  map[string]string // lower-case term -> definition
	Keywords  map[string]string // lower-case keyword -> rule id (702.x / 701.x)
	cards     map[string]cardRef
	vocab     map[string]bool // words that appear in the rules: a lone word like these is never taken as a card name
	bm        *bm25
}

type rulesFile struct {
	Effective string      `json:"effective"`
	Rules     [][]string  `json:"rules"`
	Glossary  [][2]string `json:"glossary"`
	KwAbil    [][2]string `json:"kwAbilities"`
	KwActions [][2]string `json:"kwActions"`
}

type cardsFile struct {
	Updated string  `json:"updated"`
	Cards   [][]any `json:"cards"` // [name, shard, flags]
}

// Store downloads, caches and serves the knowledge.
type Store struct {
	Site string // base URL of the app, ending in /
	Dir  string // cache folder
	Log  func(format string, a ...any)

	mu     sync.RWMutex
	k      *Knowledge
	shards map[int]map[string]Card
	client http.Client
}

func NewStore(site, dir string, log func(string, ...any)) *Store {
	if !strings.HasSuffix(site, "/") {
		site += "/"
	}
	return &Store{Site: site, Dir: dir, Log: log, shards: map[int]map[string]Card{}, client: http.Client{Timeout: 3 * time.Minute}}
}

func (s *Store) logf(f string, a ...any) {
	if s.Log != nil {
		s.Log(f, a...)
	}
}

// Get returns the loaded knowledge (nil until the first load finishes).
func (s *Store) Get() *Knowledge {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.k
}

// fetch downloads one data file into the cache when it changed on the site, and returns the cached bytes.
// When the site cannot be reached the cached copy is used.
func (s *Store) fetch(rel string, maxAge time.Duration) ([]byte, error) {
	path := filepath.Join(s.Dir, filepath.FromSlash(rel))
	st, statErr := os.Stat(path)
	if statErr == nil && time.Since(st.ModTime()) < maxAge {
		return os.ReadFile(path)
	}
	var err error
	for _, base := range s.bases() {
		b, ok, e := s.download(base, rel, path, st, statErr == nil)
		if ok {
			return b, nil
		}
		err = e
	}
	if statErr == nil {
		return os.ReadFile(path) // offline: use what we have
	}
	return nil, err
}

// bases lists where to download from: the app's address, then its old address while the new one isn't live yet.
func (s *Store) bases() []string {
	if s.Site == DefaultSite {
		return []string{DefaultSite, FallbackSite}
	}
	return []string{s.Site}
}

// download gets one data file from base, updating the cache. ok is false when this base could not supply it.
func (s *Store) download(base, rel, path string, st os.FileInfo, cached bool) (b []byte, ok bool, err error) {
	req, _ := http.NewRequest("GET", base+rel, nil)
	req.Header.Set("User-Agent", "PhylactoryHelper")
	if cached {
		req.Header.Set("If-Modified-Since", st.ModTime().UTC().Format(http.TimeFormat))
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		b, rerr := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		if rerr != nil || !json.Valid(b) {
			return nil, false, fmt.Errorf("%s was incomplete", rel)
		}
		os.MkdirAll(filepath.Dir(path), 0o755)
		writeAtomic(path, b)
		return b, true, nil
	case http.StatusNotModified:
		now := time.Now()
		os.Chtimes(path, now, now)
		b, err := os.ReadFile(path)
		return b, err == nil, err
	default:
		return nil, false, fmt.Errorf("the site answered %d for %s", resp.StatusCode, rel)
	}
}

// HasRule reports whether a rule number exists in the Comprehensive Rules.
func (k *Knowledge) HasRule(id string) bool {
	_, ok := k.byID[id]
	return ok
}

// Load reads the rules and the card list (downloading them when they are older than a day) and builds the search index.
func (s *Store) Load() error {
	rb, err := s.fetch("data/rules.json", 24*time.Hour)
	if err != nil {
		return fmt.Errorf("could not get the rules: %w", err)
	}
	cb, err := s.fetch("data/cards.json", 24*time.Hour)
	if err != nil {
		return fmt.Errorf("could not get the card list: %w", err)
	}
	var rf rulesFile
	if err := json.Unmarshal(rb, &rf); err != nil {
		return errors.New("the rules file is damaged")
	}
	var cf cardsFile
	if err := json.Unmarshal(cb, &cf); err != nil {
		return errors.New("the card list is damaged")
	}
	k := &Knowledge{Effective: rf.Effective, Updated: cf.Updated, byID: map[string]int{}, Glossary: map[string]string{},
		Keywords: map[string]string{}, cards: map[string]cardRef{}, vocab: map[string]bool{}}
	for _, r := range rf.Rules {
		if len(r) < 2 {
			continue
		}
		k.byID[r[0]] = len(k.Rules)
		k.Rules = append(k.Rules, Rule{ID: r[0], Text: strings.Join(r[1:], "\n")})
	}
	for _, g := range rf.Glossary {
		k.Glossary[strings.ToLower(g[0])] = g[1]
	}
	for _, kw := range append(rf.KwAbil, rf.KwActions...) {
		if _, ok := k.Keywords[strings.ToLower(kw[1])]; !ok {
			k.Keywords[strings.ToLower(kw[1])] = kw[0]
		}
	}
	for _, c := range cf.Cards {
		if len(c) < 2 {
			continue
		}
		name, _ := c[0].(string)
		sh, _ := c[1].(float64)
		if name == "" {
			continue
		}
		ref := cardRef{Name: name, Shard: int(sh)}
		k.cards[strings.ToLower(name)] = ref
		if front, _, ok := strings.Cut(name, " // "); ok {
			if _, dup := k.cards[strings.ToLower(front)]; !dup {
				k.cards[strings.ToLower(front)] = ref
			}
		}
	}
	docs := make([][]string, len(k.Rules))
	for i, r := range k.Rules {
		docs[i] = tokens(r.ID + " " + r.Text)
		for _, w := range strings.Fields(strings.ToLower(r.Text)) {
			k.vocab[strings.Trim(w, `.,;:()"“”'’`)] = true
		}
	}
	k.bm = newBM25(docs)

	s.mu.Lock()
	changed := s.k == nil || s.k.Updated != k.Updated
	s.k = k
	if changed {
		s.shards = map[int]map[string]Card{}
	}
	s.mu.Unlock()
	if changed {
		// New card data: card details cached from older data would be stale.
		os.RemoveAll(filepath.Join(s.Dir, "data", "c"))
	}
	s.logf("Rules (effective %s) and %d cards loaded", k.Effective, len(cf.Cards))
	return nil
}

// Card returns the full details of a card by exact name (any case), or nil.
func (s *Store) Card(name string) *Card {
	k := s.Get()
	if k == nil {
		return nil
	}
	ref, ok := k.cards[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return nil
	}
	s.mu.RLock()
	sh := s.shards[ref.Shard]
	s.mu.RUnlock()
	if sh == nil {
		b, err := s.fetch(fmt.Sprintf("data/c/%03d.json", ref.Shard), 7*24*time.Hour)
		if err != nil {
			s.logf("Could not get card details for %s: %v", ref.Name, err)
			return nil
		}
		if json.Unmarshal(b, &sh) != nil {
			return nil
		}
		s.mu.Lock()
		s.shards[ref.Shard] = sh
		s.mu.Unlock()
	}
	c, ok := sh[ref.Name]
	if !ok {
		return nil
	}
	return &c
}

// Rule returns a rule by number.
func (k *Knowledge) Rule(id string) (Rule, bool) {
	i, ok := k.byID[id]
	if !ok {
		return Rule{}, false
	}
	return k.Rules[i], true
}

// SubRules returns a rule and its lettered subrules (702.19, 702.19a, 702.19b ...).
func (k *Knowledge) SubRules(id string) []Rule {
	var out []Rule
	i, ok := k.byID[id]
	if !ok {
		return nil
	}
	out = append(out, k.Rules[i])
	for j := i + 1; j < len(k.Rules); j++ {
		rest := strings.TrimPrefix(k.Rules[j].ID, id)
		if rest == k.Rules[j].ID || len(rest) != 1 || rest[0] < 'a' || rest[0] > 'z' {
			break
		}
		out = append(out, k.Rules[j])
	}
	return out
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	os.Remove(path)
	return os.Rename(tmp, path)
}
