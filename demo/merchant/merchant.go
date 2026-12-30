// Package merchant is a test-only merchant backend with persisted state. It runs
// in three labelled modes: fixed, buggy and racy. Outcomes come from real
// request handling against SQLite; nothing here knows about scenarios.
package merchant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite" // SQLite driver

	"quirkettle/internal/catalog"
	"quirkettle/internal/observe"
)

// HeaderFault carries a fault-injection request. Only this fixture honours it.
const HeaderFault = "X-Quirkettle-Fault"

const (
	maxBody       = 64 << 10
	stallLimit    = 6 * time.Second
	racyWindow    = 25 * time.Millisecond
	keepNamespace = 1000
)

const schema = `
CREATE TABLE IF NOT EXISTS namespaces (ns TEXT PRIMARY KEY, seq INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS orders (ns TEXT, id TEXT, status TEXT NOT NULL, amount INTEGER NOT NULL, currency TEXT NOT NULL, PRIMARY KEY (ns, id));
CREATE TABLE IF NOT EXISTS payments (ns TEXT, id TEXT, order_id TEXT NOT NULL, status TEXT NOT NULL,
  captured INTEGER NOT NULL DEFAULT 0, refunded INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (ns, id));
CREATE TABLE IF NOT EXISTS events (ns TEXT, id TEXT, strict INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS refunds (ns TEXT, id TEXT, payment_id TEXT, amount INTEGER NOT NULL, strict INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS fulfillments (ns TEXT, order_id TEXT, event_id TEXT, strict INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS events_ns ON events (ns, id);
CREATE INDEX IF NOT EXISTS refunds_ns ON refunds (ns, id);
CREATE INDEX IF NOT EXISTS fulfillments_ns ON fulfillments (ns, order_id);
-- The corrected merchant also has the database enforce its invariants.
CREATE UNIQUE INDEX IF NOT EXISTS events_once ON events (ns, id) WHERE strict = 1;
CREATE UNIQUE INDEX IF NOT EXISTS refunds_once ON refunds (ns, id) WHERE strict = 1;
CREATE UNIQUE INDEX IF NOT EXISTS fulfillments_once ON fulfillments (ns, order_id) WHERE strict = 1;
`

// Merchant serves every mode from one database.
type Merchant struct {
	db     *sql.DB
	secret []byte
	log    *slog.Logger
}

// Open opens or creates the merchant database.
func Open(path string, secret []byte, log *slog.Logger) (*Merchant, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_txlock=immediate&_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("merchant schema: %w", err)
	}
	return &Merchant{db: db, secret: secret, log: log}, nil
}

// Close releases the database.
func (m *Merchant) Close() error { return m.db.Close() }

type mode string

const (
	fixed mode = "fixed"
	buggy mode = "buggy"
	racy  mode = "racy"
)

var nsRE = regexp.MustCompile(`^ns_[a-f0-9]{32}$`)

// Handler routes /{mode}/ns/{ns}/...
func (m *Merchant) Handler() http.Handler {
	mux := http.NewServeMux()
	wrap := func(h func(http.ResponseWriter, *http.Request, mode, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			md, ns := mode(r.PathValue("mode")), r.PathValue("ns")
			if (md != fixed && md != buggy && md != racy) || !nsRE.MatchString(ns) {
				reply(w, http.StatusNotFound, "not_found")
				return
			}
			h(w, r, md, ns)
		}
	}
	mux.HandleFunc("POST /{mode}/ns/{ns}/setup", wrap(m.setup))
	mux.HandleFunc("POST /{mode}/ns/{ns}/webhooks/razorpay", wrap(m.webhook))
	mux.HandleFunc("GET /{mode}/ns/{ns}/state", wrap(m.state))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { reply(w, http.StatusOK, "ok") })
	return mux
}

func reply(w http.ResponseWriter, code int, status string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": status})
}

func key(md mode, ns string) string { return string(md) + "/" + ns }

