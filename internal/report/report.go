// Package report exports runs as JSON, JUnit XML and replay bundles.
package report

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"quirkettle/internal/assert"
	"quirkettle/internal/catalog"
	"quirkettle/internal/engine"
	"quirkettle/internal/scenario"
)

// BundleKind marks a replay bundle.
const BundleKind = "quirkettle.replay"

// MaxBundleBytes bounds a bundle or run report read from disk.
const MaxBundleBytes = 8 << 20

// Bundle is the authoritative regression artifact: an explicit scenario and the
// hash its plan must compile to.
type Bundle struct {
	Kind           string             `json:"kind"`
	Version        int                `json:"version"`
	RunID          string             `json:"run_id"`
	Target         string             `json:"target"`
	TargetHash     string             `json:"target_hash"`
	CatalogVersion string             `json:"catalog_version"`
	PlanHash       string             `json:"plan_hash"`
	Minimized      bool               `json:"minimized"`
	Verdict        assert.Verdict     `json:"verdict,omitempty"`
	OutcomeDigest  string             `json:"outcome_digest,omitempty"`
	Scenario       *scenario.Scenario `json:"scenario"`
}

// NewBundle exports a run, or its minimised sequence when asked and available.
func NewBundle(r *engine.Run, minimized bool) Bundle {
	b := Bundle{Kind: BundleKind, Version: 1, RunID: r.ID, Target: r.Target.Name, TargetHash: r.Target.Hash,
		CatalogVersion: r.Plan.CatalogVersion}
	if minimized && r.Minimized != nil {
		b.Minimized, b.PlanHash, b.Scenario = true, r.Minimized.PlanHash, r.Minimized.Plan.Without(nil)
		return b
	}
	b.PlanHash, b.Scenario, b.Verdict, b.OutcomeDigest = r.PlanHash, r.Plan.Without(nil), r.Verdict, r.OutcomeDigest
	return b
}

// Load reads a replay bundle or a full run report and recompiles its plan. The
// plan is never trusted as stored: it must compile again to the recorded hash.
func Load(src []byte) (Bundle, *scenario.Plan, error) {
	var b Bundle
	if len(src) > MaxBundleBytes {
		return b, nil, errors.New("bundle is too large")
	}
	var head struct{ Kind string }
	if err := json.Unmarshal(src, &head); err != nil {
		return b, nil, fmt.Errorf("bundle is not JSON: %w", err)
	}
	switch head.Kind {
	case engine.Kind:
		var r engine.Run
		if err := json.Unmarshal(src, &r); err != nil {
			return b, nil, err
		}
		if r.Plan == nil {
			return b, nil, errors.New("run report has no plan")
		}
		b = NewBundle(&r, false)
	case BundleKind:
		dec := json.NewDecoder(bytes.NewReader(src))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&b); err != nil {
			return b, nil, fmt.Errorf("bundle: %w", err)
		}
	default:
		return b, nil, fmt.Errorf("unknown document kind %q", head.Kind)
	}
	if b.Scenario == nil || (b.Kind == BundleKind && b.Version != 1) {
		return b, nil, errors.New("bundle version is unsupported or it has no scenario")
	}
	if b.CatalogVersion != catalog.Version {
		return b, nil, fmt.Errorf("bundle uses catalog %s; this build has %s", b.CatalogVersion, catalog.Version)
	}
	// Round-trip through the strict parser so JSON numbers become integers.
	y, err := b.Scenario.YAML()
	if err != nil {
		return b, nil, err
	}
	s, err := scenario.Parse(y)
	if err != nil {
		return b, nil, err
	}
	p, err := s.Compile()
	if err != nil {
		return b, nil, err
	}
	if p.Hash() != b.PlanHash {
		return b, nil, errors.New("bundle was modified: the plan hash does not match its scenario")
	}
	return b, p, nil
}

// JSON writes an indented document.
func JSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

type suites struct {
	XMLName  xml.Name `xml:"testsuites"`
	Name     string   `xml:"name,attr"`
	Tests    int      `xml:"tests,attr"`
	Failures int      `xml:"failures,attr"`
	Errors   int      `xml:"errors,attr"`
	Suites   []suite  `xml:"testsuite"`
}

type suite struct {
	Name       string     `xml:"name,attr"`
	Tests      int        `xml:"tests,attr"`
	Failures   int        `xml:"failures,attr"`
	Errors     int        `xml:"errors,attr"`
	Time       string     `xml:"time,attr"`
	Timestamp  string     `xml:"timestamp,attr"`
	Properties []property `xml:"properties>property"`
	Cases      []testcase `xml:"testcase"`
}

type property struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type testcase struct {
	Name    string   `xml:"name,attr"`
	Class   string   `xml:"classname,attr"`
	Time    string   `xml:"time,attr"`
	Failure *problem `xml:"failure"`
	Error   *problem `xml:"error"`
}

type problem struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Text    string `xml:",chardata"`
}

// JUnit writes one test suite per run. An unobservable invariant is an error,
// not a skip, because CI systems treat skips as green.
func JUnit(w io.Writer, runs ...*engine.Run) error {
	out := suites{Name: "quirkettle"}
	for _, r := range runs {
		class := "quirkettle." + r.Target.Name + "." + r.Plan.Name
		secs := fmt.Sprintf("%.3f", float64(r.DurationMS)/1000)
		s := suite{Name: r.Plan.Name + " @ " + r.Target.Name, Time: secs, Timestamp: r.CreatedAt.Format("2006-01-02T15:04:05"),
			Properties: []property{{"run_id", r.ID}, {"seed", fmt.Sprint(r.Plan.Seed)}, {"plan_hash", r.PlanHash},
				{"outcome_digest", r.OutcomeDigest}, {"verdict", string(r.Verdict)}}}
		for _, a := range r.Assertions {
			tc := testcase{Name: string(a.Invariant), Class: class, Time: "0"}
			if a.PaymentID != "" {
				tc.Name += " " + a.PaymentID
			}
			p := &problem{Message: fmt.Sprintf("expected %v, got %v", a.Expected, a.Actual), Type: string(assert.ClassInvariant), Text: a.Detail}
			switch a.Status {
			case assert.Fail:
				tc.Failure = p
				s.Failures++
			case assert.Pass:
			default:
				p.Message, p.Type = "not observable: "+a.Detail, string(assert.ClassUnsupported)
				tc.Error = p
				s.Errors++
			}
			s.Cases = append(s.Cases, tc)
		}
		// Record any non-pass that no assertion accounts for.
		run := testcase{Name: "run completed", Class: class, Time: secs}
		if r.Verdict != assert.VerdictPass && (s.Failures+s.Errors == 0 || len(r.DeliveryErrors) > 0) {
			run.Error = &problem{Message: r.Message, Type: string(r.FailureClass), Text: strings.Join(r.DeliveryErrors, "\n")}
			s.Errors++
		}
		s.Cases = append(s.Cases, run)
		s.Tests = len(s.Cases)
		out.Tests += s.Tests
		out.Failures += s.Failures
		out.Errors += s.Errors
		out.Suites = append(out.Suites, s)
	}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(out); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}
