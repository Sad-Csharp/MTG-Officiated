package helper

import (
	"os"
	"strings"
	"testing"
)

// Run with PH_TEST_SITE=http://localhost:8766/ (a local copy of the app) to check what questions pull in.
func TestGather(t *testing.T) {
	site := os.Getenv("PH_TEST_SITE")
	if site == "" {
		t.Skip("PH_TEST_SITE not set")
	}
	s := NewStore(site, t.TempDir(), t.Logf)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		q     string
		cards []string
		rules []string
	}{
		{"If I Lightning Bolt a Grizzly Bears and they respond with Giant Growth, does it die?", []string{"Lightning Bolt", "Grizzly Bears", "Giant Growth"}, []string{"405.2", "608.2b"}},
		{"Does Tymna draw cards if Kraum's trigger happens first?", []string{"Tymna the Weaver"}, nil},
		{"My creature with trample is blocked by a creature with deathtouch, how much damage goes through?", nil, []string{"702.19b", "702.2b"}},
		{"Can I respond to a land being played?", nil, []string{"116.2a"}},
		{"How does ward work against my Swords to Plowshares?", []string{"Swords to Plowshares"}, []string{"702.21a"}},
	}
	for _, c := range cases {
		ctx := s.Gather(c.q, nil, 30000)
		var got, ids []string
		for _, cd := range ctx.Cards {
			got = append(got, cd.Name)
		}
		for _, r := range ctx.Rules {
			ids = append(ids, r.ID)
		}
		t.Logf("Q: %s\n  cards: %v\n  rules(%d): %v", c.q, got, len(ids), ids[:min(len(ids), 25)])
		for _, want := range c.cards {
			if !contains(got, want) {
				t.Errorf("%q: card %q not found (got %v)", c.q, want, got)
			}
		}
		for _, want := range c.rules {
			if !contains(ids, want) {
				t.Errorf("%q: rule %s not gathered", c.q, want)
			}
		}
	}
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if strings.EqualFold(v, x) {
			return true
		}
	}
	return false
}

func TestVisible(t *testing.T) {
	if v, th := visible("<|channel>thought\nhmm"); v != "" || !th {
		t.Fatal("thinking should be hidden")
	}
	if v, th := visible("<|channel>thought\nhmm<channel|>**Answer:** yes"); v != "**Answer:** yes" || th {
		t.Fatalf("got %q", v)
	}
	if v, _ := visible("**Answer:** plain"); v != "**Answer:** plain" {
		t.Fatal(v)
	}
	if v, th := visible("<|chan"); v != "" || !th {
		t.Fatal("partial tag should wait")
	}
}

func TestFetchArchidektParse(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	d, err := fetchArchidekt("1")
	if err != nil {
		t.Skipf("Archidekt unreachable: %v", err)
	}
	if d.Name == "" || len(d.Cards) == 0 || !d.Cards[0].Cmdr {
		t.Fatalf("unexpected deck: %+v", d)
	}
}
