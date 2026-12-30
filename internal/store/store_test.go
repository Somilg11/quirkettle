package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"quirkettle/internal/assert"
	"quirkettle/internal/engine"
	"quirkettle/internal/scenario"
	"quirkettle/internal/target"
)

func newRun(state string, age time.Duration) *engine.Run {
	r := engine.New(&scenario.Plan{Name: "n"}, &target.Target{Name: "t"}, "")
	r.State, r.CreatedAt = state, time.Now().Add(-age)
	return r
}

func TestMigrationsReopenAndRefuseNewer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	r := newRun("finished", 0)
	if err := s.Save(r); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(r.ID); err != nil {
		t.Errorf("run lost on reopen: %v", err)
	}
	_ = s.Close()
	db, _ := sql.Open("sqlite", path)
	_, _ = db.Exec(`PRAGMA user_version = 99`)
	_ = db.Close()
	if s, err := Open(path); err == nil {
		_ = s.Close()
		t.Error("opened a database from a newer version")
	}
}

func TestPruneAndRecover(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	old, recent := newRun("finished", time.Hour), newRun("finished", 0)
	stuck, live := newRun("running", time.Hour), newRun("running", 0)
	for _, r := range []*engine.Run{old, recent, stuck, live} {
		if err := s.Save(r); err != nil {
			t.Fatal(err)
		}
		if err := s.AppendEvent(r.ID, "attempt", 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Prune(1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(old.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("old run kept: %v", err)
	}
	if evs, _ := s.Events(old.ID, 0); len(evs) != 0 {
		t.Error("evidence of a pruned run was kept")
	}
	if err := s.RecoverInterrupted(5 * time.Minute); err != nil {
		t.Fatal(err)
	}
	if r, err := s.Get(stuck.ID); err != nil || r.Verdict != assert.VerdictError {
		t.Errorf("interrupted run: %+v %v", r, err)
	}
	if r, _ := s.Get(live.ID); r == nil || r.State != "running" {
		t.Error("a live run was closed")
	}
}