// setup creates a disposable namespace holding one order, as a merchant would
// before sending a customer to checkout.
func (m *Merchant) setup(w http.ResponseWriter, r *http.Request, md mode, ns string) {
	var in struct {
		OrderID     string `json:"order_id"`
		AmountPaise int64  `json:"amount_paise"`
		Currency    string `json:"currency"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || in.OrderID == "" || in.AmountPaise <= 0 {
		reply(w, http.StatusBadRequest, "bad_request")
		return
	}
	err := m.inTx(r.Context(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO namespaces (ns, seq) SELECT ?, COALESCE(MAX(seq), 0) + 1 FROM namespaces`, key(md, ns)); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO orders (ns, id, status, amount, currency) VALUES (?, ?, 'created', ?, ?)`,
			key(md, ns), in.OrderID, in.AmountPaise, in.Currency); err != nil {
			return err
		}
		return prune(tx)
	})
	if err != nil {
		m.log.Error("setup failed", "err", err)
		reply(w, http.StatusConflict, "setup_failed")
		return
	}
	reply(w, http.StatusCreated, "created")
}

func prune(tx *sql.Tx) error {
	const old = `SELECT ns FROM namespaces WHERE seq <= (SELECT MAX(seq) FROM namespaces) - ?`
	for _, table := range []string{"orders", "payments", "events", "refunds", "fulfillments", "namespaces"} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE ns IN (`+old+`)`, keepNamespace); err != nil {
			return err
		}
	}
	return nil
}

func (m *Merchant) inTx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

type event struct {
	id   string
	Type catalog.EventType `json:"event"`

	Payload struct {
		Payment *struct {
			Entity struct {
				ID, Status, Currency string
				OrderID              string `json:"order_id"`
				Amount               int64
			}
		}
		Refund *struct {
			Entity struct {
				ID     string
				Amount int64
			}
		}
	}
}

var (
	errDuplicate   = errors.New("duplicate")
	errMismatch    = errors.New("does not match the order")
	errUnavailable = errors.New("storage unavailable (injected)")
)

func (m *Merchant) webhook(w http.ResponseWriter, r *http.Request, md mode, ns string) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		reply(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	if !catalog.Verify(raw, r.Header.Get(catalog.HeaderSignature), m.secret) {
		m.log.Warn("signature mismatch", "mode", md)
		if md != buggy { // DEFECT 1 (buggy): logs the mismatch and carries on.
			reply(w, http.StatusUnauthorized, "invalid_signature")
			return
		}
	}
	ev := event{id: r.Header.Get(catalog.HeaderEventID)}
	if err := json.Unmarshal(raw, &ev); err != nil || ev.id == "" {
		reply(w, http.StatusBadRequest, "bad_request")
		return
	}
	broken := r.Header.Get(HeaderFault) == "storage_unavailable"
	// The write must not be abandoned halfway because the gateway hung up.
	ctx := context.WithoutCancel(r.Context())

	switch md {
	case buggy:
		err = m.applyNaive(ctx, key(md, ns), ev, broken)
	case racy:
		err = applyChecked(ctx, m.db, key(md, ns), ev, broken, racyWindow, 0)
	default:
		err = m.inTx(ctx, func(tx *sql.Tx) error {
			return applyChecked(ctx, tx, key(md, ns), ev, broken, 0, 1)
		})
	}
	if r.Header.Get(HeaderFault) == "timeout_after_commit" && (err == nil || errors.Is(err, errDuplicate)) {
		select { // State is committed; now answer too late.
		case <-r.Context().Done():
			return
		case <-time.After(stallLimit):
		}
	}
	switch {
	case err == nil:
		reply(w, http.StatusOK, "processed")
	case errors.Is(err, errDuplicate):
		reply(w, http.StatusOK, "duplicate")
	case errors.Is(err, errMismatch):
		reply(w, http.StatusUnprocessableEntity, "order_mismatch")
	default:
		m.log.Error("webhook not stored", "mode", md, "err", err)
		reply(w, http.StatusServiceUnavailable, "not_stored")
	}
}

// querier is satisfied by *sql.DB and *sql.Tx.
type querier interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

var rank = map[string]int{"": -1, "created": 0, "failed": 1, "authorized": 2, "captured": 3}

