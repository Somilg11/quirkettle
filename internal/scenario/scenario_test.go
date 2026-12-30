package scenario

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const base = `version: 1
name: t
seed: 7
fixture: {order_id: order_demo_1, payment_id: pay_demo_1, amount_paise: 1000, currency: INR}
steps:
%s
assert:
%s
`

const capture = "  - {event: payment.captured, id: event_c}"
const paid = "  - {invariant: order_status}"

func compile(steps, asserts string) (*Plan, error) {
	s, err := Parse([]byte(fmt.Sprintf(base, steps, asserts)))
	if err != nil {
		return nil, err
	}
	return s.Compile()
}

func TestCuratedScenariosCompile(t *testing.T) {
	files, _ := filepath.Glob("../../scenarios/*.yaml")
	if len(files) < 10 {
		t.Fatalf("only %d curated scenarios", len(files))
	}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s, err := Parse(src)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		a, err := s.Compile()
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if a.Name+".yaml" != filepath.Base(f) || a.Source != SourceCurated {
			t.Errorf("%s: name or source mismatch", f)
		}
		b, _ := s.Compile()
		if a.Hash() != b.Hash() {
			t.Errorf("%s: compile is not deterministic", f)
		}
		// The explicit form used by minimisation must describe the same run.
		explicit := a.Without(nil)
		y, err := explicit.YAML()
		if err != nil {
			t.Fatal(err)
		}
		again, err := Parse(y)
		if err != nil {
			t.Fatalf("%s: round trip: %v", f, err)
		}
		c, err := again.Compile()
		if err != nil {
			t.Fatalf("%s: round trip: %v", f, err)
		}
		if c.Hash() != a.Hash() {
			t.Errorf("%s: explicit form compiles to a different plan", f)
		}
	}
}

func TestRejects(t *testing.T) {
	many := strings.Repeat(capture+"\n", MaxDeliveries+1)
	wide := "  - parallel:\n" + strings.Repeat("      - {event: payment.captured, id: event_c}\n", MaxConcurrency+1)
	slow := strings.Repeat("  - {event: payment.captured, id: event_c, delay_ms: 2000}\n", 20)
	cases := map[string]struct{ steps, asserts, want string }{
		"unknown field":        {"  - {event: payment.captured, url: 'http://x'}", paid, "url"},
		"duplicate key":        {"  - {event: payment.captured, event: order.paid}", paid, "already"},
		"off-catalog event":    {"  - {event: payment.stolen}", paid, "not in the catalog"},
		"live-looking payment": {"  - {event: payment.captured, payment_id: pay_LiveAbc123XyZ0}", paid, "synthetic"},
		"path traversal id":    {"  - {event: payment.captured, id: ../../etc}", paid, "event_cap_01"},
		"unknown fault":        {"  - {event: payment.captured, fault: rm_rf}", paid, "unknown fault"},
		"too many retries":     {"  - {event: payment.captured, retries: 99}", paid, "retries"},
		"negative delay":       {"  - {event: payment.captured, delay_ms: -1}", paid, "delay_ms"},
		"too many events":      {many, paid, "more than"},
		"too concurrent":       {wide, paid, "at most 8"},
		"too slow":             {slow, paid, "runtime"},
		"nested group":         {"  - parallel:\n      - parallel: [{event: order.paid}]\n      - {event: order.paid}", paid, "nested"},
		"group with fields":    {"  - {delay_ms: 5, parallel: [{event: order.paid}, {event: order.paid}]}", paid, "only parallel"},
		"id reuse":             {capture + "\n  - {event: order.paid, id: event_c}", paid, "reused"},
		"refund, no capture":   {"  - {event: refund.processed, refund_id: rfnd_demo_1, refund_amount_paise: 5}", paid, "never captured"},
		"refund too large": {capture + "\n  - {event: refund.processed, refund_id: rfnd_demo_1, refund_amount_paise: 600}\n" +
			"  - {event: refund.processed, refund_id: rfnd_demo_2, refund_amount_paise: 600}", paid, "exceed"},
		"refund changes amount": {capture + "\n  - {event: refund.created, refund_id: rfnd_demo_1, refund_amount_paise: 6}\n" +
			"  - {event: refund.processed, refund_id: rfnd_demo_1, refund_amount_paise: 7}", paid, "must match"},
		"unknown invariant": {capture, "  - {invariant: vibes}", "unknown invariant"},
		"wrong oracle":      {capture, "  - {invariant: fulfillment_count, expected: 2}", "contradicts"},
		"float amount":      {capture, "  - {invariant: captured_amount_paise, expected: 1000.0}", "integer"},
		"vacuous check":     {capture, "  - {invariant: rejected_without_mutation}", "needs a tampered"},
		"no steps":          {"  []", paid, "at least one step"},
		"no assertions":     {capture, "  []", "at least one invariant"},
	}
	for name, c := range cases {
		_, err := compile(c.steps, c.asserts)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		all := err.Error()
		if e, ok := err.(*Error); ok {
			all = strings.Join(e.Problems, "\n")
		}
		if !strings.Contains(all, c.want) {
			t.Errorf("%s: %q does not mention %q", name, all, c.want)
		}
	}
	if _, err := Parse(make([]byte, MaxSourceBytes+1)); err == nil {
		t.Error("oversized source accepted")
	}
	if _, err := Parse([]byte("version: 1\n---\nversion: 1\n")); err == nil {
		t.Error("two documents accepted")
	}
	if _, err := Parse(nil); err == nil {
		t.Error("empty source accepted")
	}
}

