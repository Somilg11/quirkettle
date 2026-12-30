// Package integration runs real scenarios over HTTP against the demo merchants.
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"quirkettle/internal/app"
	"quirkettle/internal/assert"
	"quirkettle/internal/engine"
	"quirkettle/internal/report"
	"quirkettle/internal/runner"
	"quirkettle/internal/scenario"
	"quirkettle/internal/target"
)

func start(t *testing.T) *app.App {
	t.Helper()
	a, err := app.Open(app.Config{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func curated(t *testing.T, name string) *scenario.Plan {
	t.Helper()
	p, err := app.LoadScenario("../../scenarios/"+name+".yaml", nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func execute(t *testing.T, a *app.App, p *scenario.Plan, name string, minimize bool) *engine.Run {
	t.Helper()
	tgt, err := a.Targets.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	r := engine.New(p, tgt, "")
	if err := a.Engine.Execute(t.Context(), r, tgt, minimize); err != nil {
		t.Fatal(err)
	}
	return r
}

func failed(r *engine.Run) string {
	var out []string
	for _, a := range r.Assertions {
		if a.Status == assert.Fail {
			out = append(out, strings.TrimSpace(string(a.Invariant)+" "+a.PaymentID))
		}
	}
	return strings.Join(out, ",")
}

// The exact violated invariants are pinned, so a defect that stops being
// detected, or is detected for the wrong reason, breaks the build.
func TestCuratedScenariosAgainstEveryMerchant(t *testing.T) {
	cases := map[string]struct{ buggy, racy string }{
		"normal-lifecycle":               {"", ""},
		"duplicate-capture":              {"fulfillment_count", ""},
		"concurrent-duplicate-capture":   {"fulfillment_count", "fulfillment_count"},
		"captured-before-authorized":     {"order_status,no_state_regression,payment_status pay_demo_01", ""},
		"timeout-after-commit":           {"fulfillment_count", ""},
		"tampered-signature":             {"rejected_without_mutation,order_status,fulfillment_count,captured_amount_paise", ""},
		"failed-then-successful-payment": {"order_status,no_state_regression", ""},
		"partial-duplicate-refund":       {"refunded_amount_paise,refund_within_captured", ""},
		"storage-unavailable-retry":      {"order_status,fulfillment_count,captured_amount_paise,no_false_acknowledgment", ""},
		"unsupported-events":             {"refunded_amount_paise", ""},
		"shuffled-lifecycle":             {"order_status,no_state_regression", ""},
		"response-lost-redelivery":       {"fulfillment_count", ""},
	}
	files, _ := filepath.Glob("../../scenarios/*.yaml")
	if len(files) != len(cases) {
		t.Fatalf("%d scenarios on disk, %d covered here", len(files), len(cases))
	}
	a := start(t)
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel() // also proves that runs do not affect each other
			p := curated(t, name)
			if r := execute(t, a, p, "demo-fixed", false); r.Verdict != assert.VerdictPass {
				t.Errorf("fixed: %s, %s", r.Verdict, failed(r))
			}
			for tgt, want := range map[string]string{"demo-buggy": c.buggy, "demo-racy": c.racy} {
				r := execute(t, a, p, tgt, false)
				if got := failed(r); got != want || (r.Verdict == assert.VerdictPass) != (want == "") {
					t.Errorf("%s: %s, violated %q, want %q", tgt, r.Verdict, got, want)
				}
			}
		})
	}
}

func TestConcurrentDeliveriesOverlap(t *testing.T) {
	r := execute(t, start(t), curated(t, "concurrent-duplicate-capture"), "demo-racy", false)
	var latestStart, earliestEnd int64 = 0, 1 << 62
	n := 0
	for _, a := range r.Trace.Attempts {
		if a.Concurrent {
			n++
			latestStart, earliestEnd = max(latestStart, a.StartedUS), min(earliestEnd, a.FinishedUS)
		}
	}
	if n != 4 || latestStart >= earliestEnd {
		t.Errorf("%d deliveries; last start %d us, first finish %d us", n, latestStart, earliestEnd)
	}
}

// The state read between the timeout and the retry shows the first attempt was
// already committed, so the retry really is a duplicate.
func TestTimeoutHappensAfterCommit(t *testing.T) {
	r := execute(t, start(t), curated(t, "timeout-after-commit"), "demo-fixed", false)
	at := r.Trace.Attempts
	if len(at) != 2 || at[0].Outcome != runner.OutcomeTimeout || at[1].Status != 200 || !strings.Contains(at[1].Response, "duplicate") {
		t.Fatalf("attempts: %+v", at)
	}
	mid := r.Trace.Snapshots[1]
	if !strings.Contains(mid.Label, "before retry") || mid.State.Orders[0].Status != "paid" || len(mid.State.Fulfillments) != 1 {
		t.Errorf("state before the retry: %+v", mid)
	}
}

func TestReplayIsLogicallyIdentical(t *testing.T) {
	a := start(t)
	for _, name := range []string{"shuffled-lifecycle", "concurrent-duplicate-capture", "partial-duplicate-refund"} {
		for _, tgt := range []string{"demo-fixed", "demo-buggy"} {
			first := execute(t, a, curated(t, name), tgt, false)
			var buf bytes.Buffer
			if err := report.JSON(&buf, report.NewBundle(first, false)); err != nil {
				t.Fatal(err)
			}
			_, p, err := report.Load(buf.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			for range 3 {
				again := execute(t, a, p, tgt, false)
				if again.OutcomeDigest != first.OutcomeDigest {
					t.Errorf("%s @ %s: outcome changed on replay", name, tgt)
				}
				if again.Trace.Namespace == first.Trace.Namespace {
					t.Error("replay reused a namespace")
				}
			}
		}
	}
}

func TestMinimisedSequence(t *testing.T) {
	a := start(t)
	for name, want := range map[string]int{"concurrent-duplicate-capture": 2, "captured-before-authorized": 2, "tampered-signature": 1} {
		m := execute(t, a, curated(t, name), "demo-buggy", true).Minimized
		if m == nil || m.Deliveries != want || !m.Complete {
			t.Errorf("%s: %+v", name, m)
			continue
		}
		if r := execute(t, a, m.Plan, "demo-buggy", false); r.Verdict != assert.VerdictFail {
			t.Errorf("%s: minimised sequence gives %s on buggy", name, r.Verdict)
		}
		if r := execute(t, a, m.Plan, "demo-fixed", false); r.Verdict != assert.VerdictPass {
			t.Errorf("%s: minimised sequence gives %s on fixed", name, r.Verdict)
		}
	}
}

func TestCancellation(t *testing.T) {
	src := `{"version":1,"name":"slow","seed":1,"fixture":{"order_id":"order_demo_1","payment_id":"pay_demo_1","amount_paise":1000,"currency":"INR"},
		"steps":[{"event":"payment.captured"},{"event":"order.paid","delay_ms":2000}],"assert":[{"invariant":"order_status"}]}`
	s, err := scenario.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Compile()
	if err != nil {
		t.Fatal(err)
	}
	a := start(t)
	tgt, _ := a.Targets.Get("demo-fixed")
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	r, begin := engine.New(p, tgt, ""), time.Now()
	if err := a.Engine.Execute(ctx, r, tgt, true); err != nil {
		t.Fatal(err)
	}
	if r.Verdict != assert.VerdictCancelled || time.Since(begin) > time.Second {
		t.Errorf("%s after %s", r.Verdict, time.Since(begin))
	}
	saved, err := a.Store.Get(r.ID)
	if err != nil || saved.State != "finished" || saved.Verdict != assert.VerdictCancelled {
		t.Errorf("saved: %+v %v", saved, err)
	}
}

// custom registers a hand-written backend as a developer would.
func custom(t *testing.T, h http.HandlerFunc, hooks bool) *target.Target {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	x := &target.Target{Name: "custom", SetupURL: srv.URL + "/{namespace}/setup", WebhookURL: srv.URL + "/{namespace}/hook",
		StateURL: srv.URL + "/{namespace}/state", Secret: []byte("sekrit-value"), FaultHooks: hooks}
	if _, err := target.NewRegistry(false, x); err != nil {
		t.Fatal(err)
	}
	return x
}

func TestCustomBackendsAreNeverPassedByDefault(t *testing.T) {
	var hits atomic.Int32
	alwaysOK := func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if strings.HasSuffix(r.URL.Path, "/state") {
			ns := strings.Split(r.URL.Path, "/")[1]
			_ = json.NewEncoder(w).Encode(map[string]any{"namespace": ns, "orders": []any{map[string]any{"id": "order_demo_01", "status": "paid"}}})
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"secret":"sekrit-value","email":"someone@example.com"}`))
	}
	run := func(name string, h http.HandlerFunc) *engine.Run {
		tgt := custom(t, h, false)
		r := engine.New(curated(t, name), tgt, "")
		if err := (&engine.Engine{}).Execute(t.Context(), r, tgt, false); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := run("normal-lifecycle", alwaysOK)
	if r.Verdict != assert.VerdictUnknown || r.FailureClass != assert.ClassUnsupported {
		t.Errorf("partial adapter: %s/%s", r.Verdict, r.FailureClass)
	}
	b, _ := json.Marshal(r)
	for _, leak := range []string{"sekrit-value", "someone@example.com"} {
		if bytes.Contains(b, []byte(leak)) {
			t.Errorf("%s leaked into the run record", leak)
		}
	}
	hits.Store(0)
	if r = run("timeout-after-commit", alwaysOK); r.Verdict != assert.VerdictUnknown || hits.Load() != 0 {
		t.Errorf("missing fault hooks: %s after %d requests", r.Verdict, hits.Load())
	}
	r = run("normal-lifecycle", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/state") {
			_, _ = w.Write(bytes.Repeat([]byte(" "), 1<<20))
		}
	})
	if r.Verdict != assert.VerdictUnknown {
		t.Errorf("oversized state: %s", r.Verdict)
	}
	r = run("normal-lifecycle", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	if r.Verdict != assert.VerdictError || r.FailureClass != assert.ClassInfrastructure {
		t.Errorf("setup refused: %s/%s", r.Verdict, r.FailureClass)
	}
}

func TestExports(t *testing.T) {
	a := start(t)
	bad := execute(t, a, curated(t, "duplicate-capture"), "demo-buggy", false)
	good := execute(t, a, curated(t, "duplicate-capture"), "demo-fixed", false)
	var buf bytes.Buffer
	if err := report.JUnit(&buf, bad, good); err != nil {
		t.Fatal(err)
	}
	var x struct {
		Tests    int `xml:"tests,attr"`
		Failures int `xml:"failures,attr"`
		Errors   int `xml:"errors,attr"`
	}
	if err := xml.Unmarshal(buf.Bytes(), &x); err != nil || x.Failures != 1 || x.Errors != 0 || x.Tests != 12 {
		t.Errorf("junit: %+v %v", x, err)
	}

	// A stored run can be replayed, a modified bundle cannot.
	saved, err := a.Store.Get(bad.ID)
	if err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	_ = report.JSON(&buf, saved)
	if _, p, err := report.Load(buf.Bytes()); err != nil || p.Hash() != bad.PlanHash {
		t.Errorf("run report does not load: %v", err)
	}
	buf.Reset()
	_ = report.JSON(&buf, report.NewBundle(bad, false))
	edited := strings.Replace(buf.String(), `"amount_paise": 125000`, `"amount_paise": 1000`, 1)
	if _, _, err := report.Load([]byte(edited)); err == nil {
		t.Error("modified bundle accepted")
	}
	evs, err := a.Store.Events(bad.ID, 0)
	if err != nil || len(evs) != len(bad.Trace.Attempts)+len(bad.Trace.Snapshots) {
		t.Errorf("%d stored events: %v", len(evs), err)
	}
}