// applyChecked holds the correct business rules. Inside one IMMEDIATE
// transaction it is the corrected merchant. Run directly on the pool, with time
// passing between its reads and writes, it is the racy one.
func applyChecked(ctx context.Context, q querier, ns string, ev event, broken bool, window time.Duration, strict int) error {
	var seen, fulfilled, refundSeen int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM events WHERE ns = ? AND id = ?`, ns, ev.id).Scan(&seen); err != nil {
		return err
	}
	if seen > 0 {
		return errDuplicate
	}
	var status string // incoming payment status
	switch ev.Type {
	case catalog.PaymentAuthorized:
		status = "authorized"
	case catalog.PaymentFailed:
		status = "failed"
	case catalog.PaymentCaptured, catalog.OrderPaid, catalog.RefundCreated, catalog.RefundProcessed:
		status = "captured" // each of these proves the payment was captured
	}
	isRefund := ev.Type == catalog.RefundCreated || ev.Type == catalog.RefundProcessed
	if status != "" && (ev.Payload.Payment == nil || (isRefund && ev.Payload.Refund == nil)) {
		return errMismatch
	}

	var current string
	var captured, refunded int64
	if status != "" {
		p := ev.Payload.Payment.Entity
		var amount int64
		var currency string
		err := q.QueryRowContext(ctx, `SELECT amount, currency FROM orders WHERE ns = ? AND id = ?`, ns, p.OrderID).Scan(&amount, &currency)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (amount != p.Amount || currency != p.Currency)) {
			return errMismatch
		} else if err != nil {
			return err
		}
		err = q.QueryRowContext(ctx, `SELECT status, captured, refunded FROM payments WHERE ns = ? AND id = ?`, ns, p.ID).Scan(&current, &captured, &refunded)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM fulfillments WHERE ns = ? AND order_id = ?`, ns, p.OrderID).Scan(&fulfilled); err != nil {
			return err
		}
		if isRefund {
			if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM refunds WHERE ns = ? AND id = ?`, ns, ev.Payload.Refund.Entity.ID).Scan(&refundSeen); err != nil {
				return err
			}
			if refundSeen == 0 && refunded+ev.Payload.Refund.Entity.Amount > p.Amount {
				return errMismatch
			}
		}
	}

	time.Sleep(window) // stands in for a stock lookup or another remote call
	if broken {
		return errUnavailable
	}

	exec := func(query string, args ...any) error {
		_, err := q.ExecContext(ctx, query, args...)
		return err
	}
	if err := exec(`INSERT INTO events (ns, id, strict) VALUES (?, ?, ?)`, ns, ev.id, strict); err != nil {
		return err
	}
	if status == "" {
		return nil // unsupported event: recorded, acknowledged, no effect
	}
	p := ev.Payload.Payment.Entity
	if rank[status] > rank[current] { // status only ever moves forward
		paid := int64(0)
		if status == "captured" {
			paid = p.Amount
		}
		if err := exec(`INSERT INTO payments (ns, id, order_id, status, captured) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (ns, id) DO UPDATE SET status = excluded.status, captured = excluded.captured`, ns, p.ID, p.OrderID, status, paid); err != nil {
			return err
		}
	}
	if status != "captured" {
		return exec(`UPDATE orders SET status = 'attempted' WHERE ns = ? AND id = ? AND status = 'created'`, ns, p.OrderID)
	}
	if err := exec(`UPDATE orders SET status = 'paid' WHERE ns = ? AND id = ?`, ns, p.OrderID); err != nil {
		return err
	}
	if fulfilled == 0 {
		if err := exec(`INSERT INTO fulfillments (ns, order_id, event_id, strict) VALUES (?, ?, ?, ?)`, ns, p.OrderID, ev.id, strict); err != nil {
			return err
		}
	}
	if isRefund && refundSeen == 0 {
		rf := ev.Payload.Refund.Entity
		if err := exec(`INSERT INTO refunds (ns, id, payment_id, amount, strict) VALUES (?, ?, ?, ?, ?)`, ns, rf.ID, p.ID, rf.Amount, strict); err != nil {
			return err
		}
		return exec(`UPDATE payments SET refunded = refunded + ? WHERE ns = ? AND id = ?`, rf.Amount, ns, p.ID)
	}
	return nil
}

// applyNaive is the deliberately broken merchant. Each defect is a mistake that
// is easy to make in a real integration.
func (m *Merchant) applyNaive(ctx context.Context, ns string, ev event, broken bool) error {
	exec := func(query string, args ...any) {
		err := errUnavailable
		if !broken {
			_, err = m.db.ExecContext(ctx, query, args...)
		}
		if err != nil {
			// DEFECT 2: the failed write is logged, then acknowledged with 200.
			m.log.Error("write failed", "mode", buggy, "err", err)
		}
	}
	if ev.Payload.Payment == nil {
		return nil
	}
	p := ev.Payload.Payment.Entity
	if strings.HasPrefix(string(ev.Type), "payment.") {
		// DEFECT 3: status is copied from whichever event arrived last.
		orderStatus, captured := "attempted", int64(0)
		if p.Status == "captured" {
			orderStatus, captured = "paid", p.Amount
		}
		exec(`INSERT INTO payments (ns, id, order_id, status, captured) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (ns, id) DO UPDATE SET status = excluded.status, captured = MAX(captured, excluded.captured)`,
			ns, p.ID, p.OrderID, p.Status, captured)
		exec(`UPDATE orders SET status = ? WHERE ns = ? AND id = ?`, orderStatus, ns, p.OrderID)
	}
	if ev.Type == catalog.PaymentCaptured {
		// DEFECT 4: no event deduplication, so every delivery ships the order.
		exec(`INSERT INTO fulfillments (ns, order_id, event_id, strict) VALUES (?, ?, ?, 0)`, ns, p.OrderID, ev.id)
	}
	if ev.Type == catalog.OrderPaid {
		exec(`UPDATE orders SET status = 'paid' WHERE ns = ? AND id = ?`, ns, p.OrderID)
	}
	if strings.HasPrefix(string(ev.Type), "refund.") && ev.Payload.Refund != nil {
		// DEFECT 5: any refund.* event adds money, including duplicates and
		// refund.speed_changed.
		exec(`UPDATE payments SET refunded = refunded + ? WHERE ns = ? AND id = ?`, ev.Payload.Refund.Entity.Amount, ns, p.ID)
	}
	return nil
}

// state is the read-only test adapter, limited to one namespace.
func (m *Merchant) state(w http.ResponseWriter, r *http.Request, md mode, ns string) {
	out := observe.State{Namespace: ns, Orders: []observe.Order{}, Payments: []observe.Payment{}, Fulfillments: []observe.Fulfillment{}}
	k := key(md, ns)
	err := m.inTx(r.Context(), func(tx *sql.Tx) error {
		if err := each(tx, `SELECT id, status, amount, currency FROM orders WHERE ns = ? ORDER BY id`, k, func(s *sql.Rows) error {
			var o observe.Order
			err := s.Scan(&o.ID, &o.Status, &o.AmountPaise, &o.Currency)
			out.Orders = append(out.Orders, o)
			return err
		}); err != nil {
			return err
		}
		if err := each(tx, `SELECT id, order_id, status, captured, refunded FROM payments WHERE ns = ? ORDER BY id`, k, func(s *sql.Rows) error {
			var p observe.Payment
			var captured, refunded int64
			err := s.Scan(&p.ID, &p.OrderID, &p.Status, &captured, &refunded)
			p.CapturedPaise, p.RefundedPaise = &captured, &refunded
			out.Payments = append(out.Payments, p)
			return err
		}); err != nil {
			return err
		}
		return each(tx, `SELECT order_id, event_id FROM fulfillments WHERE ns = ? ORDER BY rowid`, k, func(s *sql.Rows) error {
			var f observe.Fulfillment
			err := s.Scan(&f.OrderID, &f.TriggerEventID)
			out.Fulfillments = append(out.Fulfillments, f)
			return err
		})
	})
	if err != nil {
		m.log.Error("state read failed", "err", err)
		reply(w, http.StatusInternalServerError, "unreadable")
		return
	}
	if len(out.Orders) == 0 {
		reply(w, http.StatusNotFound, "unknown_namespace")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func each(tx *sql.Tx, query, ns string, scan func(*sql.Rows) error) error {
	rows, err := tx.Query(query, ns)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
