package helper

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// Phone alerts (Web Push): the app subscribes from Settings → Alerts, and the helper checks the app's published
// data every few hours and sends an alert when something changes: the Commander ban list, the Game Changers,
// a new Secret Lair drop (and its release day), a new set's release day, or new Comprehensive Rules.

var PushTopics = []string{"bans", "gc", "sld", "sets", "rules"}

type pushSub struct {
	Sub    webpush.Subscription `json:"sub"`
	Topics []string             `json:"topics"`
	Added  time.Time            `json:"added"`
}

type pushState struct {
	Bans    []string        `json:"bans"`
	GC      []string        `json:"gc"`
	Drops   map[string]bool `json:"drops"`   // drop name+date seen
	DropDay map[string]bool `json:"dropDay"` // release-day alert already sent
	SetDay  map[string]bool `json:"setDay"`
	Rules   string          `json:"rules"`
	Ready   bool            `json:"ready"` // a first look was taken (no alerts for what already existed)
}

type Push struct {
	Dir  string
	Site func() string
	Log  func(format string, a ...any)
	Get  func(url string) ([]byte, error) // for tests
	Send func(sub *webpush.Subscription, payload []byte) (int, error)

	mu    sync.Mutex
	pub   string
	priv  string
	subs  []pushSub
	state pushState
}

func (p *Push) path(n string) string { return filepath.Join(p.Dir, n) }

// Load reads (or makes) the keys, the phones signed up and what was seen last time.
func (p *Push) Load() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	var keys struct{ Public, Private string }
	if b, err := os.ReadFile(p.path("vapid.json")); err == nil && json.Unmarshal(b, &keys) == nil && keys.Public != "" {
		p.pub, p.priv = keys.Public, keys.Private
	} else {
		priv, pub, err := webpush.GenerateVAPIDKeys()
		if err != nil {
			return err
		}
		p.pub, p.priv = pub, priv
		b, _ := json.Marshal(map[string]string{"Public": pub, "Private": priv})
		if err := os.WriteFile(p.path("vapid.json"), b, 0o600); err != nil {
			return err
		}
	}
	if b, err := os.ReadFile(p.path("subs.json")); err == nil {
		json.Unmarshal(b, &p.subs)
	}
	if b, err := os.ReadFile(p.path("state.json")); err == nil {
		json.Unmarshal(b, &p.state)
	}
	return nil
}

func (p *Push) saveSubs() {
	b, _ := json.MarshalIndent(p.subs, "", " ")
	os.WriteFile(p.path("subs.json"), b, 0o600)
}
func (p *Push) saveState() {
	b, _ := json.Marshal(p.state)
	os.WriteFile(p.path("state.json"), b, 0o644)
}

func (p *Push) PublicKey() string { p.mu.Lock(); defer p.mu.Unlock(); return p.pub }

