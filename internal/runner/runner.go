// Package runner executes a compiled plan against one registered target and
// records what happened. It draws no conclusions.
package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"

	"quirkettle/internal/catalog"
	"quirkettle/internal/observe"
	"quirkettle/internal/scenario"
	"quirkettle/internal/target"
)

// HeaderFault asks a target with fault hooks to misbehave.
const HeaderFault = "X-Quirkettle-Fault"

const (
	maxResponse = 64 << 10
	maxExcerpt  = 512
)

// Attempt outcomes as the simulated gateway sees them.
const (
	OutcomeResponse   = "response"
	OutcomeTimeout    = "timeout"
	OutcomeConnection = "connection_error"
	OutcomeCancelled  = "cancelled"
)

// Attempt is one delivery attempt. Times are microseconds from run start.
type Attempt struct {
	Seq        int               `json:"seq"`
	Group      int               `json:"group"`
	Delivery   int               `json:"delivery"`
	Number     int               `json:"number"`
	Concurrent bool              `json:"concurrent"`
	EventID    string            `json:"event_id"`
	EventType  catalog.EventType `json:"event_type"`
	Fault      scenario.Fault    `json:"fault,omitempty"`
	Signature  string            `json:"signature"` // valid, tampered or missing
	StartedUS  int64             `json:"started_us"`
	FinishedUS int64             `json:"finished_us"`
	Outcome    string            `json:"outcome"`
	Status     int               `json:"status,omitempty"`
	// HiddenStatus is the real answer when a response_lost fault hid it.
	HiddenStatus int             `json:"hidden_status,omitempty"`
	Response     string          `json:"response,omitempty"`
	Error        string          `json:"error,omitempty"`
	BodySHA256   string          `json:"body_sha256"`
	Payload      json.RawMessage `json:"payload"`
}

// Acked reports whether the gateway saw a 2xx.
func (a Attempt) Acked() bool {
	return a.Outcome == OutcomeResponse && a.Status >= 200 && a.Status < 300
}

// Snapshot is the target state read at one point in the run.
type Snapshot struct {
	Seq   int            `json:"seq"`
	Group int            `json:"group"` // -1 before the first group
	Label string         `json:"label"`
	AtUS  int64          `json:"at_us"`
	State *observe.State `json:"state"`
	Error string         `json:"error,omitempty"`
}

// Trace is the evidence from one run.
type Trace struct {
	Namespace string     `json:"namespace"`
	Attempts  []Attempt  `json:"attempts"`
	Snapshots []Snapshot `json:"snapshots"`
}

// ErrSetup means the target never accepted the disposable namespace.
var ErrSetup = errors.New("target setup failed")

// Observer receives evidence as it is recorded. Calls are serialized.
type Observer func(kind string, v any)

type run struct {
	plan   *scenario.Plan
	tgt    *target.Target
	client *http.Client
	start  time.Time
	watch  Observer

	mu    sync.Mutex
	seq   int
	trace *Trace
}

// NewNamespace returns an unguessable run namespace.
func NewNamespace() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return "ns_" + hex.EncodeToString(b[:])
}

// Execute runs the plan in a fresh namespace. The trace is returned even when
// the run is cut short.
func Execute(ctx context.Context, plan *scenario.Plan, tgt *target.Target, watch Observer) (*Trace, error) {
	if watch == nil {
		watch = func(string, any) {}
	}
	ctx, cancel := context.WithTimeout(ctx, (scenario.MaxRuntimeMS+10_000)*time.Millisecond)
	defer cancel()
	r := &run{plan: plan, tgt: tgt, client: tgt.Client(), start: time.Now(), watch: watch,
		trace: &Trace{Namespace: NewNamespace(), Attempts: []Attempt{}, Snapshots: []Snapshot{}}}
	defer r.client.CloseIdleConnections()

	if err := r.setup(ctx); err != nil {
		if ctx.Err() != nil {
			return r.trace, ctx.Err()
		}
		return r.trace, fmt.Errorf("%w: %w", ErrSetup, err)
	}
	r.snapshot(ctx, -1, "initial state")
	for _, g := range plan.Groups {
		var wg sync.WaitGroup
		gate := make(chan struct{})
		var ready sync.WaitGroup
		for _, d := range g.Deliveries {
			wg.Add(1)
			ready.Add(1)
			go func() {
				defer wg.Done()
				ready.Done()
				<-gate // every copy is released at once
				r.deliver(ctx, g, d)
			}()
		}
		ready.Wait()
		close(gate)
		wg.Wait()
		if ctx.Err() != nil {
			return r.trace, ctx.Err()
		}
		r.snapshot(ctx, g.Index, fmt.Sprintf("after step %d", g.Index+1))
	}
	return r.trace, ctx.Err()
}

func (r *run) setup(ctx context.Context) error {
	f := r.plan.Fixture
	body, err := json.Marshal(map[string]any{"order_id": f.OrderID, "amount_paise": f.AmountPaise, "currency": f.Currency})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.Expand(r.tgt.SetupURL, r.trace.Namespace), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponse))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("setup answered %d", resp.StatusCode)
	}
	return nil
}

