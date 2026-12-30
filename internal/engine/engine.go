// Package engine ties compile, execution, judgement and minimisation together.
package engine

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"quirkettle/internal/assert"
	"quirkettle/internal/runner"
	"quirkettle/internal/scenario"
	"quirkettle/internal/target"
)

// Kind marks a serialized Run.
const Kind = "quirkettle.run"

// Limits on minimisation, which reruns the scenario many times.
const (
	maxMinimizeRuns = 24
	maxMinimizeTime = 60 * time.Second
)

// Minimized is the smallest failing sequence found.
type Minimized struct {
	Plan               *scenario.Plan `json:"plan"`
	PlanHash           string         `json:"plan_hash"`
	OriginalDeliveries int            `json:"original_deliveries"`
	Deliveries         int            `json:"deliveries"`
	Runs               int            `json:"runs"`
	// Complete means no single remaining delivery can be removed. It is false
	// when the budget ran out first.
	Complete bool `json:"complete"`
}

// Run is a complete, self-describing run record.
type Run struct {
	Kind           string          `json:"kind"`
	ID             string          `json:"id"`
	ParentID       string          `json:"parent_id,omitempty"`
	State          string          `json:"state"` // queued, running or finished
	Target         target.Info     `json:"target"`
	Plan           *scenario.Plan  `json:"plan"`
	PlanHash       string          `json:"plan_hash"`
	CreatedAt      time.Time       `json:"created_at"`
	DurationMS     int64           `json:"duration_ms"`
	Verdict        assert.Verdict  `json:"verdict,omitempty"`
	FailureClass   assert.Class    `json:"failure_class,omitempty"`
	Message        string          `json:"message,omitempty"`
	DeliveryErrors []string        `json:"delivery_errors"`
	OutcomeDigest  string          `json:"outcome_digest,omitempty"`
	Assertions     []assert.Result `json:"assertions"`
	Trace          *runner.Trace   `json:"trace"`
	Minimized      *Minimized      `json:"minimized,omitempty"`
}

// Store persists runs and their evidence as it arrives.
type Store interface {
	Save(*Run) error
	AppendEvent(runID, kind string, v any) error
}

// Engine executes runs. Store may be nil.
type Engine struct{ Store Store }

// New prepares a run record without executing it.
func New(plan *scenario.Plan, tgt *target.Target, parent string) *Run {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return &Run{
		Kind: Kind, ID: "run_" + hex.EncodeToString(b[:]), ParentID: parent, State: "queued",
		Target: tgt.Info(), Plan: plan, PlanHash: plan.Hash(), CreatedAt: time.Now().UTC(),
		DeliveryErrors: []string{}, Assertions: []assert.Result{},
	}
}

// Execute performs a prepared run. The returned error covers persistence only;
// everything about the target is in the run's verdict.
func (e *Engine) Execute(ctx context.Context, r *Run, tgt *target.Target, minimize bool) error {
	r.State = "running"
	if err := e.save(r); err != nil {
		return err
	}
	var storeErr error
	watch := func(kind string, v any) {
		if e.Store != nil && storeErr == nil {
			storeErr = e.Store.AppendEvent(r.ID, kind, v)
		}
	}
	start := time.Now()
	once(ctx, r, tgt, watch)
	r.DurationMS = time.Since(start).Milliseconds()
	if minimize && r.Verdict == assert.VerdictFail {
		r.Minimized = shrink(ctx, r, tgt)
	}
	r.State = "finished"
	return errors.Join(storeErr, e.save(r))
}

func (e *Engine) save(r *Run) error {
	if e.Store == nil {
		return nil
	}
	return e.Store.Save(r)
}

