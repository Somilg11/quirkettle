// Package scenario parses the strict scenario format and compiles it, with a
// seed, into a bounded and fully resolved plan. Scenarios are data, not code.
package scenario

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"

	"quirkettle/internal/catalog"
)

// FormatVersion is the only scenario format version understood today.
const FormatVersion = 1

// Resource limits. They are enforced at compile time, before any request.
const (
	MaxSourceBytes  = 64 << 10
	MaxDeliveries   = 32
	MaxConcurrency  = 8
	MaxAssertions   = 16
	MaxRetries      = 3
	MaxDelayMS      = 2000
	MaxBackoffMS    = 2000
	MinTimeoutMS    = 50
	MaxTimeoutMS    = 5000
	DefaultTimeout  = 1000
	MaxRuntimeMS    = 30_000
	MaxPayloadBytes = 256 << 10
	MaxAmountPaise  = 100_000_000
	MaxNameLen      = 80
	MaxDescription  = 600
)

// Source records who authored a scenario.
type Source string

// Scenario sources. Offline marks the deterministic keyword composer, which is
// kept distinct from real model output.
const (
	SourceCurated Source = "curated"
	SourceUser    Source = "user"
	SourceAI      Source = "ai"
	SourceOffline Source = "offline"
)

// Fault is an injected failure on the first attempts of a delivery.
type Fault string

// Fault kinds.
const (
	FaultNone Fault = ""
	// FaultTamperedBody changes the body after signing it.
	FaultTamperedBody Fault = "tampered_body"
	// FaultMissingSignature omits the signature header.
	FaultMissingSignature Fault = "missing_signature"
	// FaultConnectionDrop fails before any byte reaches the target.
	FaultConnectionDrop Fault = "connection_drop"
	// FaultResponseLost lets the target answer but hides the answer from the
	// simulated gateway. It works with any target.
	FaultResponseLost Fault = "response_lost"
	// FaultTimeoutAfterCommit asks a target with fault hooks to commit and then
	// stall, so the client genuinely times out.
	FaultTimeoutAfterCommit Fault = "timeout_after_commit"
	// FaultStorageUnavailable asks a target with fault hooks to fail its write.
	FaultStorageUnavailable Fault = "storage_unavailable"
)

// Faults lists the injectable faults.
func Faults() []Fault {
	return []Fault{FaultTamperedBody, FaultMissingSignature, FaultConnectionDrop,
		FaultResponseLost, FaultTimeoutAfterCommit, FaultStorageUnavailable}
}

// NeedsHook reports whether the target itself must cooperate.
func (f Fault) NeedsHook() bool {
	return f == FaultTimeoutAfterCommit || f == FaultStorageUnavailable
}

// Unauthentic reports whether the delivery must be rejected.
func (f Fault) Unauthentic() bool {
	return f == FaultTamperedBody || f == FaultMissingSignature
}

// Invariant names a check the oracle can perform.
type Invariant string

// Supported invariants.
const (
	OrderStatus         Invariant = "order_status"
	PaymentStatus       Invariant = "payment_status"
	FulfillmentCount    Invariant = "fulfillment_count"
	CapturedAmount      Invariant = "captured_amount_paise"
	RefundedAmount      Invariant = "refunded_amount_paise"
	Currency            Invariant = "currency"
	RefundWithinCapture Invariant = "refund_within_captured"
	NoStateRegression   Invariant = "no_state_regression"
	RejectedNoMutation  Invariant = "rejected_without_mutation"
	NoFalseAck          Invariant = "no_false_acknowledgment"
)

// InvariantInfo documents an invariant.
type InvariantInfo struct {
	Name        Invariant `json:"name"`
	Kind        string    `json:"kind"` // string, integer or boolean
	Description string    `json:"description"`
}

// Invariants lists every supported invariant.
func Invariants() []InvariantInfo {
	return []InvariantInfo{
		{OrderStatus, "string", "Final order status: created, attempted or paid"},
		{PaymentStatus, "string", "Final payment status for payment_id"},
		{FulfillmentCount, "integer", "Fulfillment effects recorded for the order"},
		{CapturedAmount, "integer", "Captured total for the order, in paise"},
		{RefundedAmount, "integer", "Refunded total accounted for by the merchant, in paise"},
		{Currency, "string", "Currency recorded on the order"},
		{RefundWithinCapture, "boolean", "Refunded total never exceeds captured total"},
		{NoStateRegression, "boolean", "Order and payment status never move backwards"},
		{RejectedNoMutation, "boolean", "Unauthentic deliveries are refused and change nothing"},
		{NoFalseAck, "boolean", "A failed write is never acknowledged with 2xx"},
	}
}

