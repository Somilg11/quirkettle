package assert

import (
	"testing"

	"quirkettle/internal/observe"
	"quirkettle/internal/runner"
	"quirkettle/internal/scenario"
)

func plan(t *testing.T, step scenario.Step, invs ...scenario.Invariant) *scenario.Plan {
	t.Helper()
	s := &scenario.Scenario{Version: 1, Name: "t", Fixture: scenario.Fixture{OrderID: "order_demo_1", PaymentID: "pay_demo_1", AmountPaise: 1000, Currency: "INR"},
		Steps: []scenario.Step{step}}
	for _, i := range invs {
		s.Assert = append(s.Assert, scenario.Assertion{Invariant: i})
	}
	p, err := s.Compile()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func n(v int64) *int64 { return &v }

func good() *observe.State {
	return &observe.State{Orders: []observe.Order{{ID: "order_demo_1", Status: "paid", AmountPaise: 1000, Currency: "INR"}},
		Payments:     []observe.Payment{{ID: "pay_demo_1", OrderID: "order_demo_1", Status: "captured", CapturedPaise: n(1000), RefundedPaise: n(0)}},
		Fulfillments: []observe.Fulfillment{{OrderID: "order_demo_1"}}}
}

func trace(status int, states ...*observe.State) *runner.Trace {
	tr := &runner.Trace{Attempts: []runner.Attempt{{Number: 1, EventID: "event_c", Outcome: runner.OutcomeResponse, Status: status}}}
	for i, s := range states {
		snap := runner.Snapshot{Seq: i, Group: i - 1, State: s}
		if s == nil {
			snap.Error = "unreadable"
		}
		tr.Snapshots = append(tr.Snapshots, snap)
	}
	return tr
}

var capture = scenario.Step{Event: "payment.captured", ID: "event_c"}

func TestVerdicts(t *testing.T) {
	core := []scenario.Invariant{scenario.OrderStatus, scenario.FulfillmentCount, scenario.CapturedAmount, scenario.NoStateRegression}
	twice := good()
	twice.Fulfillments = append(twice.Fulfillments, twice.Fulfillments[0])
	noShip := good()
	noShip.Fulfillments = nil
	noMoney := good()
	noMoney.Payments[0].CapturedPaise = nil
	otherOrder := good()
	otherOrder.Orders[0].ID = "order_demo_2"
	odd := good()
	odd.Orders[0].Status = "shipped-ish"
	empty := &observe.State{Orders: []observe.Order{{ID: "order_demo_1", Status: "created"}}, Payments: []observe.Payment{}, Fulfillments: []observe.Fulfillment{}}
	cases := []struct {
		name  string
		tr    *runner.Trace
		want  Verdict
		class Class
	}{
		{"correct", trace(200, good()), VerdictPass, ClassNone},
		{"200 but shipped twice", trace(200, twice), VerdictFail, ClassInvariant},
		{"200 but nothing happened", trace(200, empty), VerdictFail, ClassInvariant},
		{"unreadable state", trace(200, nil), VerdictUnknown, ClassUnsupported},
		{"no snapshots", trace(200), VerdictUnknown, ClassUnsupported},
		{"fulfillments not reported", trace(200, noShip), VerdictUnknown, ClassUnsupported},
		{"money not reported", trace(200, noMoney), VerdictUnknown, ClassUnsupported},
		{"order missing", trace(200, otherOrder), VerdictUnknown, ClassUnsupported},
		{"correct state, never acknowledged", trace(500, good()), VerdictError, ClassDelivery},
		{"nothing got through", trace(401, empty), VerdictError, ClassDelivery},
		{"one snapshot unreadable", trace(200, nil, good()), VerdictUnknown, ClassUnsupported},
	}
	for _, c := range cases {
		p := plan(t, capture, core...)
		if j := Judge(p, c.tr, Evaluate(p, c.tr)); j.Verdict != c.want || j.Class != c.class {
			t.Errorf("%s: %s/%s (%s)", c.name, j.Verdict, j.Class, j.Message)
		}
	}
	slow := capture
	slow.Fault = scenario.FaultTimeoutAfterCommit
	notSlow := trace(200, good())
	notSlow.Attempts[0].Fault = slow.Fault
	p := plan(t, slow, core...)
	if j := Judge(p, notSlow, Evaluate(p, notSlow)); j.Verdict != VerdictError || j.Class != ClassDelivery {
		t.Errorf("a timeout that never happened was judged %s/%s", j.Verdict, j.Class)
	}
	p = plan(t, capture, scenario.NoStateRegression)
	if r := Evaluate(p, trace(200, odd))[0]; r.Status != Unknown {
		t.Errorf("unrecognised status judged %s", r.Status)
	}
}

func TestRegressionIsSeenEvenIfStateRecovers(t *testing.T) {
	back := good()
	back.Orders[0].Status = "attempted"
	gone := good()
	gone.Payments = []observe.Payment{}
	p := plan(t, capture, scenario.NoStateRegression)
	for name, mid := range map[string]*observe.State{"moved back": back, "record vanished": gone} {
		if r := Evaluate(p, trace(200, good(), mid, good()))[0]; r.Status != Fail || len(r.Evidence) != 2 {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestRejectionNeedsNoMutation(t *testing.T) {
	forged := capture
	forged.Fault = scenario.FaultTamperedBody
	p := plan(t, forged, scenario.RejectedNoMutation)
	before := good()
	check := func(status int, after *observe.State) Status {
		tr := trace(status, before, after)
		tr.Attempts[0].Fault = scenario.FaultTamperedBody
		return Evaluate(p, tr)[0].Status
	}
	changed := good()
	changed.Payments[0].RefundedPaise = n(1)
	if check(401, good()) != Pass || check(401, changed) != Fail || check(200, good()) != Fail || check(401, nil) != Unknown {
		t.Error("rejection is judged wrongly")
	}
}