// once runs the plan and fills in the outcome.
func once(ctx context.Context, r *Run, tgt *target.Target, watch runner.Observer) {
	for _, d := range r.Plan.Deliveries() {
		if d.Fault.NeedsHook() && !tgt.FaultHooks {
			r.Trace = &runner.Trace{Attempts: []runner.Attempt{}, Snapshots: []runner.Snapshot{}}
			r.Verdict, r.FailureClass = assert.VerdictUnknown, assert.ClassUnsupported
			r.Message = fmt.Sprintf("target %s has no fault hooks, so %s cannot be injected; nothing was sent", tgt.Name, d.Fault)
			return
		}
	}
	tr, err := runner.Execute(ctx, r.Plan, tgt, watch)
	r.Trace = tr
	switch {
	case ctx.Err() != nil:
		r.Verdict, r.FailureClass, r.Message = assert.VerdictCancelled, assert.ClassCancelled, "the run was cancelled; results are incomplete"
		return
	case errors.Is(err, context.DeadlineExceeded):
		r.Verdict, r.FailureClass, r.Message = assert.VerdictError, assert.ClassTimeout, "the run exceeded its time limit"
		return
	case err != nil:
		r.Verdict, r.FailureClass, r.Message = assert.VerdictError, assert.ClassInfrastructure, err.Error()
		return
	}
	r.Assertions = assert.Evaluate(r.Plan, tr)
	j := assert.Judge(r.Plan, tr, r.Assertions)
	r.Verdict, r.FailureClass, r.Message, r.DeliveryErrors = j.Verdict, j.Class, j.Message, j.DeliveryErrors
	r.OutcomeDigest = digest(r)
}

// digest hashes the logical outcome: verdict, assertion values and, per group,
// the unordered set of attempt outcomes. Timing, namespaces and the winner of a
// race are left out, so equal digests mean logically equal runs.
func digest(r *Run) string {
	groups := map[int][]string{}
	for _, a := range r.Trace.Attempts {
		groups[a.Group] = append(groups[a.Group], fmt.Sprintf("%s/%d/%s/%d/%d/%s", a.EventID, a.Number, a.Outcome, a.Status, a.HiddenStatus, a.Signature))
	}
	for _, g := range groups {
		sort.Strings(g)
	}
	type check struct {
		Name, Payment string
		Actual        any
		Status        assert.Status
	}
	checks := make([]check, 0, len(r.Assertions))
	for _, a := range r.Assertions {
		checks = append(checks, check{string(a.Invariant), a.PaymentID, a.Actual, a.Status})
	}
	b, err := json.Marshal([]any{r.PlanHash, r.Verdict, r.FailureClass, groups, checks})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// shrink removes one delivery at a time and keeps a removal only when a rerun
// in a fresh namespace still violates the same invariant.
func shrink(ctx context.Context, r *Run, tgt *target.Target) *Minimized {
	ctx, cancel := context.WithTimeout(ctx, maxMinimizeTime)
	defer cancel()
	var goal assert.Result
	for _, a := range r.Assertions {
		if a.Status == assert.Fail {
			goal = a
			break
		}
	}
	best := r.Plan
	m := &Minimized{OriginalDeliveries: len(best.Deliveries())}
	stillFails := func(p *scenario.Plan) bool {
		m.Runs++
		trial := New(p, tgt, "")
		once(ctx, trial, tgt, nil)
		for _, a := range trial.Assertions {
			if a.Invariant == goal.Invariant && a.PaymentID == goal.PaymentID && a.Status == assert.Fail {
				return trial.Verdict == assert.VerdictFail
			}
		}
		return false
	}
	budget := func() bool { return ctx.Err() == nil && m.Runs < maxMinimizeRuns }
	for changed := true; changed; {
		changed = false
		for i := len(best.Deliveries()) - 1; i >= 0; i-- {
			if !budget() {
				return m.finish(best)
			}
			s := best.Without(map[int]bool{i: true})
			if s == nil {
				continue
			}
			s.Assert = []scenario.Assertion{{Invariant: goal.Invariant, PaymentID: goal.PaymentID}}
			p, err := s.Compile() // dependent steps, such as refunds, stay valid
			if err != nil || !stillFails(p) {
				continue
			}
			best, changed = p, true
		}
	}
	m.Complete = true
	return m.finish(best)
}

func (m *Minimized) finish(p *scenario.Plan) *Minimized {
	m.Plan, m.PlanHash, m.Deliveries = p, p.Hash(), len(p.Deliveries())
	return m
}