func TestSeedControlsOrderAndDelay(t *testing.T) {
	src, err := os.ReadFile("../../scenarios/shuffled-lifecycle.yaml")
	if err != nil {
		t.Fatal(err)
	}
	orders := map[string]bool{}
	for seed := int64(0); seed < 20; seed++ {
		s, _ := Parse(src)
		s.Seed = seed
		p, err := s.Compile()
		if err != nil {
			t.Fatal(err)
		}
		key := ""
		for _, d := range p.Deliveries() {
			key += string(d.Event.Type) + ">"
		}
		orders[key] = true
	}
	if len(orders) < 5 {
		t.Errorf("20 seeds gave only %d orders", len(orders))
	}
}

func TestModel(t *testing.T) {
	cases := map[string]struct {
		steps              string
		order              string
		fulfilled, capture int64
	}{
		"authorized only":        {"  - {event: payment.authorized}", "attempted", 0, 0},
		"tampered":               {"  - {event: payment.captured, fault: tampered_body}", "created", 0, 0},
		"dropped, no retry":      {"  - {event: payment.captured, fault: connection_drop}", "created", 0, 0},
		"dropped, retried":       {"  - {event: payment.captured, fault: connection_drop, retries: 1}", "paid", 1, 1000},
		"committed, no retry":    {"  - {event: payment.captured, fault: timeout_after_commit}", "paid", 1, 1000},
		"unknown event":          {"  - {event: quirkettle.unknown}", "created", 0, 0},
		"two captured payments":  {capture + "\n  - {event: payment.captured, payment_id: pay_demo_2}", "paid", 1, 2000},
		"late failure, same pay": {capture + "\n  - {event: payment.failed}", "paid", 1, 1000},
	}
	for name, c := range cases {
		p, err := compile(c.steps, paid)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		x := Expect(p)
		if x.OrderStatus != c.order || x.Fulfillments != c.fulfilled || x.CapturedPaise != c.capture {
			t.Errorf("%s: got %+v", name, x)
		}
	}
}

func FuzzParseCompile(f *testing.F) {
	f.Add([]byte(fmt.Sprintf(base, capture, paid)))
	f.Fuzz(func(_ *testing.T, src []byte) {
		if s, err := Parse(src); err == nil {
			_, _ = s.Compile() // must not panic
		}
	})
}
