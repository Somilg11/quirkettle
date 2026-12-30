// Package catalog holds the finite set of webhook events Quirkettle can emit.
//
// Event names, the envelope and entity field names follow Razorpay's public
// webhook documentation (https://razorpay.com/docs/webhooks/payloads/). All
// values are synthetic; no payload here was captured from a real account.
package catalog

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// Version identifies the event catalog and is recorded with every run.
const Version = "razorpay-docs-2026-12/v1"

// Header names documented by Razorpay.
const (
	HeaderSignature = "X-Razorpay-Signature"
	HeaderEventID   = "X-Razorpay-Event-Id"
)

// BaseTime is the fixed origin for synthetic event timestamps, so that bodies
// are byte-identical between replays.
const BaseTime int64 = 1767225600 // 2026-01-01T00:00:00Z

// EventType is a webhook event name.
type EventType string

// Supported event names.
const (
	PaymentAuthorized  EventType = "payment.authorized"
	PaymentCaptured    EventType = "payment.captured"
	PaymentFailed      EventType = "payment.failed"
	OrderPaid          EventType = "order.paid"
	RefundCreated      EventType = "refund.created"
	RefundProcessed    EventType = "refund.processed"
	RefundSpeedChanged EventType = "refund.speed_changed"
	// Unknown is NOT a Razorpay event. It exists to check that a merchant
	// ignores event names it has never heard of.
	Unknown EventType = "quirkettle.unknown"
)

// Meta describes an event type.
type Meta struct {
	Type        EventType `json:"type"`
	Description string    `json:"description"`
	// Rank is the causal position in the lifecycle. It sets the default event
	// time, which is independent of delivery order.
	Rank int64 `json:"rank"`
	// Refund events carry a refund entity as well as a payment entity.
	Refund bool `json:"refund"`
	// Effect is true when the event should change merchant business state.
	Effect bool `json:"effect"`
	// Documented is false for the synthetic unknown event.
	Documented bool `json:"documented"`
}

var metas = []Meta{
	{PaymentFailed, "Payment attempt failed", 0, false, true, true},
	{PaymentAuthorized, "Payment authorized, not yet captured", 1, false, true, true},
	{PaymentCaptured, "Payment captured", 2, false, true, true},
	{OrderPaid, "Order fully paid", 3, false, true, true},
	{RefundCreated, "Refund created", 4, true, true, true},
	{RefundProcessed, "Refund processed", 5, true, true, true},
	{RefundSpeedChanged, "Refund speed changed; moves no money", 6, true, false, true},
	{Unknown, "Synthetic event name outside the Razorpay catalog", 7, false, false, false},
}

// All returns every event type in lifecycle order.
func All() []Meta { return append([]Meta(nil), metas...) }

// Lookup finds an event type.
func Lookup(t EventType) (Meta, bool) {
	for _, m := range metas {
		if m.Type == t {
			return m, true
		}
	}
	return Meta{}, false
}

// Event is one logical webhook event. Duplicate deliveries share an Event.
type Event struct {
	ID                string    `json:"id"`
	Type              EventType `json:"type"`
	OrderID           string    `json:"order_id"`
	PaymentID         string    `json:"payment_id"`
	RefundID          string    `json:"refund_id,omitempty"`
	AmountPaise       int64     `json:"amount_paise"`
	RefundAmountPaise int64     `json:"refund_amount_paise,omitempty"`
	Currency          string    `json:"currency"`
	OccurredAt        int64     `json:"occurred_at"`
}

type envelope struct {
	Entity    string         `json:"entity"`
	AccountID string         `json:"account_id"`
	Event     EventType      `json:"event"`
	Contains  []string       `json:"contains"`
	Payload   map[string]any `json:"payload"`
	CreatedAt int64          `json:"created_at"`
}

type entity struct {
	Entity any `json:"entity"`
}

type paymentEntity struct {
	ID               string            `json:"id"`
	Entity           string            `json:"entity"`
	Amount           int64             `json:"amount"`
	Currency         string            `json:"currency"`
	Status           string            `json:"status"`
	OrderID          string            `json:"order_id"`
	International    bool              `json:"international"`
	Method           string            `json:"method"`
	AmountRefunded   int64             `json:"amount_refunded"`
	RefundStatus     *string           `json:"refund_status"`
	Captured         bool              `json:"captured"`
	Notes            map[string]string `json:"notes"`
	ErrorCode        *string           `json:"error_code"`
	ErrorDescription *string           `json:"error_description"`
	ErrorReason      *string           `json:"error_reason"`
	CreatedAt        int64             `json:"created_at"`
}

