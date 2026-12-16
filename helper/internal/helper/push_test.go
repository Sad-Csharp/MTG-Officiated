package helper

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

func TestPushAlerts(t *testing.T) {
	files := map[string]string{
		"banned.json":   `{"groups":{"card":["Mana Crypt","Black Lotus"],"ante":["Jeweled Bird"]}}`,
		"brackets.json": `{"gameChangers":{"categories":[{"cards":["Rhystic Study","Cyclonic Rift"]}]}}`,
		"upcoming.json": `{"slDrops":[{"name":"Old Drop","date":"2026-12-01"}],"sets":[{"code":"aaa","n":"Old Set","d":"2026-11-01"}]}`,
		"rules.json":    `{"effective":"November 6, 2026"}`,
	}
	var sent []alert
	p := &Push{Dir: t.TempDir(), Site: func() string { return "https://x.test/" }, Log: t.Logf,
		Get: func(u string) ([]byte, error) { return []byte(files[u[strings.LastIndex(u, "/")+1:]]), nil },
		Send: func(s *webpush.Subscription, b []byte) (int, error) {
			var a alert
			json.Unmarshal(b, &a)
			sent = append(sent, a)
			if strings.Contains(s.Endpoint, "gone") {
				return 410, nil
			}
			return 201, nil
		}}
	if err := p.Load(); err != nil || p.PublicKey() == "" {
		t.Fatal("keys", err)
	}
	sub := webpush.Subscription{Endpoint: "https://web.push.apple.com/abc"}
	sub.Keys.P256dh, sub.Keys.Auth = "k", "a"
	if err := p.Subscribe(sub, []string{"bans", "gc", "sld", "sets", "rules", "junk"}); err != nil {
		t.Fatal(err)
	}
	gone := webpush.Subscription{Endpoint: "https://web.push.apple.com/gone"}
	gone.Keys.P256dh, gone.Keys.Auth = "k", "a"
	p.Subscribe(gone, []string{"bans"})
	day := time.Date(2026, 12, 16, 10, 0, 0, 0, time.Local)
	if err := p.Check(day); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 0 {
		t.Fatalf("first look must not alert: %v", sent)
	}
	files["banned.json"] = `{"groups":{"card":["Black Lotus","Dockside Extortionist"],"ante":["Jeweled Bird"]}}`
	files["brackets.json"] = `{"gameChangers":{"categories":[{"cards":["Rhystic Study"]}]}}`
	files["upcoming.json"] = `{"slDrops":[{"name":"Old Drop","date":"2026-12-01"},{"name":"Doomsdrop","date":"2026-12-16","note":"Doom."}],"sets":[{"code":"aaa","n":"Old Set","d":"2026-11-01"},{"code":"bbb","n":"New Set","d":"2026-12-16"}]}`
	files["rules.json"] = `{"effective":"February 1, 2027"}`
	if err := p.Check(day); err != nil {
		t.Fatal(err)
	}
	titles := []string{}
	for _, a := range sent {
		titles = append(titles, a.Title+" | "+a.Body)
	}
	all := strings.Join(titles, "\n")
	for _, want := range []string{"Commander ban list changed | Banned: Dockside Extortionist. Unbanned: Mana Crypt", "Game Changers updated | Removed: Cyclonic Rift",
		"New Secret Lair drop: Doomsdrop", "Secret Lair drop today", "New Set is out today", "New Comprehensive Rules | Effective February 1, 2027"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing alert %q in:\n%s", want, all)
		}
	}
	// the phone that answered 410 is dropped
	p.mu.Lock()
	n := len(p.subs)
	p.mu.Unlock()
	if n != 1 {
		t.Fatalf("gone subscription kept: %d", n)
	}
	// nothing new: no repeats
	sent = nil
	p.Check(day)
	if len(sent) != 0 {
		t.Fatalf("repeated alerts: %v", sent)
	}
	// keys survive a restart
	q := &Push{Dir: p.Dir}
	q.Load()
	if q.PublicKey() != p.PublicKey() || len(q.subs) != 1 {
		t.Fatal("not saved")
	}
}
