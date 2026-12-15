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
	Cards []deckCard `json:"cards"`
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
	m := archidektID.FindStringSubmatch(link)
	if m == nil {
		fail(http.StatusBadRequest, "Paste an Archidekt deck link, like archidekt.com/decks/123456.")
		return
	}
	out, err := fetchArchidekt(m[1])
	if err != nil {
		s.Logf("Deck import failed: %v", err)
		fail(http.StatusBadGateway, err.Error())
		return
	}
	s.Logf("Imported deck %q (%d cards) from Archidekt", out.Name, len(out.Cards))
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
	out := &deckOut{Name: d.Name, Cards: []deckCard{}}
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