// Subscribe adds or updates a phone (matched by its push endpoint).
func (p *Push) Subscribe(s webpush.Subscription, topics []string) error {
	if !strings.HasPrefix(s.Endpoint, "https://") || s.Keys.P256dh == "" || s.Keys.Auth == "" {
		return errors.New("not a push subscription")
	}
	ok := map[string]bool{}
	for _, t := range PushTopics {
		ok[t] = true
	}
	var tp []string
	for _, t := range topics {
		if ok[t] {
			tp = append(tp, t)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.subs {
		if p.subs[i].Sub.Endpoint == s.Endpoint {
			p.subs[i].Sub, p.subs[i].Topics = s, tp
			p.saveSubs()
			return nil
		}
	}
	if len(p.subs) >= 20 {
		p.subs = p.subs[1:]
	}
	p.subs = append(p.subs, pushSub{Sub: s, Topics: tp, Added: time.Now()})
	p.saveSubs()
	return nil
}

func (p *Push) Unsubscribe(endpoint string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.subs[:0]
	for _, s := range p.subs {
		if s.Sub.Endpoint != endpoint {
			out = append(out, s)
		}
	}
	p.subs = out
	p.saveSubs()
}

type alert struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

// Notify sends one alert to every phone that wants topic ("" = everyone, or only endpoint when given).
func (p *Push) Notify(topic, endpoint string, a alert) int {
	payload, _ := json.Marshal(a)
	p.mu.Lock()
	subs := append([]pushSub(nil), p.subs...)
	p.mu.Unlock()
	sent := 0
	for _, s := range subs {
		if endpoint != "" && s.Sub.Endpoint != endpoint {
			continue
		}
		if topic != "" && !hasStr(s.Topics, topic) {
			continue
		}
		sub := s.Sub
		code, err := p.Send(&sub, payload)
		if code == 404 || code == 410 { // the phone turned alerts off or the app was deleted
			p.Unsubscribe(s.Sub.Endpoint)
			continue
		}
		if err != nil || code >= 300 {
			p.Log("Alert to a phone failed: %d %v", code, err)
			continue
		}
		sent++
	}
	return sent
}

func hasStr(a []string, s string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}

// DefaultSend delivers through the phone's push service, signed with this helper's keys.
func (p *Push) DefaultSend(sub *webpush.Subscription, payload []byte) (int, error) {
	r, err := webpush.SendNotification(payload, sub, &webpush.Options{
		Subscriber: strings.TrimSuffix(p.Site(), "/"), VAPIDPublicKey: p.pub, VAPIDPrivateKey: p.priv, TTL: 86400, Urgency: webpush.UrgencyNormal})
	if err != nil {
		return 0, err
	}
	defer r.Body.Close()
	io.Copy(io.Discard, r.Body)
	return r.StatusCode, nil
}

func (p *Push) fetchJSON(name string, v any) error {
	b, err := p.Get(p.Site() + "data/" + name)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Check looks at the published data once and sends alerts for what changed since last time.
func (p *Push) Check(now time.Time) error {
	var ban struct {
		Groups map[string][]string `json:"groups"`
	}
	var br struct {
		GameChangers struct {
			Categories []struct {
				Cards []string `json:"cards"`
			} `json:"categories"`
		} `json:"gameChangers"`
	}
	var up struct {
		SlDrops []struct {
			Name, Date, Note string
		} `json:"slDrops"`
		Sets []struct {
			Code string `json:"code"`
			N    string `json:"n"`
			D    string `json:"d"`
		} `json:"sets"`
	}
	var rules struct {
		Effective string `json:"effective"`
	}
	if err := p.fetchJSON("banned.json", &ban); err != nil {
		return err
	}
	if err := p.fetchJSON("brackets.json", &br); err != nil {
		return err
	}
	if err := p.fetchJSON("upcoming.json", &up); err != nil {
		return err
	}
	if err := p.fetchJSON("rules.json", &rules); err != nil {
		return err
	}
	var bans, gc []string
	for _, g := range ban.Groups {
		bans = append(bans, g...)
	}
	for _, c := range br.GameChangers.Categories {
		gc = append(gc, c.Cards...)
	}
	bans, gc = uniq(bans), uniq(gc)
	site := p.Site()
	today := now.Format("2006-01-02")

	p.mu.Lock()
	st := p.state
	first := !st.Ready
	if st.Drops == nil {
		st.Drops, st.DropDay, st.SetDay = map[string]bool{}, map[string]bool{}, map[string]bool{}
	}
	var out []struct {
		topic string
		a     alert
	}
	add := func(topic string, a alert) {
		if !first {
			out = append(out, struct {
				topic string
				a     alert
			}{topic, a})
		}
	}
	if added, removed := diff(st.Bans, bans); len(st.Bans) > 0 && (len(added) > 0 || len(removed) > 0) {
		add("bans", alert{"Commander ban list changed", listChange("Banned", added, "Unbanned", removed), site + "#brackets", "bans"})
	}
	if added, removed := diff(st.GC, gc); len(st.GC) > 0 && (len(added) > 0 || len(removed) > 0) {
		add("gc", alert{"Game Changers updated", listChange("Added", added, "Removed", removed), site + "#brackets", "gc"})
	}
	for _, d := range up.SlDrops {
		key := d.Name + "|" + d.Date
		if !st.Drops[key] {
			st.Drops[key] = true
			if d.Date >= today {
				add("sld", alert{"New Secret Lair drop: " + d.Name, strings.TrimSpace(niceDate(d.Date) + ". " + d.Note), site + "#search", "sld-" + key})
			}
		}
		if d.Date == today && now.Hour() >= 9 && !st.DropDay[key] {
			st.DropDay[key] = true
			add("sld", alert{"Secret Lair drop today", d.Name + " is out today.", site + "#search", "sldday-" + key})
		}
	}
	for _, s := range up.Sets {
		if s.D == today && now.Hour() >= 9 && !st.SetDay[s.Code] {
			st.SetDay[s.Code] = true
			add("sets", alert{s.N + " is out today", "Its cards and rulings are in MTG Officiated.", site + "#search", "set-" + s.Code})
		}
	}
	if rules.Effective != "" && st.Rules != "" && rules.Effective != st.Rules {
		add("rules", alert{"New Comprehensive Rules", "Effective " + rules.Effective + ".", site + "#rules", "rules"})
	}
	if first { // remember what is already out there, so only new things alert
		for _, s := range up.Sets {
			if s.D <= today {
				st.SetDay[s.Code] = true
			}
		}
		for _, d := range up.SlDrops {
			if d.Date <= today {
				st.DropDay[d.Name+"|"+d.Date] = true
			}
		}
	}
	st.Bans, st.GC, st.Rules, st.Ready = bans, gc, rules.Effective, true
	p.state = st
	p.saveState()
	p.mu.Unlock()
	for _, o := range out {
		n := p.Notify(o.topic, "", o.a)
		p.Log("Alert %q sent to %d phone(s)", o.a.Title, n)
	}
	return nil
}

// Watch checks 2 minutes after start, then every 3 hours.
func (p *Push) Watch() {
	time.Sleep(2 * time.Minute)
	for {
		if err := p.Check(time.Now()); err != nil {
			p.Log("Alert check failed: %v", err)
		}
		time.Sleep(3 * time.Hour)
	}
}

func uniq(a []string) []string {
	sort.Strings(a)
	out := a[:0]
	for i, s := range a {
		if i == 0 || s != a[i-1] {
			out = append(out, s)
		}
	}
	return out
}

func diff(old, now []string) (added, removed []string) {
	o, n := map[string]bool{}, map[string]bool{}
	for _, s := range old {
		o[s] = true
	}
	for _, s := range now {
		n[s] = true
		if !o[s] {
			added = append(added, s)
		}
	}
	for _, s := range old {
		if !n[s] {
			removed = append(removed, s)
		}
	}
	return
}

func listChange(a string, added []string, r string, removed []string) string {
	var parts []string
	short := func(l []string) string {
		if len(l) > 6 {
			return strings.Join(l[:6], ", ") + fmt.Sprintf(" and %d more", len(l)-6)
		}
		return strings.Join(l, ", ")
	}
	if len(added) > 0 {
		parts = append(parts, a+": "+short(added))
	}
	if len(removed) > 0 {
		parts = append(parts, r+": "+short(removed))
	}
	return strings.Join(parts, ". ")
}

func niceDate(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("Mon, Jan 2")
}

// pushAPI: GET /api/push/key, POST /api/push/sub {sub, topics}, POST /api/push/unsub {endpoint}, POST /api/push/test {endpoint}.
func (s *Server) pushAPI(w http.ResponseWriter, r *http.Request) {
	if s.Push == nil {
		http.Error(w, "alerts are not ready", http.StatusServiceUnavailable)
		return
	}
	switch strings.TrimPrefix(r.URL.Path, "/api/push/") {
	case "key":
		writeJSON(w, map[string]any{"key": s.Push.PublicKey(), "topics": PushTopics})
	case "sub":
		var in struct {
			Sub    webpush.Subscription `json:"sub"`
			Topics []string             `json:"topics"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := s.Push.Subscribe(in.Sub, in.Topics); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	case "unsub", "test":
		var in struct {
			Endpoint string `json:"endpoint"`
		}
		json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&in)
		if strings.HasSuffix(r.URL.Path, "unsub") {
			s.Push.Unsubscribe(in.Endpoint)
			writeJSON(w, map[string]any{"ok": true})
			return
		}
		n := s.Push.Notify("", in.Endpoint, alert{"MTG Officiated alerts are on", "You'll hear about ban list changes, Game Changers, Secret Lair drops, new sets and new rules.", s.siteURL(), "test"})
		writeJSON(w, map[string]any{"sent": n})
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) siteURL() string {
	if s.Site != "" {
		return s.Site
	}
	return DefaultSite
}
