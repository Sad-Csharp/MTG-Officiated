package helper

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Archidekt's deck API is public, but browsers can't read it from another site, so the app asks the helper.
var archidektID = regexp.MustCompile(`archidekt\.com/(?:api/)?decks/(\d+)`)

type deckCard struct {
	Qty  int    `json:"q"`
	Name string `json:"n"`
	Cmdr bool   `json:"c,omitempty"`
}

type deckOut struct {
	Name  string     `json:"name"`
	Cards []deckCard `json:"cards,omitempty"`
	Text  string     `json:"text,omitempty"` // a plain decklist, for sites that export text
	Site  string     `json:"site"`
}

// Sites whose decks are public and offer a plain-text export. Some sit behind a browser check; then the
// app explains how to copy the list instead.
var textSites = []struct {
	name string
	re   *regexp.Regexp
	url  func(m []string) string
}{
	{"TappedOut", regexp.MustCompile(`tappedout\.net/mtg-decks/([A-Za-z0-9_-]+)`), func(m []string) string { return "https://tappedout.net/mtg-decks/" + m[1] + "/?fmt=txt" }},
	{"Deckstats", regexp.MustCompile(`deckstats\.net/decks/(\d+)/(\d+)`), func(m []string) string {
		return "https://deckstats.net/decks/" + m[1] + "/" + m[2] + "/en?export_txt=1&include_comments=1"
	}},
	{"MTGGoldfish", regexp.MustCompile(`mtggoldfish\.com/deck/(?:download/)?(\d+)`), func(m []string) string { return "https://www.mtggoldfish.com/deck/download/" + m[1] }},
	{"Scryfall", regexp.MustCompile(`scryfall\.com/@[^/]+/decks/([0-9a-f-]{36})`), func(m []string) string { return "https://api.scryfall.com/decks/" + m[1] + "/export/text" }},
}

// deck answers GET /api/deck?url=<Archidekt deck link> with the deck's name and main-deck cards.
func (s *Server) deck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	fail := func(code int, msg string) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
	link := r.URL.Query().Get("url")
	var out *deckOut
	var err error
	if m := archidektID.FindStringSubmatch(link); m != nil {
		out, err = fetchArchidekt(m[1])
	} else {
		for _, site := range textSites {
			if m := site.re.FindStringSubmatch(link); m != nil {
				out, err = fetchText(site.name, site.url(m))
				break
			}
		}
		if out == nil && err == nil {
			fail(http.StatusBadRequest, "That link isn't from a deck site the helper can read. Try Archidekt, TappedOut, Deckstats, MTGGoldfish or Scryfall, or paste the list.")
			return
		}
	}
	if err != nil {
		s.Logf("Deck import failed: %v", err)
		fail(http.StatusBadGateway, err.Error())
		return
	}
	s.Logf("Imported deck %q from %s", out.Name, out.Site)
	json.NewEncoder(w).Encode(out)
}

func fetchArchidekt(id string) (*deckOut, error) {
	req, _ := http.NewRequest("GET", "https://archidekt.com/api/decks/"+id+"/", nil)
	req.Header.Set("User-Agent", "PhylactoryHelper (MTG Officiated deck import)")
	req.Header.Set("Accept", "application/json")
	cl := http.Client{Timeout: 20 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach Archidekt (%v)", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 404:
		return nil, fmt.Errorf("Archidekt has no deck with that link, or it's private")
	default:
		return nil, fmt.Errorf("Archidekt answered %d", resp.StatusCode)
	}
	var d struct {
		Name       string `json:"name"`
		Categories []struct {
			Name     string `json:"name"`
			Included bool   `json:"includedInDeck"`
		} `json:"categories"`
		Cards []struct {
			Qty        int      `json:"quantity"`
			Categories []string `json:"categories"`
			Card       struct {
				Oracle struct {
					Name string `json:"name"`
				} `json:"oracleCard"`
			} `json:"card"`
		} `json:"cards"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&d); err != nil {
		return nil, fmt.Errorf("Archidekt sent something unexpected")
	}
	// Cards whose first category isn't part of the deck (Maybeboard, Sideboard and the like) are left out.
	excluded := map[string]bool{"maybeboard": true, "sideboard": true}
	for _, c := range d.Categories {
		if !c.Included {
			excluded[strings.ToLower(c.Name)] = true
		}
	}
	out := &deckOut{Name: d.Name, Cards: []deckCard{}, Site: "Archidekt"}
	for _, c := range d.Cards {
		name := c.Card.Oracle.Name
		if name == "" || c.Qty <= 0 {
			continue
		}
		if len(c.Categories) > 0 && excluded[strings.ToLower(c.Categories[0])] {
			continue
		}
		cmdr := false
		for _, cat := range c.Categories {
			cmdr = cmdr || strings.EqualFold(cat, "Commander")
		}
		out.Cards = append(out.Cards, deckCard{Qty: c.Qty, Name: name, Cmdr: cmdr})
	}
	if len(out.Cards) == 0 {
		return nil, fmt.Errorf("that deck has no cards")
	}
	return out, nil
}

// fetchText downloads a site's plain-text export. The app reads the list like a pasted one.
func fetchText(site, url string) (*deckOut, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) PhylactoryHelper (MTG Officiated deck import)")
	req.Header.Set("Accept", "text/plain,*/*")
	cl := http.Client{Timeout: 20 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach %s (%v)", site, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	body := string(b)
	switch {
	case resp.StatusCode == 404:
		return nil, fmt.Errorf("%s has no deck with that link, or it's private", site)
	case resp.StatusCode == 403 || resp.StatusCode == 503 || strings.Contains(body, "<html") || strings.Contains(body, "<!DOCTYPE"):
		return nil, fmt.Errorf("%s asked for a browser check, so the helper can't read it. On %s, use Export or Copy as text, then paste the list", site, site)
	case resp.StatusCode != 200:
		return nil, fmt.Errorf("%s answered %d", site, resp.StatusCode)
	}
	if strings.TrimSpace(body) == "" {
		return nil, fmt.Errorf("that deck is empty")
	}
	return &deckOut{Site: site, Text: body}, nil
}
