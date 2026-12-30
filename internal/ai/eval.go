package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"quirkettle/internal/assert"
	"quirkettle/internal/catalog"
	"quirkettle/internal/engine"
	"quirkettle/internal/scenario"
	"quirkettle/internal/target"
)

// Hypothesis is one evaluation input. Include lists features that a faithful
// scenario must contain.
type Hypothesis struct {
	Text    string   `json:"text"`
	Include []string `json:"include"`
}

// EvalCase is the measured result for one hypothesis.
type EvalCase struct {
	Hypothesis string         `json:"hypothesis"`
	Source     string         `json:"source"`
	Valid      bool           `json:"valid"`
	Attempts   int            `json:"attempts"`
	Missing    []string       `json:"missing_features"`
	Added      []string       `json:"added_checks"`
	Buggy      assert.Verdict `json:"buggy"`
	Fixed      assert.Verdict `json:"fixed"`
	Reproduced bool           `json:"reproduced"`
	Notes      []string       `json:"notes"`
	YAML       string         `json:"yaml"`
	shape      string
}

// EvalReport holds counts over all cases. Every number is measured by running
// the scenarios against the demo merchants.
type EvalReport struct {
	Author         string     `json:"author"`
	Model          string     `json:"model,omitempty"`
	Total          int        `json:"total"`
	Valid          int        `json:"valid"`
	Unavailable    int        `json:"provider_unavailable"`
	FirstTry       int        `json:"valid_first_try"`
	Faithful       int        `json:"faithful"`
	Incomplete     int        `json:"drafts_missing_core_checks"`
	Unique         int        `json:"unique_scenarios"`
	BuggyFailures  int        `json:"failures_found_on_buggy"`
	FalsePositives int        `json:"non_pass_on_fixed"`
	Reproduced     int        `json:"reproduced"`
	Cases          []EvalCase `json:"cases"`
}

// Evaluate proposes and executes a scenario per hypothesis. A model answer that
// had to be replaced by the offline composer counts as invalid for the model.
// Pause spaces out provider calls to stay inside a per-minute quota.
func Evaluate(ctx context.Context, a *Author, hs []Hypothesis, buggy, fixed *target.Target, pause time.Duration) (*EvalReport, error) {
	rep := &EvalReport{Author: "offline composer", Total: len(hs)}
	want := scenario.SourceOffline
	if a.Provider != nil {
		rep.Author, rep.Model, want = a.Provider.Name(), a.Provider.Model(), scenario.SourceAI
	}
	shapes := map[string]bool{}
	for i, h := range hs {
		if i > 0 && pause > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(pause):
			}
		}
		s, err := a.Suggest(ctx, h.Text)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", h.Text, err)
		}
		c := EvalCase{Hypothesis: h.Text, Source: string(s.Source), Valid: s.Source == want, Attempts: s.Attempts,
			Notes: s.Notes, YAML: s.YAML, Added: s.Added, Missing: []string{}}
		if s.Outage {
			rep.Unavailable++
		}
		if c.Valid {
			rep.Valid++
			if s.Attempts == 1 {
				rep.FirstTry++
			}
			if len(s.Added) > 0 {
				rep.Incomplete++
			}
			c.Missing = missing(s.Plan, h.Include)
			if len(c.Missing) == 0 {
				rep.Faithful++
			}
			if c.shape = shape(s.Plan); !shapes[c.shape] {
				shapes[c.shape] = true
				rep.Unique++
			}
			var e engine.Engine
			verdicts := map[string]*engine.Run{}
			c.Reproduced = true
			for _, t := range []*target.Target{buggy, fixed} {
				for range 2 {
					r := engine.New(s.Plan, t, "")
					if err := e.Execute(ctx, r, t, false); err != nil {
						return nil, err
					}
					if prev := verdicts[t.Name]; prev != nil && prev.OutcomeDigest != r.OutcomeDigest {
						c.Reproduced = false
					}
					verdicts[t.Name] = r
				}
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			c.Buggy, c.Fixed = verdicts[buggy.Name].Verdict, verdicts[fixed.Name].Verdict
			if c.Buggy == assert.VerdictFail {
				rep.BuggyFailures++
			}
			if c.Fixed != assert.VerdictPass {
				rep.FalsePositives++
			}
			if c.Reproduced {
				rep.Reproduced++
			}
		}
		rep.Cases = append(rep.Cases, c)
	}
	return rep, nil
}

// shape hashes what a scenario does, ignoring names, text and seed.
func shape(p *scenario.Plan) string {
	b, err := json.Marshal([]any{p.Groups, p.Assertions})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func missing(p *scenario.Plan, include []string) []string {
	have := map[string]bool{}
	seen := map[string]bool{}
	capturedAt, authAt, refundAt, top := -1, -1, -1, int64(0)
	for i, d := range p.Deliveries() {
		have[string(d.Event.Type)], have[string(d.Fault)] = true, true
		have[fmt.Sprintf("retries:%d", d.Retries)] = true
		if seen[d.Event.ID] {
			have["duplicate"] = true
		}
		seen[d.Event.ID] = true
		if d.Event.OccurredAt < top {
			have["reordered"] = true
		}
		top = max(top, d.Event.OccurredAt)
		switch {
		case d.Event.Type == catalog.PaymentCaptured && capturedAt < 0:
			capturedAt = i
		case d.Event.Type == catalog.PaymentAuthorized && authAt < 0:
			authAt = i
		case d.Event.RefundID != "" && refundAt < 0:
			refundAt = i
		}
	}
	for _, g := range p.Groups {
		have["parallel"] = have["parallel"] || g.Concurrent
	}
	have["late_authorization"] = capturedAt >= 0 && authAt > capturedAt
	have["refund_first"] = refundAt >= 0 && capturedAt > refundAt
	return slices.DeleteFunc(slices.Clone(include), func(f string) bool { return have[f] })
}