type orderEntity struct {
	ID         string            `json:"id"`
	Entity     string            `json:"entity"`
	Amount     int64             `json:"amount"`
	AmountPaid int64             `json:"amount_paid"`
	AmountDue  int64             `json:"amount_due"`
	Currency   string            `json:"currency"`
	Status     string            `json:"status"`
	Attempts   int               `json:"attempts"`
	Notes      map[string]string `json:"notes"`
	CreatedAt  int64             `json:"created_at"`
}

type refundEntity struct {
	ID             string            `json:"id"`
	Entity         string            `json:"entity"`
	Amount         int64             `json:"amount"`
	Currency       string            `json:"currency"`
	PaymentID      string            `json:"payment_id"`
	Notes          map[string]string `json:"notes"`
	Status         string            `json:"status"`
	SpeedProcessed string            `json:"speed_processed"`
	SpeedRequested string            `json:"speed_requested"`
	CreatedAt      int64             `json:"created_at"`
}

// Body renders the exact bytes to deliver. The same Event always renders to the
// same bytes: map keys are sorted by encoding/json and time comes from the event.
func (e Event) Body() ([]byte, error) {
	meta, ok := Lookup(e.Type)
	if !ok {
		return nil, fmt.Errorf("event %q is not in catalog %s", e.Type, Version)
	}
	notes := map[string]string{"generator": "quirkettle-synthetic"}
	p := paymentEntity{
		ID: e.PaymentID, Entity: "payment", Amount: e.AmountPaise, Currency: e.Currency,
		OrderID: e.OrderID, Method: "netbanking", Notes: notes, CreatedAt: BaseTime,
	}
	env := envelope{
		Entity: "event", AccountID: "acc_quirkettle_synthetic", Event: e.Type,
		Contains: []string{"payment"}, CreatedAt: e.OccurredAt,
	}
	switch {
	case e.Type == PaymentAuthorized:
		p.Status = "authorized"
	case e.Type == PaymentFailed:
		p.Status = "failed"
		p.ErrorCode, p.ErrorDescription, p.ErrorReason = ptr("BAD_REQUEST_ERROR"), ptr("Payment failed"), ptr("payment_failed")
	default:
		p.Status, p.Captured = "captured", true
	}
	env.Payload = map[string]any{}
	if e.Type == OrderPaid {
		env.Contains = []string{"payment", "order"}
		env.Payload["order"] = entity{orderEntity{
			ID: e.OrderID, Entity: "order", Amount: e.AmountPaise, AmountPaid: e.AmountPaise,
			Currency: e.Currency, Status: "paid", Attempts: 1, Notes: notes, CreatedAt: BaseTime,
		}}
	}
	if meta.Refund {
		env.Contains = []string{"refund", "payment"}
		p.AmountRefunded, p.RefundStatus = e.RefundAmountPaise, ptr("partial")
		if e.RefundAmountPaise == e.AmountPaise {
			p.RefundStatus = ptr("full")
		}
		env.Payload["refund"] = entity{refundEntity{
			ID: e.RefundID, Entity: "refund", Amount: e.RefundAmountPaise, Currency: e.Currency,
			PaymentID: e.PaymentID, Notes: notes, Status: "processed",
			SpeedProcessed: "normal", SpeedRequested: "normal", CreatedAt: e.OccurredAt,
		}}
	}
	env.Payload["payment"] = entity{p}
	return json.Marshal(env)
}

func ptr(s string) *string { return &s }

// Sign returns the hex HMAC-SHA256 of the raw body.
func Sign(body, secret []byte) string {
	m := hmac.New(sha256.New, secret)
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

// Verify checks a signature over the raw body in constant time.
func Verify(body []byte, signature string, secret []byte) bool {
	got, err := hex.DecodeString(signature)
	if err != nil || len(secret) == 0 {
		return false
	}
	m := hmac.New(sha256.New, secret)
	m.Write(body)
	return hmac.Equal(got, m.Sum(nil))
}
