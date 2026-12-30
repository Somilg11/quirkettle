package merchant

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"quirkettle/internal/catalog"
	"quirkettle/internal/observe"
)

var secret = []byte("test-secret")

const ns = "ns_0123456789abcdef0123456789abcdef"

func open(t *testing.T, path string) *Merchant {
	t.Helper()
	m, err := Open(path, secret, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func do(m *Merchant, method, path string, body []byte, h map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	for k, v := range h {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, r)
	return w
}

func setup(t *testing.T, m *Merchant, md mode, ns string) {
	t.Helper()
	w := do(m, "POST", "/"+string(md)+"/ns/"+ns+"/setup", []byte(`{"order_id":"order_demo_1","amount_paise":1000,"currency":"INR"}`), nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("setup: %d", w.Code)
	}
}

func ev(id string, typ catalog.EventType) catalog.Event {
	e := catalog.Event{ID: id, Type: typ, OrderID: "order_demo_1", PaymentID: "pay_demo_1", AmountPaise: 1000, Currency: "INR", OccurredAt: 1}
	if m, _ := catalog.Lookup(typ); m.Refund {
		e.RefundID, e.RefundAmountPaise = "rfnd_demo_1", 400
	}
	return e
}

func post(m *Merchant, md mode, ns string, e catalog.Event, extra map[string]string) int {
	body, _ := e.Body()
	h := map[string]string{catalog.HeaderEventID: e.ID, catalog.HeaderSignature: catalog.Sign(body, secret)}
	for k, v := range extra {
		h[k] = v
	}
	return do(m, "POST", "/"+string(md)+"/ns/"+ns+"/webhooks/razorpay", body, h).Code
}

func state(t *testing.T, m *Merchant, md mode, ns string) observe.State {
	t.Helper()
	w := do(m, "GET", "/"+string(md)+"/ns/"+ns+"/state", nil, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("state: %d", w.Code)
	}
	var s observe.State
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Sixteen goroutines deliver one event. Only the corrected merchant survives.
func TestConcurrentDuplicates(t *testing.T) {
	for md, once := range map[mode]bool{fixed: true, racy: false, buggy: false} {
		m := open(t, filepath.Join(t.TempDir(), "m.db"))
		setup(t, m, md, ns)
		gate := make(chan struct{})
		var wg sync.WaitGroup
		for range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-gate
				if c := post(m, md, ns, ev("event_c", catalog.PaymentCaptured), nil); c != 200 {
					t.Errorf("%s: status %d", md, c)
				}
			}()
		}
		close(gate)
		wg.Wait()
		if n := len(state(t, m, md, ns).Fulfillments); (n == 1) != once {
			t.Errorf("%s: %d fulfillments", md, n)
		}
	}
}

func TestRacyHandlesSequentialDuplicates(t *testing.T) {
	m := open(t, filepath.Join(t.TempDir(), "m.db"))
	setup(t, m, racy, ns)
	for range 3 {
		post(m, racy, ns, ev("event_c", catalog.PaymentCaptured), nil)
	}
	if n := len(state(t, m, racy, ns).Fulfillments); n != 1 {
		t.Errorf("%d fulfillments", n)
	}
}

func TestSignatureEnforcement(t *testing.T) {
	forged := map[string]map[string]string{
		"missing": {catalog.HeaderSignature: ""},
		"wrong":   {catalog.HeaderSignature: strings.Repeat("ab", 32)},
	}
	for name, h := range forged {
		m := open(t, filepath.Join(t.TempDir(), "m.db"))
		setup(t, m, fixed, ns)
		setup(t, m, buggy, ns)
		before := state(t, m, fixed, ns)
		if c := post(m, fixed, ns, ev("event_c", catalog.PaymentCaptured), h); c != http.StatusUnauthorized {
			t.Errorf("%s: fixed answered %d", name, c)
		}
		if after := state(t, m, fixed, ns); after.Orders[0] != before.Orders[0] || len(after.Payments)+len(after.Fulfillments) != 0 {
			t.Errorf("%s: fixed changed state: %+v", name, after)
		}
		post(m, buggy, ns, ev("event_c", catalog.PaymentCaptured), h)
		if len(state(t, m, buggy, ns).Fulfillments) != 1 {
			t.Errorf("%s: the buggy defect is gone", name)
		}
	}
}

func TestFixedRules(t *testing.T) {
	m := open(t, filepath.Join(t.TempDir(), "m.db"))
	setup(t, m, fixed, ns)
	short := ev("event_short", catalog.PaymentCaptured)
	short.AmountPaise = 1
	if c := post(m, fixed, ns, short, nil); c != http.StatusUnprocessableEntity {
		t.Errorf("underpayment answered %d", c)
	}
	if c := post(m, fixed, ns, ev("event_c", catalog.PaymentCaptured), map[string]string{HeaderFault: "storage_unavailable"}); c != http.StatusServiceUnavailable {
		t.Errorf("failed write answered %d", c)
	}
	if s := state(t, m, fixed, ns); len(s.Payments) != 0 {
		t.Errorf("rolled-back write left %+v", s.Payments)
	}
	for _, e := range []catalog.Event{ev("event_c", catalog.PaymentCaptured), ev("event_a", catalog.PaymentAuthorized),
		ev("event_r1", catalog.RefundCreated), ev("event_r2", catalog.RefundProcessed), ev("event_r3", catalog.RefundSpeedChanged)} {
		if c := post(m, fixed, ns, e, nil); c != 200 {
			t.Errorf("%s answered %d", e.Type, c)
		}
	}
	over := ev("event_r4", catalog.RefundProcessed)
	over.RefundID, over.RefundAmountPaise = "rfnd_demo_2", 601
	if c := post(m, fixed, ns, over, nil); c != http.StatusUnprocessableEntity {
		t.Errorf("over-refund answered %d", c)
	}
	s := state(t, m, fixed, ns)
	if s.Orders[0].Status != "paid" || s.Payments[0].Status != "captured" || *s.Payments[0].RefundedPaise != 400 || len(s.Fulfillments) != 1 {
		t.Errorf("state %+v", s)
	}
}

func TestStatePersistsAndNamespacesAreIsolated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	m := open(t, path)
	other := strings.Replace(ns, "0", "f", 1)
	setup(t, m, fixed, ns)
	setup(t, m, fixed, other)
	setup(t, m, buggy, ns)
	post(m, fixed, ns, ev("event_c", catalog.PaymentCaptured), nil)
	_ = m.Close()
	m = open(t, path)
	if state(t, m, fixed, ns).Orders[0].Status != "paid" {
		t.Error("state was lost on restart")
	}
	if state(t, m, fixed, other).Orders[0].Status != "created" || state(t, m, buggy, ns).Orders[0].Status != "created" {
		t.Error("a run leaked into another namespace")
	}
}

func TestBadRequests(t *testing.T) {
	m := open(t, filepath.Join(t.TempDir(), "m.db"))
	setup(t, m, fixed, ns)
	big := bytes.Repeat([]byte("a"), maxBody+1)
	for want, w := range map[int]*httptest.ResponseRecorder{
		http.StatusRequestEntityTooLarge: do(m, "POST", "/fixed/ns/"+ns+"/webhooks/razorpay", big, nil),
		http.StatusBadRequest: do(m, "POST", "/fixed/ns/"+ns+"/webhooks/razorpay", []byte("{"),
			map[string]string{catalog.HeaderSignature: catalog.Sign([]byte("{"), secret), catalog.HeaderEventID: "event_x"}),
		http.StatusNotFound: do(m, "GET", "/fixed/ns/not-a-namespace/state", nil, nil),
		http.StatusConflict: do(m, "POST", "/fixed/ns/"+ns+"/setup", []byte(`{"order_id":"o","amount_paise":1,"currency":"INR"}`), nil),
	} {
		if w.Code != want {
			t.Errorf("got %d, want %d", w.Code, want)
		}
	}
}
