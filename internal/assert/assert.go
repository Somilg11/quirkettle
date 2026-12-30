// Package assert is the correctness oracle. It compares observed state with the
// reference model and never infers success from an HTTP status alone.
package assert

import (
	"fmt"
	"maps"
	"reflect"
	"slices"

	"quirkettle/internal/observe"
	"quirkettle/internal/runner"
	"quirkettle/internal/scenario"
)

// Status is the result of one assertion.
type Status string

// Assertion statuses. Unknown is never counted as a pass.
const (
	Pass    Status = "pass"
	Fail    Status = "fail"
	Unknown Status = "unknown"
)

// Result is one evaluated assertion.
type Result struct {
	Invariant scenario.Invariant `json:"invariant"`
	PaymentID string             `json:"payment_id,omitempty"`
	Expected  any                `json:"expected"`
	Actual    any                `json:"actual"`
	Status    Status             `json:"status"`
	Detail    string             `json:"detail"`
	// Evidence lists trace sequence numbers that support the result.
	Evidence []int `json:"evidence"`
}

// Verdict is the outcome of a run.
type Verdict string

// Verdicts. Only VerdictPass means every assertion was checked and held.
const (
	VerdictPass      Verdict = "pass"
	VerdictFail      Verdict = "fail"
	VerdictUnknown   Verdict = "unknown"
	VerdictError     Verdict = "error"
	VerdictCancelled Verdict = "cancelled"
)

// Class explains a verdict other than pass.
type Class string

// Failure classes.
const (
	ClassNone           Class = ""
	ClassInvariant      Class = "invariant_failure"
	ClassDelivery       Class = "delivery_error"
	ClassTimeout        Class = "timeout"
	ClassUnsupported    Class = "unsupported_assertion"
	ClassInfrastructure Class = "infrastructure_error"
	ClassCancelled      Class = "cancelled"
)

// Evaluate checks every assertion in the plan against the trace.
func Evaluate(plan *scenario.Plan, tr *runner.Trace) []Result {
	out := make([]Result, 0, len(plan.Assertions))
	for _, a := range plan.Assertions {
		r := Result{Invariant: a.Invariant, PaymentID: a.PaymentID, Expected: a.Expected, Evidence: []int{}}
		var ok bool
		switch a.Invariant {
		case scenario.NoStateRegression:
			ok = regression(&r, plan, tr)
		case scenario.RejectedNoMutation:
			ok = rejected(&r, plan, tr)
		case scenario.NoFalseAck:
			ok = falseAck(&r, tr)
		default:
			ok = final(&r, plan, tr)
		}
		switch {
		case !ok:
			r.Status = Unknown
		case r.Actual == r.Expected:
			r.Status = Pass
		default:
			r.Status = Fail
		}
		out = append(out, r)
	}
	return out
}

func final(r *Result, plan *scenario.Plan, tr *runner.Trace) bool {
	if len(tr.Snapshots) == 0 {
		r.Detail = "no state was observed"
		return false
	}
	last := tr.Snapshots[len(tr.Snapshots)-1]
	r.Evidence = append(r.Evidence, last.Seq)
	if last.State == nil {
		r.Detail = "final state is unreadable: " + last.Error
		return false
	}
	actual, detail, ok := read(last.State, plan.Fixture.OrderID, r.Invariant, r.PaymentID)
	r.Actual, r.Detail = actual, detail
	return ok
}