func (r *run) snapshot(ctx context.Context, group int, label string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	s := Snapshot{Group: group, Label: label}
	state, err := observe.Read(ctx, r.client, target.Expand(r.tgt.StateURL, r.trace.Namespace), r.trace.Namespace)
	if err != nil {
		s.Error = r.redact(err.Error())
	}
	s.State, s.AtUS = state, time.Since(r.start).Microseconds()
	r.mu.Lock()
	defer r.mu.Unlock()
	s.Seq = r.seq
	r.seq++
	r.trace.Snapshots = append(r.trace.Snapshots, s)
	r.watch("snapshot", s)
}

func (r *run) deliver(ctx context.Context, g scenario.Group, d scenario.Delivery) {
	if !sleep(ctx, d.DelayMS) {
		return
	}
	for n := 1; n <= d.Retries+1; n++ {
		if n > 1 && !sleep(ctx, d.RetryBackoffMS) {
			return
		}
		fault := scenario.FaultNone
		if n <= d.FaultAttempts {
			fault = d.Fault
		}
		a := r.attempt(ctx, d.Event, fault)
		a.Group, a.Delivery, a.Number, a.Concurrent = g.Index, d.Index, n, g.Concurrent
		r.mu.Lock()
		a.Seq = r.seq
		r.seq++
		r.trace.Attempts = append(r.trace.Attempts, a)
		r.watch("attempt", a)
		r.mu.Unlock()
		if a.Acked() || a.Outcome == OutcomeCancelled {
			return
		}
		// Capture proof of what the target did before the gateway tries again.
		if !g.Concurrent && n <= d.Retries && a.Outcome != OutcomeResponse {
			r.snapshot(ctx, g.Index, fmt.Sprintf("step %d, before retry %d", g.Index+1, n))
		}
	}
}

func (r *run) attempt(ctx context.Context, ev catalog.Event, fault scenario.Fault) (a Attempt) {
	a = Attempt{EventID: ev.ID, EventType: ev.Type, Fault: fault, Signature: "valid"}
	body, err := ev.Body()
	if err != nil {
		a.Outcome, a.Error = OutcomeConnection, err.Error()
		return a
	}
	sig := catalog.Sign(body, r.tgt.Secret)
	switch fault {
	case scenario.FaultTamperedBody:
		// Changes the payer-visible notes, so only the signature gives it away.
		body = bytes.Replace(body, []byte("quirkettle-synthetic"), []byte("quirkettle-tampered!"), 1)
		a.Signature = "tampered"
	case scenario.FaultMissingSignature:
		sig, a.Signature = "", "missing"
	}
	sum := sha256.Sum256(body)
	a.BodySHA256, a.Payload = hex.EncodeToString(sum[:]), body

	a.StartedUS = time.Since(r.start).Microseconds()
	defer func() { a.FinishedUS = time.Since(r.start).Microseconds() }()
	if fault == scenario.FaultConnectionDrop {
		a.Outcome, a.Error = OutcomeConnection, "injected: connection dropped before the request was sent"
		return a
	}
	actx, cancel := context.WithTimeout(ctx, time.Duration(r.plan.TimeoutMS)*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(actx, http.MethodPost, target.Expand(r.tgt.WebhookURL, r.trace.Namespace), bytes.NewReader(body))
	if err != nil {
		a.Outcome, a.Error = OutcomeConnection, r.redact(err.Error())
		return a
	}
	// Go replays some requests on a stale connection when it can rewind the
	// body. Every delivery must be explicit in the trace, so prevent that.
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "quirkettle")
	req.Header.Set(catalog.HeaderEventID, ev.ID)
	if sig != "" {
		req.Header.Set(catalog.HeaderSignature, sig)
	}
	if fault.NeedsHook() {
		req.Header.Set(HeaderFault, string(fault))
	}
	resp, err := r.client.Do(req)
	var answer []byte
	if err == nil {
		answer, err = io.ReadAll(io.LimitReader(resp.Body, maxResponse))
		_ = resp.Body.Close()
	}
	switch {
	case ctx.Err() != nil:
		a.Outcome, a.Error = OutcomeCancelled, "run cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		a.Outcome, a.Error = OutcomeTimeout, fmt.Sprintf("no response within %d ms", r.plan.TimeoutMS)
	case err != nil:
		a.Outcome, a.Error = OutcomeConnection, r.redact(err.Error())
	case fault == scenario.FaultResponseLost:
		a.Outcome, a.HiddenStatus = OutcomeTimeout, resp.StatusCode
		a.Error = "injected: the target answered but the response was discarded"
	default:
		a.Outcome, a.Status = OutcomeResponse, resp.StatusCode
		a.Response = r.redact(string(answer[:min(len(answer), maxExcerpt)]))
	}
	return a
}

var sensitive = regexp.MustCompile(`(?i)("?(?:authorization|api[_-]?key|secret|token|password|signature|email|contact|card|vpa)"?\s*[:=]\s*)("[^"]*"?|[^\s,}]+(?: [^\s,}"]+)?)|rzp_(?:live|test)_\w+|\b[a-f0-9]{64}\b`)

// redact strips secrets and personal fields from text kept in the trace.
func (r *run) redact(s string) string {
	s = string(bytes.ReplaceAll([]byte(s), r.tgt.Secret, []byte("[redacted]")))
	return sensitive.ReplaceAllString(s, "${1}[redacted]")
}

func sleep(ctx context.Context, ms int) bool {
	if ms <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
