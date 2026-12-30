// Package observe defines the read-only state contract a merchant test adapter
// must expose, and reads it.
package observe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// MaxStateBytes bounds a state response.
const MaxStateBytes = 256 << 10

// State is a snapshot of one run namespace. A nil slice or pointer means the
// target did not report that field; it is never treated as zero.
type State struct {
	Namespace    string        `json:"namespace"`
	Orders       []Order       `json:"orders"`
	Payments     []Payment     `json:"payments"`
	Fulfillments []Fulfillment `json:"fulfillments"`
}

// Order is a merchant order.
type Order struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	AmountPaise int64  `json:"amount_paise"`
	Currency    string `json:"currency"`
}

// Payment is a merchant payment record with its money accounting.
type Payment struct {
	ID            string `json:"id"`
	OrderID       string `json:"order_id"`
	Status        string `json:"status"`
	CapturedPaise *int64 `json:"captured_paise"`
	RefundedPaise *int64 `json:"refunded_paise"`
}

// Fulfillment is one observable fulfillment effect, such as a shipment.
type Fulfillment struct {
	OrderID        string `json:"order_id"`
	TriggerEventID string `json:"trigger_event_id"`
}

// Read fetches and checks a snapshot.
func Read(ctx context.Context, client *http.Client, url, namespace string) (*State, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("state adapter unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("state adapter answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxStateBytes+1))
	if err != nil {
		return nil, fmt.Errorf("state adapter response: %w", err)
	}
	if len(body) > MaxStateBytes {
		return nil, fmt.Errorf("state adapter response exceeds %d bytes", MaxStateBytes)
	}
	var s State
	if err := json.Unmarshal(body, &s); err != nil {
		return nil, fmt.Errorf("state adapter returned malformed JSON: %w", err)
	}
	if s.Namespace != namespace {
		return nil, fmt.Errorf("state adapter returned another namespace")
	}
	return &s, nil
}
