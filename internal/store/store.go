// Package store persists runs and traces in SQLite.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // SQLite driver

	"quirkettle/internal/assert"
	"quirkettle/internal/engine"
)

// KeepRuns is the retention limit. Older finished runs are pruned.
const KeepRuns = 500

// ErrNotFound means there is no such run.
var ErrNotFound = errors.New("run not found")

// Each entry upgrades the schema by one version. Never edit a shipped entry.
var migrations = []string{
	`CREATE TABLE runs (
		id TEXT PRIMARY KEY, parent_id TEXT NOT NULL, state TEXT NOT NULL, scenario TEXT NOT NULL,
		source TEXT NOT NULL, seed INTEGER NOT NULL, target TEXT NOT NULL, target_hash TEXT NOT NULL,
		catalog_version TEXT NOT NULL, plan_hash TEXT NOT NULL, verdict TEXT NOT NULL,
		failure_class TEXT NOT NULL, message TEXT NOT NULL, outcome_digest TEXT NOT NULL,
		created_us INTEGER NOT NULL, duration_ms INTEGER NOT NULL, record TEXT NOT NULL);
	CREATE INDEX runs_created ON runs (created_us DESC);
	CREATE TABLE trace_events (
		run_id TEXT NOT NULL REFERENCES runs (id) ON DELETE CASCADE, seq INTEGER NOT NULL,
		kind TEXT NOT NULL, data TEXT NOT NULL, PRIMARY KEY (run_id, seq)) WITHOUT ROWID;`,
}

// Store is a SQLite-backed run store.
type Store struct{ db *sql.DB }

// Open opens the database and applies pending migrations.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_txlock=immediate&_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	return &Store{db}, nil
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > len(migrations) {
		return fmt.Errorf("database version %d is newer than this program supports (%d)", version, len(migrations))
	}
	for _, m := range migrations[version:] {
		if _, err := tx.Exec(m); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, len(migrations))); err != nil {
		return err
	}
	return tx.Commit()
}

// Close releases the database.
func (s *Store) Close() error { return s.db.Close() }

// Save inserts or updates a run and prunes old ones.
func (s *Store) Save(r *engine.Run) error {
	rec, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO runs VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT (id) DO UPDATE SET state=excluded.state, verdict=excluded.verdict, failure_class=excluded.failure_class,
		message=excluded.message, outcome_digest=excluded.outcome_digest, duration_ms=excluded.duration_ms, record=excluded.record`,
		r.ID, r.ParentID, r.State, r.Plan.Name, string(r.Plan.Source), r.Plan.Seed, r.Target.Name, r.Target.Hash,
		r.Plan.CatalogVersion, r.PlanHash, string(r.Verdict), string(r.FailureClass), r.Message, r.OutcomeDigest,
		r.CreatedAt.UnixMicro(), r.DurationMS, string(rec))
	if err != nil || r.State != "finished" {
		return err
	}
	return s.Prune(KeepRuns)
}

// Prune keeps the newest finished runs.
func (s *Store) Prune(keep int) error {
	_, err := s.db.Exec(`DELETE FROM runs WHERE state = 'finished' AND id NOT IN
		(SELECT id FROM runs WHERE state = 'finished' ORDER BY created_us DESC LIMIT ?)`, keep)
	return err
}

// Delete removes a run and its evidence.
func (s *Store) Delete(id string) error {
	_, err := s.db.Exec(`DELETE FROM runs WHERE id = ?`, id)
	return err
}

// AppendEvent stores one piece of evidence.
func (s *Store) AppendEvent(runID, kind string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO trace_events (run_id, seq, kind, data)
		SELECT ?, COALESCE(MAX(seq), 0) + 1, ?, ? FROM trace_events WHERE run_id = ?`, runID, kind, string(b), runID)
	return err
}

// Get loads a run.
func (s *Store) Get(id string) (*engine.Run, error) {
	var rec string
	err := s.db.QueryRow(`SELECT record FROM runs WHERE id = ?`, id).Scan(&rec)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var r engine.Run
	if err := json.Unmarshal([]byte(rec), &r); err != nil {
		return nil, fmt.Errorf("run %s: %w", id, err)
	}
	return &r, nil
}

// Summary is a row in the run list.
type Summary struct {
	ID           string         `json:"id"`
	ParentID     string         `json:"parent_id,omitempty"`
	State        string         `json:"state"`
	Scenario     string         `json:"scenario"`
	Source       string         `json:"source"`
	Seed         int64          `json:"seed"`
	Target       string         `json:"target"`
	Verdict      assert.Verdict `json:"verdict"`
	FailureClass string         `json:"failure_class"`
	Message      string         `json:"message"`
	CreatedAt    time.Time      `json:"created_at"`
	DurationMS   int64          `json:"duration_ms"`
}

// List returns the newest runs.
func (s *Store) List(limit int) ([]Summary, error) {
	rows, err := s.db.Query(`SELECT id, parent_id, state, scenario, source, seed, target, verdict, failure_class,
		message, created_us, duration_ms FROM runs ORDER BY created_us DESC, rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Summary{}
	for rows.Next() {
		var x Summary
		var us int64
		if err := rows.Scan(&x.ID, &x.ParentID, &x.State, &x.Scenario, &x.Source, &x.Seed, &x.Target, &x.Verdict,
			&x.FailureClass, &x.Message, &us, &x.DurationMS); err != nil {
			return nil, err
		}
		x.CreatedAt = time.UnixMicro(us).UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}

// Event is stored evidence.
type Event struct {
	Seq  int             `json:"seq"`
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data"`
}

// Events returns evidence recorded after a sequence number.
func (s *Store) Events(runID string, after int) ([]Event, error) {
	rows, err := s.db.Query(`SELECT seq, kind, data FROM trace_events WHERE run_id = ? AND seq > ? ORDER BY seq`, runID, after)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Event{}
	for rows.Next() {
		var e Event
		var data string
		if err := rows.Scan(&e.Seq, &e.Kind, &data); err != nil {
			return nil, err
		}
		e.Data = json.RawMessage(data)
		out = append(out, e)
	}
	return out, rows.Err()
}

// RecoverInterrupted closes runs that a crashed process left open. Runs newer
// than the longest possible run may still belong to a live CLI and are skipped.
func (s *Store) RecoverInterrupted(olderThan time.Duration) error {
	list, err := s.List(KeepRuns * 2)
	if err != nil {
		return err
	}
	for _, x := range list {
		if x.State == "finished" || time.Since(x.CreatedAt) < olderThan {
			continue
		}
		r, err := s.Get(x.ID)
		if err != nil {
			return err
		}
		r.State, r.Verdict, r.FailureClass = "finished", assert.VerdictError, assert.ClassInfrastructure
		r.Message = "the run was interrupted before it finished"
		if err := s.Save(r); err != nil {
			return err
		}
	}
	return nil
}