func read(s *observe.State, orderID string, inv scenario.Invariant, paymentID string) (any, string, bool) {
	missing := func(what string) (any, string, bool) {
		return nil, "the target does not report " + what, false
	}
	switch inv {
	case scenario.OrderStatus, scenario.Currency:
		for _, o := range s.Orders {
			if o.ID == orderID {
				v := o.Status
				if inv == scenario.Currency {
					v = o.Currency
				}
				if v == "" {
					return missing("this order field")
				}
				return v, "read from the order record", true
			}
		}
		return missing("order " + orderID)
	case scenario.FulfillmentCount:
		if s.Fulfillments == nil {
			return missing("fulfillments")
		}
		n := int64(0)
		by := ""
		for _, f := range s.Fulfillments {
			if f.OrderID == orderID {
				n++
				by += ", " + f.TriggerEventID
			}
		}
		if n == 0 {
			return n, "no fulfillment recorded", true
		}
		return n, "triggered by " + by[2:], true
	}
	if s.Payments == nil {
		return missing("payments")
	}
	var captured, refunded int64
	for _, p := range s.Payments {
		if inv == scenario.PaymentStatus {
			if p.ID == paymentID && p.OrderID == orderID {
				return p.Status, "read from the payment record", true
			}
			continue
		}
		if p.OrderID != orderID {
			continue
		}
		if inv != scenario.RefundedAmount {
			if p.CapturedPaise == nil {
				return missing("captured_paise")
			}
			captured += *p.CapturedPaise
		}
		if inv != scenario.CapturedAmount {
			if p.RefundedPaise == nil {
				return missing("refunded_paise")
			}
			refunded += *p.RefundedPaise
		}
	}
	switch inv {
	case scenario.PaymentStatus:
		return "created", "no payment record exists", true
	case scenario.CapturedAmount:
		return captured, "sum of captured_paise on the order", true
	case scenario.RefundedAmount:
		return refunded, "sum of refunded_paise on the order", true
	case scenario.RefundWithinCapture:
		return refunded <= captured, fmt.Sprintf("refunded %d of %d captured", refunded, captured), true
	}
	return nil, "unsupported invariant", false
}

func regression(r *Result, plan *scenario.Plan, tr *runner.Trace) bool {
	type seen struct {
		status string
		rank   int
		seq    int
	}
	high := map[string]seen{}
	complete := len(tr.Snapshots) > 0
	for _, s := range tr.Snapshots {
		if s.State == nil || s.State.Orders == nil || s.State.Payments == nil {
			complete = false
			continue
		}
		now := map[string]string{}
		for _, o := range s.State.Orders {
			if o.ID == plan.Fixture.OrderID {
				now["order "+o.ID] = o.Status
			}
		}
		for _, p := range s.State.Payments {
			if p.OrderID == plan.Fixture.OrderID {
				now["payment "+p.ID] = p.Status
			}
		}
		for id := range high {
			if _, ok := now[id]; !ok {
				now[id] = "created" // the record disappeared
			}
		}
		for _, id := range slices.Sorted(maps.Keys(now)) {
			rank, ok := scenario.StatusRank(now[id])
			if !ok {
				r.Detail = fmt.Sprintf("%s has unrecognised status %q", id, now[id])
				return false
			}
			if h, ok := high[id]; ok && rank < h.rank {
				r.Actual = false
				r.Detail = fmt.Sprintf("%s went from %s back to %s", id, h.status, now[id])
				r.Evidence = append(r.Evidence, h.seq, s.Seq)
				return true
			}
			high[id] = seen{now[id], rank, s.Seq}
		}
	}
	if !complete {
		r.Detail = "some snapshots were unreadable or incomplete"
		return false
	}
	r.Actual, r.Detail = true, fmt.Sprintf("held across %d snapshots", len(tr.Snapshots))
	return true
}

func rejected(r *Result, plan *scenario.Plan, tr *runner.Trace) bool {
	checked := 0
	for _, g := range plan.Groups {
		if !g.Deliveries[0].Fault.Unauthentic() {
			continue
		}
		var before, after *runner.Snapshot
		for i := range tr.Snapshots {
			s := &tr.Snapshots[i]
			if s.Group < g.Index {
				before = s
			} else if s.Group == g.Index {
				after = s
			}
		}
		if before == nil || after == nil || before.State == nil || after.State == nil {
			r.Detail = "state around the unauthentic delivery is unreadable"
			return false
		}
		// Attempts after the faulty ones carry a valid signature and may act.
		legit := false
		for _, a := range tr.Attempts {
			if a.Group != g.Index {
				continue
			}
			if !a.Fault.Unauthentic() {
				legit = true
				continue
			}
			if a.Outcome != runner.OutcomeResponse {
				r.Detail = "an unauthentic delivery got no response"
				return false
			}
			checked++
			if a.Acked() {
				r.Actual = false
				r.Detail = fmt.Sprintf("%s with a %s signature was acknowledged with %d", a.EventID, a.Signature, a.Status)
				r.Evidence = append(r.Evidence, a.Seq, after.Seq)
				return true
			}
			r.Evidence = append(r.Evidence, a.Seq)
		}
		if legit {
			continue
		}
		if !reflect.DeepEqual(before.State, after.State) {
			r.Actual, r.Detail = false, "state changed after an unauthentic delivery"
			r.Evidence = append(r.Evidence, before.Seq, after.Seq)
			return true
		}
	}
	if checked == 0 {
		r.Detail = "no unauthentic delivery was observed"
		return false
	}
	r.Actual, r.Detail = true, fmt.Sprintf("%d unauthentic deliveries refused; state unchanged", checked)
	return true
}

