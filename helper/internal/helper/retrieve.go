package helper

// Finding what a question needs: the cards it names, the rules for their keywords, the stack and priority basics
// when the question is about responding or resolving, and the best-matching rules by text search (BM25).

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be but by can could do does for from has have how i if in into is it its
		my of on or so that the their them then there these they this to was what when where which while who why will with would
		you your me we our up out one any all also not no yes than just get got been being am`) {
		stop[w] = true
	}
}

var reWord = regexp.MustCompile(`[a-z0-9]+(?:\.[0-9]+[a-z]?)?`)

// stem is a light English stemmer: enough to match "blocks", "blocked" and "blocking" to "block".
func stem(w string) string {
	if len(w) <= 4 {
		return w
	}
	for _, suf := range []string{"ing", "ed", "es", "s"} {
		if strings.HasSuffix(w, suf) && len(w)-len(suf) >= 4 {
			return strings.TrimSuffix(w, suf)
		}
	}
	return w
}

func tokens(s string) []string {
	s = strings.ToLower(strings.NewReplacer("’", "'", "—", " ", "-", " ").Replace(s))
	var out []string
	for _, w := range reWord.FindAllString(s, -1) {
		if stop[w] {
			continue
		}
		out = append(out, stem(w))
	}
	return out
}

type bm25 struct {
	docs  []map[string]int
	lens  []int
	avg   float64
	df    map[string]int
	total int
}

func newBM25(docs [][]string) *bm25 {
	b := &bm25{df: map[string]int{}, total: len(docs)}
	sum := 0
	for _, d := range docs {
		tf := map[string]int{}
		for _, t := range d {
			tf[t]++
		}
		for t := range tf {
			b.df[t]++
		}
		b.docs = append(b.docs, tf)
		b.lens = append(b.lens, len(d))
		sum += len(d)
	}
	if len(docs) > 0 {
		b.avg = float64(sum) / float64(len(docs))
	}
	return b
}

// top returns the indexes of the best-matching documents for weighted query terms.
func (b *bm25) top(q map[string]float64, n int) []int {
	const k1, bb = 1.2, 0.75
	type hit struct {
		i int
		s float64
	}
	var hits []hit
	for i, tf := range b.docs {
		s := 0.0
		for t, w := range q {
			f := tf[t]
			if f == 0 {
				continue
			}
			idf := math.Log(1 + (float64(b.total)-float64(b.df[t])+0.5)/(float64(b.df[t])+0.5))
			s += w * idf * float64(f) * (k1 + 1) / (float64(f) + k1*(1-bb+bb*float64(b.lens[i])/b.avg))
		}
		if s > 0 {
			hits = append(hits, hit{i, s})
		}
	}
	sort.Slice(hits, func(x, y int) bool { return hits[x].s > hits[y].s })
	var out []int
	for i := 0; i < len(hits) && i < n; i++ {
		out = append(out, hits[i].i)
	}
	return out
}

// FindCards finds card names written in a question. Full names are matched anywhere; a single word is taken as a
// card only when it is capitalized, is not a word used in the rules, and starts exactly one card's name
// ("Tymna" -> Tymna the Weaver).
func (k *Knowledge) FindCards(q string) []string {
	words := strings.Fields(strings.NewReplacer("?", " ", "!", " ", "\"", " ", "“", " ", "”", " ", "(", " ", ")", " ").Replace(q))
	clean := func(w string) string { return strings.Trim(w, ".,;:") }
	var found []string
	seen := map[string]bool{}
	for i := 0; i < len(words); i++ {
		matched := 0
		for n := 9; n >= 1 && matched == 0; n-- {
			if i+n > len(words) {
				continue
			}
			parts := make([]string, n)
			for j := 0; j < n; j++ {
				parts[j] = words[i+j]
			}
			parts[n-1] = clean(parts[n-1])
			cand := strings.ToLower(strings.Join(parts, " "))
			cand = strings.TrimSuffix(strings.TrimSuffix(cand, "'s"), "’s")
			ref, ok := k.cards[cand]
			if !ok || (n == 1 && len(cand) < 4) || (n == 1 && k.vocab[cand]) {
				continue
			}
			if n == 1 && !isCapitalized(words[i]) {
				continue
			}
			if !seen[ref.Name] {
				seen[ref.Name] = true
				found = append(found, ref.Name)
			}
			matched = n
		}
		if matched == 0 {
			w := strings.ToLower(clean(words[i]))
			w = strings.TrimSuffix(strings.TrimSuffix(w, "'s"), "’s")
			if len(w) >= 5 && isCapitalized(words[i]) && !k.vocab[w] {
				if name := k.uniquePrefix(w); name != "" && !seen[name] {
					seen[name] = true
					found = append(found, name)
				}
			}
		}
		if matched > 1 {
			i += matched - 1
		}
	}
	return found
}

func isCapitalized(w string) bool { return len(w) > 0 && w[0] >= 'A' && w[0] <= 'Z' }

func (k *Knowledge) uniquePrefix(w string) string {
	name := ""
	for key, ref := range k.cards {
		if strings.HasPrefix(key, w+" ") || strings.HasPrefix(key, w+",") {
			if name != "" && name != ref.Name {
				return ""
			}
			name = ref.Name
		}
	}
	return name
}

var stackWords = regexp.MustCompile(`(?i)\b(stack|respond|response|in response|resolv|priority|trigger|counter|fizzle|copy|copies|cast|activate|order)`)
var combatWords = regexp.MustCompile(`(?i)\b(attack|block|combat|damage|trample|first strike|double strike|deathtouch)`)

// concepts point common situations at the rules that settle them, which a text search can miss.
var concepts = []struct {
	re  *regexp.Regexp
	ids []string
}{
	{regexp.MustCompile(`(?i)\b(play(ed|ing|s)? (a |the )?land|land (is |being )?played|land drop)`), []string{"116.2a", "305.1"}},
	{regexp.MustCompile(`(?i)\bmana abilit`), []string{"605.1a", "605.3b", "405.6c"}},
	{regexp.MustCompile(`(?i)\bcop(y|ies|ied)\b`), []string{"707.10", "707.12"}},
	{regexp.MustCompile(`(?i)\bcounter(ed|s)?\b`), []string{"701.6a"}},
	{regexp.MustCompile(`(?i)commander tax|command zone|cast (my|a|the|their) commander`), []string{"903.8", "903.9", "903.9a", "903.9b"}},
	{regexp.MustCompile(`(?i)commander damage|21 damage`), []string{"903.10a"}},
	{regexp.MustCompile(`(?i)legend rule|two (copies|of the same) legend`), []string{"704.5j"}},
	{regexp.MustCompile(`(?i)\b(dies|died|die|destroy(ed)?)\b`), []string{"700.4", "701.8a", "704.5g", "704.5f"}},
	{regexp.MustCompile(`(?i)\bsacrific`), []string{"701.21a"}},
	{regexp.MustCompile(`(?i)\b(damage|bolt|burn)\b`), []string{"120.3", "120.6", "704.5g"}},
	{regexp.MustCompile(`(?i)\bcolor identity\b`), []string{"903.4"}},
	{regexp.MustCompile(`(?i)\bpartner`), []string{"702.124a", "702.124c"}},
	{regexp.MustCompile(`(?i)\b(layer|timestamp|dependency)`), []string{"613.1", "613.7", "613.8"}},
	{regexp.MustCompile(`(?i)\b(replace|instead)`), []string{"614.1", "614.5", "616.1"}},
	{regexp.MustCompile(`(?i)\b(target|targets|targeted|illegal target|fizzle)`), []string{"115.1", "608.2b"}},
	{regexp.MustCompile(`(?i)\b(state.based|sba)`), []string{"704.3", "704.5"}},
}

// Context is what a question is answered from.
type Context struct {
	Cards []*Card
	Rules []Rule
}

// Gather collects the cards and rules for a question, within a size budget (in characters).
func (s *Store) Gather(question string, named []string, budget int) Context {
	k := s.Get()
	var ctx Context
	if k == nil {
		return ctx
	}
	names := append([]string{}, named...)
	for _, n := range k.FindCards(question) {
		dup := false
		for _, m := range names {
			if strings.EqualFold(m, n) {
				dup = true
			}
		}
		if !dup {
			names = append(names, n)
		}
	}
	used := 0
	for _, n := range names {
		if len(ctx.Cards) >= 6 {
			break
		}
		if c := s.Card(n); c != nil {
			ctx.Cards = append(ctx.Cards, c)
			used += len(CardText(c, 12))
		}
	}

	picked := map[string]bool{}
	add := func(r Rule) bool {
		if picked[r.ID] || used+len(r.Text) > budget {
			return false
		}
		picked[r.ID] = true
		used += len(r.Text) + len(r.ID) + 4
		ctx.Rules = append(ctx.Rules, r)
		return true
	}

	// 1. Keywords on the cards and keywords named in the question: their full rules.
	var kws []string
	for _, c := range ctx.Cards {
		kws = append(kws, c.Keywords...)
	}
	lq := " " + strings.ToLower(question) + " "
	for kw := range k.Keywords {
		if len(kw) > 3 && (strings.Contains(lq, " "+kw+" ") || strings.Contains(lq, " "+kw+"?") || strings.Contains(lq, " "+kw+",") || strings.Contains(lq, " "+kw+".")) {
			kws = append(kws, kw)
		}
	}
	sort.Strings(kws)
	seenKw := map[string]bool{}
	for _, kw := range kws {
		id := k.Keywords[strings.ToLower(kw)]
		if id == "" || seenKw[id] {
			continue
		}
		seenKw[id] = true
		for i, r := range k.SubRules(id) {
			if i > 8 {
				break
			}
			add(r)
		}
	}
	// 2. Stack and priority basics when the question is about responding, resolving or triggers.
	if stackWords.MatchString(question) || len(ctx.Cards) > 1 {
		for _, id := range []string{"405.1", "405.2", "405.5", "117.3b", "117.3c", "117.4", "117.5", "117.7", "608.2b", "608.2c", "603.3b", "113.7a", "704.3"} {
			if r, ok := k.Rule(id); ok {
				add(r)
			}
		}
	}
	if combatWords.MatchString(question) {
		for _, id := range []string{"510.1", "510.2", "704.5g"} {
			if r, ok := k.Rule(id); ok {
				add(r)
			}
		}
	}
	// 3. Rules for common situations the question names, and glossary entries for longer terms it uses.
	for _, c := range concepts {
		if c.re.MatchString(question) {
			for _, id := range c.ids {
				if r, ok := k.Rule(id); ok {
					add(r)
				}
			}
		}
	}
	for term, def := range k.Glossary {
		if _, isKw := k.Keywords[term]; !isKw && (strings.Contains(term, " ") || len(term) >= 9) && strings.Contains(lq, " "+term+" ") {
			add(Rule{ID: "Glossary: " + term, Text: def})
		}
	}
	// 4. Text search over all the rules, weighted toward the question itself.
	q := map[string]float64{}
	for _, t := range tokens(question) {
		q[t] += 1
	}
	for _, c := range ctx.Cards {
		for _, f := range c.Faces {
			for _, t := range tokens(f.Oracle) {
				q[t] += 0.3
			}
		}
	}
	for _, i := range k.bm.top(q, 25) {
		if len(ctx.Rules) >= 45 {
			break
		}
		add(k.Rules[i])
	}
	return ctx
}

// CardText is a card as the AI reads it: name, cost, type, Oracle text, stats and official rulings.
func CardText(c *Card, maxRulings int) string {
	var b strings.Builder
	for i, f := range c.Faces {
		if i > 0 {
			b.WriteString("  // other face: ")
		}
		fmt.Fprintf(&b, "%s %s — %s\n", f.Name, f.Mana, f.Type)
		if f.Oracle != "" {
			b.WriteString(f.Oracle + "\n")
		}
		switch {
		case f.PT != "":
			b.WriteString(f.PT + "\n")
		case f.Loyalty != "":
			b.WriteString("Loyalty " + f.Loyalty + "\n")
		case f.Defense != "":
			b.WriteString("Defense " + f.Defense + "\n")
		}
	}
	if len(c.Rulings) > 0 {
		b.WriteString("Rulings:\n")
		for i, r := range c.Rulings {
			if i >= maxRulings || len(r) < 3 {
				break
			}
			src := "Wizards ruling"
			if r[1] != "wotc" {
				src = "Scryfall note"
			}
			b.WriteString("- (" + src + ") " + r[2] + "\n")
		}
	}
	return b.String()
}
