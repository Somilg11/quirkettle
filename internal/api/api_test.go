package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"quirkettle/internal/ai"
	"quirkettle/internal/app"
	"quirkettle/internal/engine"
)

type client struct {
	t    *testing.T
	base string
}

func serve(t *testing.T) client {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	a, err := app.Open(app.Config{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(a, &ai.Author{}, log, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); s.Close(); _ = a.Close() })
	return client{t, srv.URL}
}

func (c client) do(method, path, body string, h map[string]string) (int, string) {
	c.t.Helper()
	r, err := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if method == "POST" {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range h {
		if k == "Host" {
			r.Host = v
		} else {
			r.Header.Set(k, v)
		}
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (c client) source(name string) string {
	c.t.Helper()
	_, body := c.do("GET", "/api/scenarios", "", nil)
	var list []curated
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		c.t.Fatal(err)
	}
	for _, x := range list {
		if x.Name == name {
			return x.YAML
		}
	}
	c.t.Fatalf("no scenario %s", name)
	return ""
}

func (c client) post(path string, in any) (int, string) {
	b, _ := json.Marshal(in)
	return c.do("POST", path, string(b), nil)
}

func (c client) wait(body string) engine.Run {
	c.t.Helper()
	var ref struct{ ID string }
	if err := json.Unmarshal([]byte(body), &ref); err != nil || ref.ID == "" {
		c.t.Fatalf("no run id in %s", body)
	}
	for range 200 {
		_, b := c.do("GET", "/api/runs/"+ref.ID, "", nil)
		var r engine.Run
		if err := json.Unmarshal([]byte(b), &r); err != nil {
			c.t.Fatal(err)
		}
		if r.State == "finished" {
			return r
		}
		time.Sleep(25 * time.Millisecond)
	}
	c.t.Fatal("run did not finish")
	return engine.Run{}
}

func TestRunReplayExplainReport(t *testing.T) {
	c := serve(t)
	code, body := c.post("/api/runs", map[string]any{"source": c.source("duplicate-capture"), "target": "demo-buggy", "seed": 9})
	if code != 202 {
		t.Fatalf("%d %s", code, body)
	}
	r := c.wait(body)
	if r.Verdict != "fail" || r.Plan.Seed != 9 || r.Plan.Source != "curated" || r.Minimized == nil {
		t.Errorf("run: %s seed %d source %s", r.Verdict, r.Plan.Seed, r.Plan.Source)
	}
	path := "/api/runs/" + r.ID
	_, body = c.post(path+"/replay", map[string]any{"target": "demo-fixed", "minimized": true})
	if again := c.wait(body); again.Verdict != "pass" || again.ParentID != r.ID || again.PlanHash != r.Minimized.PlanHash {
		t.Errorf("replay: %s", again.Verdict)
	}
	if code, body = c.post(path+"/explain", map[string]any{"ai": true}); code != 200 || !strings.Contains(body, "Store the event ID") || !strings.Contains(body, "no AI provider") {
		t.Errorf("explain: %d %s", code, body)
	}
	for format, want := range map[string]string{"json": engine.Kind, "junit": "<testsuites", "bundle": "quirkettle.replay", "minimized": `"minimized": true`} {
		if code, body := c.do("GET", path+"/report?format="+format, "", nil); code != 200 || !strings.Contains(body, want) {
			t.Errorf("%s: %d", format, code)
		}
	}
	if code, body = c.do("GET", path+"/events?after=2", "", nil); code != 200 || strings.Contains(body, `"seq":2,"kind"`) || !strings.Contains(body, `"seq":3,"kind"`) {
		t.Errorf("events: %d %s", code, body)
	}
	if code, _ = c.post(path+"/cancel", map[string]any{}); code != 409 {
		t.Errorf("cancel of a finished run: %d", code)
	}
}

func TestCancelAndQueueBound(t *testing.T) {
	c := serve(t)
	slow := strings.Replace(c.source("normal-lifecycle"), "    id: event_paid_01", "    id: event_paid_01\n    delay_ms: 2000", 1)
	var ids []string
	full := false
	for range queueSize + workers + 4 {
		code, body := c.post("/api/runs", map[string]any{"source": slow, "target": "demo-fixed"})
		if code == 429 {
			full = true
			break
		}
		var ref struct{ ID string }
		_ = json.Unmarshal([]byte(body), &ref)
		ids = append(ids, ref.ID)
	}
	if !full {
		t.Error("the queue is not bounded")
	}
	for _, id := range ids {
		c.post("/api/runs/"+id+"/cancel", map[string]any{})
	}
	begin := time.Now()
	r := c.wait(`{"id":"` + ids[len(ids)-1] + `"}`)
	if r.Verdict != "cancelled" || time.Since(begin) > 2*time.Second {
		t.Errorf("%s after %s", r.Verdict, time.Since(begin))
	}
	if r.Plan.Source != "user" {
		t.Errorf("an edited curated scenario is labelled %s", r.Plan.Source)
	}
}

func TestGuards(t *testing.T) {
	c := serve(t)
	ok := `{"hypothesis":"late authorization"}`
	cases := []struct {
		name, method, path, body string
		h                        map[string]string
		code                     int
		contains                 string
	}{
		{"rebinding host", "GET", "/api/runs", "", map[string]string{"Host": "evil.example"}, 403, "forbidden_host"},
		{"foreign origin", "POST", "/api/scenarios/suggest", ok, map[string]string{"Origin": "https://evil.example"}, 403, "forbidden_origin"},
		{"null origin", "POST", "/api/scenarios/suggest", ok, map[string]string{"Origin": "null"}, 403, "forbidden_origin"},
		{"form post", "POST", "/api/scenarios/suggest", ok, map[string]string{"Content-Type": "text/plain"}, 415, "unsupported_media_type"},
		{"local origin", "POST", "/api/scenarios/suggest", ok, map[string]string{"Origin": "http://localhost:3000"}, 200, "offline"},
		{"unknown field", "POST", "/api/runs", `{"url":"http://x"}`, nil, 400, "bad_request"},
		{"large body", "POST", "/api/runs", `{"source":"` + strings.Repeat("a", maxBody) + `"}`, nil, 413, "too_large"},
		{"bad scenario", "POST", "/api/scenarios/validate", `{"source":"version: 1"}`, nil, 422, "problems"},
		{"short hypothesis", "POST", "/api/scenarios/suggest", `{"hypothesis":"x"}`, nil, 422, "invalid_hypothesis"},
		{"path traversal", "GET", "/api/runs/..%2f..%2fetc%2fpasswd", "", nil, 404, "not_found"},
		{"unknown run", "GET", "/api/runs/run_" + strings.Repeat("0", 32), "", nil, 404, "run_not_found"},
		{"unknown path", "GET", "/api/nope", "", nil, 404, "not_found"},
	}
	for _, x := range cases {
		if code, body := c.do(x.method, x.path, x.body, x.h); code != x.code || !strings.Contains(body, x.contains) {
			t.Errorf("%s: %d %s", x.name, code, body)
		}
	}
	if code, body := c.post("/api/runs", map[string]any{"source": c.source("normal-lifecycle"), "target": "http://169.254.169.254"}); code != 422 || !strings.Contains(body, "unknown_target") {
		t.Errorf("URL as target: %d %s", code, body)
	}
}