func invariantKind(n Invariant) string {
	for _, i := range Invariants() {
		if i.Name == n {
			return i.Kind
		}
	}
	return ""
}

// Fixture is the synthetic order and payment used by a scenario.
type Fixture struct {
	OrderID     string `yaml:"order_id" json:"order_id"`
	PaymentID   string `yaml:"payment_id" json:"payment_id"`
	AmountPaise int64  `yaml:"amount_paise" json:"amount_paise"`
	Currency    string `yaml:"currency" json:"currency"`
}

// Step is one delivery, or a group (parallel or shuffle) of deliveries.
type Step struct {
	Event             catalog.EventType `yaml:"event,omitempty" json:"event,omitempty"`
	ID                string            `yaml:"id,omitempty" json:"id,omitempty"`
	PaymentID         string            `yaml:"payment_id,omitempty" json:"payment_id,omitempty"`
	RefundID          string            `yaml:"refund_id,omitempty" json:"refund_id,omitempty"`
	RefundAmountPaise int64             `yaml:"refund_amount_paise,omitempty" json:"refund_amount_paise,omitempty"`
	OccurredOffsetS   *int64            `yaml:"occurred_offset_s,omitempty" json:"occurred_offset_s,omitempty"`
	DelayMS           int               `yaml:"delay_ms,omitempty" json:"delay_ms,omitempty"`
	JitterMS          int               `yaml:"jitter_ms,omitempty" json:"jitter_ms,omitempty"`
	Fault             Fault             `yaml:"fault,omitempty" json:"fault,omitempty"`
	FaultAttempts     int               `yaml:"fault_attempts,omitempty" json:"fault_attempts,omitempty"`
	Retries           int               `yaml:"retries,omitempty" json:"retries,omitempty"`
	RetryBackoffMS    int               `yaml:"retry_backoff_ms,omitempty" json:"retry_backoff_ms,omitempty"`
	Parallel          []Step            `yaml:"parallel,omitempty" json:"parallel,omitempty"`
	Shuffle           []Step            `yaml:"shuffle,omitempty" json:"shuffle,omitempty"`
}

// Assertion asks the oracle to check one invariant. Expected may be omitted, in
// which case the reference model supplies it.
type Assertion struct {
	Invariant Invariant `yaml:"invariant" json:"invariant"`
	PaymentID string    `yaml:"payment_id,omitempty" json:"payment_id,omitempty"`
	Expected  any       `yaml:"expected,omitempty" json:"expected,omitempty"`
}

// Scenario is the authored form.
type Scenario struct {
	Version     int         `yaml:"version" json:"version"`
	Name        string      `yaml:"name" json:"name"`
	Description string      `yaml:"description,omitempty" json:"description,omitempty"`
	Source      Source      `yaml:"source,omitempty" json:"source,omitempty"`
	Seed        int64       `yaml:"seed" json:"seed"`
	TimeoutMS   int         `yaml:"timeout_ms,omitempty" json:"timeout_ms,omitempty"`
	Fixture     Fixture     `yaml:"fixture" json:"fixture"`
	Steps       []Step      `yaml:"steps" json:"steps"`
	Assert      []Assertion `yaml:"assert" json:"assert"`
}

// Error reports every problem found in a scenario.
type Error struct{ Problems []string }

func (e *Error) Error() string {
	if len(e.Problems) == 1 {
		return "invalid scenario: " + e.Problems[0]
	}
	return fmt.Sprintf("invalid scenario: %s (and %d more)", e.Problems[0], len(e.Problems)-1)
}

func invalid(format string, a ...any) *Error {
	return &Error{Problems: []string{fmt.Sprintf(format, a...)}}
}

// Parse decodes YAML or JSON. Unknown fields, duplicate keys, extra documents
// and oversized input are errors. JSON goes through the same strict decoder.
func Parse(src []byte) (*Scenario, error) {
	if len(src) > MaxSourceBytes {
		return nil, invalid("source is %d bytes; limit is %d", len(src), MaxSourceBytes)
	}
	dec := yaml.NewDecoder(bytes.NewReader(src))
	dec.KnownFields(true)
	var s Scenario
	if err := dec.Decode(&s); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, invalid("source is empty")
		}
		return nil, invalid("%v", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, invalid("exactly one document is allowed")
	}
	return &s, nil
}

// YAML renders the scenario in its authored format.
func (s *Scenario) YAML() ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(s); err != nil {
		return nil, err
	}
	err := enc.Close()
	return b.Bytes(), err
}
