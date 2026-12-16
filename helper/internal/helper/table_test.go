package helper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestApplyOps(t *testing.T) {
	var st map[string]any
	json.Unmarshal([]byte(`{"life":[40,40],"p":[{"name":"","cmd":{}},{"name":"B","cmd":{}}],"mon":-1}`), &st)
	ops := []tableOp{
		{T: "add", P: []any{"life", 1.0}, V: -3.0},
		{T: "add", P: []any{"life", 1.0}, V: -2.0}, // two phones tapping: both count
		{T: "set", P: []any{"p", 0.0, "name"}, V: "Justin"},
		{T: "add", P: []any{"p", 1.0, "cmd", "0"}, V: 5.0},
		{T: "set", P: []any{"mon"}, V: 1.0},
		{T: "del", P: []any{"p", 1.0, "name"}},
	}
	if err := applyOps(st, ops); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(st)
	want := `{"life":[40,35],"mon":1,"p":[{"cmd":{},"name":"Justin"},{"cmd":{"0":5}}]}`
	if string(b) != want {
		t.Fatalf("got %s", b)
	}
	if applyOps(st, []tableOp{{T: "add", P: []any{"life", 9.0}, V: 1.0}}) == nil {
		t.Fatal("out of range index accepted")
	}
	if applyOps(st, []tableOp{{T: "nope", P: []any{"x"}}}) == nil {
		t.Fatal("unknown op accepted")
	}
}

func TestTableFlow(t *testing.T) {
	ts := NewTables()
	srv := httptest.NewServer(ts.Handler())
	defer srv.Close()
	post := func(path, body string) (int, map[string]any) {
		r, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		return r.StatusCode, m
	}
	code, m := post("/table/new", `{"state":{"life":[20,20]}}`)
	if code != 200 || len(m["code"].(string)) != 6 {
		t.Fatalf("new: %d %v", code, m)
	}
	tc := m["code"].(string)
	// a phone listens
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/table/"+strings.ToLower(tc)+"/live", nil)
	lr, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(lr.Body)
	next := func() map[string]any {
		for sc.Scan() {
			if l := sc.Text(); strings.HasPrefix(l, "data: ") {
				var v map[string]any
				json.Unmarshal([]byte(l[6:]), &v)
				return v
			}
		}
		t.Fatal("stream ended")
		return nil
	}
	first := next()
	if first["phones"].(float64) < 1 {
		t.Fatalf("phones: %v", first)
	}
	code, _ = post("/table/"+tc+"/ops", `{"phone":"a","seq":1,"ops":[{"t":"add","p":["life",0],"v":-4}]}`)
	if code != 200 {
		t.Fatal(code)
	}
	// a retry of the same batch is not applied twice
	post("/table/"+tc+"/ops", `{"phone":"a","seq":1,"ops":[{"t":"add","p":["life",0],"v":-4}]}`)
	var got map[string]any
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got = next()
		if got["acks"].(map[string]any)["a"] == 1.0 {
			break
		}
	}
	life := got["state"].(map[string]any)["life"].([]any)
	if life[0].(float64) != 16 {
		t.Fatalf("life after ops: %v", life)
	}
	r, _ := http.Get(srv.URL + "/table/" + tc)
	var full map[string]any
	json.NewDecoder(r.Body).Decode(&full)
	if full["state"].(map[string]any)["life"].([]any)[0].(float64) != 16 {
		t.Fatalf("GET state: %v", full)
	}
	if r, _ := http.Get(srv.URL + "/table/NOPE00"); r.StatusCode != 404 {
		t.Fatal("unknown table should be 404")
	}
	if code, _ := post("/table/new", strings.Repeat("x", maxTableState+10)); code != 400 {
		t.Fatalf("huge body: %d", code)
	}
	// only /table paths exist on this port
	if r, _ := http.Get(srv.URL + "/api/backup"); r.StatusCode != 404 {
		t.Fatal("tables port serves other things")
	}
	_ = bytes.MinRead
}
