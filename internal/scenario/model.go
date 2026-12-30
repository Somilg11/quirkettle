package scenario

import "quirkettle/internal/catalog"

// Expected is what a correct merchant ends up with. It is computed from the plan
// alone, never from merchant code, so it is an independent reference model.
type Expected struct {
	OrderStatus   string
	Payments      map[string]string
	Fulfillments  int64
	CapturedPaise int64
	RefundedPaise int64
	Currency      string
}

var statusRank = map[string]int{"created": 0, "failed": 1, "attempted": 1, "authorized": 2, "captured": 3, "paid": 3}

// StatusRank orders statuses so that a drop means a regression.
func StatusRank(s string) (int, bool) {
	r, ok := statusRank[s]
	return r, ok
}

// Expect folds the set of applied events. Order and duplicates are irrelevant by
// construction: that is the property under test.
func Expect(p *Plan) Expected {
	x := Expected{OrderStatus: "created", Payments: map[string]string{}, Currency: p.Fixture.Currency}
	refunds := map[string]int64{}
	for _, d := range p.Deliveries() {
		e := d.Event
		if _, ok := x.Payments[e.PaymentID]; !ok {
			x.Payments[e.PaymentID] = "created"
		}
		if !d.Applies {
			continue
		}
		status := "captured"
		switch e.Type {
		case catalog.PaymentFailed:
			status = "failed"
		case catalog.PaymentAuthorized:
			status = "authorized"
		}
		if statusRank[status] > statusRank[x.Payments[e.PaymentID]] {
			x.Payments[e.PaymentID] = status
		}
		if e.RefundID != "" {
			refunds[e.RefundID] = e.RefundAmountPaise
		}
	}
	for _, status := range x.Payments {
		if status == "captured" {
			x.CapturedPaise += p.Fixture.AmountPaise
			x.OrderStatus = "paid"
			x.Fulfillments = 1
		} else if status != "created" && x.OrderStatus == "created" {
			x.OrderStatus = "attempted"
		}
	}
	for _, amount := range refunds {
		x.RefundedPaise += amount
	}
	return x
}

// Value returns the expected value of an invariant.
func (x Expected) Value(n Invariant, paymentID string) (any, bool) {
	switch n {
	case OrderStatus:
		return x.OrderStatus, true
	case PaymentStatus:
		s, ok := x.Payments[paymentID]
		return s, ok
	case FulfillmentCount:
		return x.Fulfillments, true
	case CapturedAmount:
		return x.CapturedPaise, true
	case RefundedAmount:
		return x.RefundedPaise, true
	case Currency:
		return x.Currency, true
	default:
		return true, true
	}
}