func falseAck(r *Result, tr *runner.Trace) bool {
	checked := 0
	for _, a := range tr.Attempts {
		if a.Fault != scenario.FaultStorageUnavailable {
			continue
		}
		r.Evidence = append(r.Evidence, a.Seq)
		if a.Outcome != runner.OutcomeResponse {
			r.Detail = "a delivery with failing storage got no response"
			return false
		}
		checked++
		if a.Acked() {
			r.Actual = false
			r.Detail = fmt.Sprintf("%s was acknowledged with %d although its write failed", a.EventID, a.Status)
			return true
		}
	}
	if checked == 0 {
		r.Detail = "no delivery with failing storage was observed"
		return false
	}
	r.Actual, r.Detail = true, fmt.Sprintf("%d failed writes were reported as errors", checked)
	return true
}

// Judgement is the overall reading of a finished run.
type Judgement struct {
	Verdict        Verdict
	Class          Class
	Message        string
	DeliveryErrors []string
}

// Judge combines assertion results with delivery problems.
func Judge(plan *scenario.Plan, tr *runner.Trace, results []Result) Judgement {
	j := Judgement{DeliveryErrors: []string{}}
	last := map[int]runner.Attempt{}
	for _, a := range tr.Attempts {
		if p, ok := last[a.Delivery]; !ok || a.Number > p.Number {
			last[a.Delivery] = a
		}
	}
	timeouts, needed, acked := 0, 0, 0
	for _, a := range tr.Attempts {
		// Without the fault the scenario did not test what it claims to test.
		if a.Fault == scenario.FaultTimeoutAfterCommit && a.Outcome == runner.OutcomeResponse {
			j.DeliveryErrors = append(j.DeliveryErrors, fmt.Sprintf("%s attempt %d was answered with %d, so the injected timeout did not happen", a.EventID, a.Number, a.Status))
		}
	}
	for _, d := range plan.Deliveries() {
		a, ok := last[d.Index]
		if d.Applies {
			needed++
			if ok && (a.Acked() || a.HiddenStatus/100 == 2) {
				acked++
			}
		}
		if d.FaultAttempts == d.Retries+1 && !d.Fault.Unauthentic() && (!ok || a.Fault != "") {
			continue // the scenario ends on an injected fault by design
		}
		problem := ""
		switch {
		case !ok:
			problem = "was never attempted"
		case a.Outcome == runner.OutcomeTimeout:
			problem = "timed out"
			timeouts++
		case a.Outcome != runner.OutcomeResponse:
			problem = "could not be delivered: " + a.Error
		case d.Applies && !a.Acked():
			problem = fmt.Sprintf("was refused with %d", a.Status)
		case !d.Applies && a.Status >= 500:
			problem = fmt.Sprintf("caused a server error %d", a.Status)
		}
		if problem != "" {
			j.DeliveryErrors = append(j.DeliveryErrors, d.Event.ID+" "+problem)
		}
	}
	var failed, unknown int
	for _, r := range results {
		switch r.Status {
		case Fail:
			failed++
		case Pass:
		default:
			unknown++
		}
	}
	delivery := func() {
		j.Verdict, j.Class = VerdictError, ClassDelivery
		if timeouts == len(j.DeliveryErrors) {
			j.Class = ClassTimeout
		}
		j.Message = fmt.Sprintf("%d deliveries did not complete as the scenario requires", len(j.DeliveryErrors))
	}
	switch {
	case failed > 0 && needed > 0 && acked == 0 && len(j.DeliveryErrors) > 0:
		// Nothing got through, for example because the signing secret is wrong.
		// That is a delivery problem, not evidence about business logic.
		delivery()
	case failed > 0:
		j.Verdict, j.Class = VerdictFail, ClassInvariant
		j.Message = fmt.Sprintf("%d of %d invariants violated", failed, len(results))
	case len(j.DeliveryErrors) > 0:
		delivery()
	case unknown > 0 || len(results) == 0:
		j.Verdict, j.Class = VerdictUnknown, ClassUnsupported
		j.Message = fmt.Sprintf("%d of %d invariants could not be observed", unknown, len(results))
	default:
		j.Verdict, j.Message = VerdictPass, fmt.Sprintf("%d invariants held", len(results))
	}
	return j
}
