// Command quirkettle runs payment webhook fault scenarios against registered
// test targets.
//
// Exit codes: 0 every invariant held; 1 an invariant was violated; 2 usage,
// scenario or bundle error; 3 the run could not be judged; 130 cancelled.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"quirkettle/internal/app"
	"quirkettle/internal/assert"
	"quirkettle/internal/engine"
	"quirkettle/internal/report"
	"quirkettle/internal/scenario"
)

const usage = `quirkettle: payment integration fault testing

  quirkettle validate --scenario FILE
  quirkettle run      --scenario FILE --target NAME [--seed N] [--json FILE] [--bundle FILE] [--junit FILE]
  quirkettle suite    --dir DIR --target NAME [--junit FILE] [--json FILE]
  quirkettle replay   --bundle FILE --target NAME [--json FILE] [--junit FILE]
  quirkettle explain  --run ID [--ai]
  quirkettle eval     [--hypotheses FILE] [--pause 20s] [--json FILE]
  quirkettle targets

Common flags: --data DIR (default .quirkettle), --targets-file FILE, --no-minimize
`

const (
	exitPass = iota
	exitFail
	exitUsage
	exitUnjudged
	exitCancelled = 130
)

type options struct {
	data, targetsFile, scenario, dir, target, bundle, run string
	pause                                                 time.Duration
	hypotheses                                            string
	json, junit, bundleOut                                string
	seed                                                  *int64
	noMinimize, ai                                        bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, errw io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, _ = io.WriteString(out, usage)
		return exitUsage
	}
	cmd := args[0]
	var o options
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(errw)
	fs.StringVar(&o.data, "data", ".quirkettle", "data directory")
	fs.StringVar(&o.targetsFile, "targets-file", os.Getenv("QUIRKETTLE_TARGETS"), "JSON file with authorized test targets")
	switch cmd {
	case "validate", "run":
		fs.StringVar(&o.scenario, "scenario", "", "scenario file")
	case "suite":
		fs.StringVar(&o.dir, "dir", "scenarios", "scenario directory")
	case "replay":
		fs.StringVar(&o.bundle, "bundle", "", "replay bundle or JSON run report")
	case "explain":
		fs.StringVar(&o.run, "run", "", "run ID")
		fs.BoolVar(&o.ai, "ai", false, "add commentary from the configured AI provider")
	case "eval":
		fs.DurationVar(&o.pause, "pause", 0, "wait between hypotheses, for providers with small quotas")
		fs.StringVar(&o.hypotheses, "hypotheses", "evals/hypotheses.json", "evaluation inputs")
		fs.StringVar(&o.json, "json", "", "write the JSON report here")
	case "targets":
	default:
		_, _ = fmt.Fprintf(errw, "unknown command %q\n\n%s", cmd, usage)
		return exitUsage
	}
	if cmd == "run" || cmd == "suite" || cmd == "replay" {
		fs.StringVar(&o.target, "target", "demo-fixed", "registered target")
		fs.StringVar(&o.json, "json", "", "write the JSON report here")
		fs.StringVar(&o.junit, "junit", "", "write JUnit XML here")
		fs.BoolVar(&o.noMinimize, "no-minimize", false, "skip failure minimisation")
	}
	if cmd == "run" {
		fs.StringVar(&o.bundleOut, "bundle", "", "write a replay bundle here")
	}
	if cmd == "run" || cmd == "suite" || cmd == "validate" {
		fs.Func("seed", "override the scenario seed", func(v string) error {
			var n int64
			if _, err := fmt.Sscan(v, &n); err != nil {
				return errors.New("seed must be an integer")
			}
			o.seed = &n
			return nil
		})
	}
	if err := fs.Parse(args[1:]); err != nil {
		return exitUsage
	}
	if fs.NArg() > 0 {
		_, _ = fmt.Fprintf(errw, "unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	code, err := dispatch(ctx, cmd, o, out)
	if err != nil {
		_, _ = fmt.Fprintln(errw, "error:", err)
		var bad *scenario.Error
		if errors.As(err, &bad) && len(bad.Problems) > 1 {
			_, _ = fmt.Fprintln(errw, "  "+strings.Join(bad.Problems, "\n  "))
		}
	}
	return code
}

func dispatch(ctx context.Context, cmd string, o options, out io.Writer) (int, error) {
	// Load inputs first, so bad input never starts anything.
	var plans []*scenario.Plan
	var from report.Bundle
	switch cmd {
	case "validate", "run":
		if o.scenario == "" {
			return exitUsage, errors.New("--scenario is required")
		}
		p, err := app.LoadScenario(o.scenario, o.seed)
		if err != nil {
			return exitUsage, err
		}
		plans = []*scenario.Plan{p}
	case "suite":
		var err error
		if plans, err = app.LoadDir(o.dir, o.seed); err != nil {
			return exitUsage, err
		}
	case "replay":
		if o.bundle == "" {
			return exitUsage, errors.New("--bundle is required")
		}
		src, err := os.ReadFile(o.bundle)
		if err != nil {
			return exitUsage, err
		}
		var p *scenario.Plan
		if from, p, err = report.Load(src); err != nil {
			return exitUsage, err
		}
		plans = []*scenario.Plan{p}
	case "explain":
		if o.run == "" {
			return exitUsage, errors.New("--run is required")
		}
	}
	if cmd == "validate" {
		_, _ = fmt.Fprintf(out, "valid: %s, %d deliveries, plan %s\n", plans[0].Name, len(plans[0].Deliveries()), plans[0].Hash()[:12])
		return exitPass, nil
	}

	a, err := app.Open(app.Config{DataDir: o.data, TargetsFile: o.targetsFile})
	if err != nil {
		return exitUnjudged, err
	}
	defer func() { _ = a.Close() }()

	switch cmd {
	case "targets":
		for _, t := range a.Targets.List() {
			_, _ = fmt.Fprintf(out, "%-14s %s\n", t.Name, t.Description)
		}
		return exitPass, nil
	case "explain":
		return explain(ctx, a, o.run, o.ai, out)
	case "eval":
		return evaluate(ctx, a, o, out)
	}

	tgt, err := a.Targets.Get(o.target)
	if err != nil {
		return exitUsage, err
	}
	var runs []*engine.Run
	for _, p := range plans {
		r := engine.New(p, tgt, from.RunID)
		if err := a.Engine.Execute(ctx, r, tgt, !o.noMinimize); err != nil {
			return exitUnjudged, err
		}
		runs = append(runs, r)
		if cmd == "suite" {
			_, _ = fmt.Fprintf(out, "%-8s %-32s %5d ms  %s\n", strings.ToUpper(string(r.Verdict)), p.Name, r.DurationMS, r.Message)
		} else {
			show(out, r)
		}
		if ctx.Err() != nil {
			break
		}
	}
	if cmd == "suite" {
		count := map[assert.Verdict]int{}
		for _, r := range runs {
			count[r.Verdict]++
		}
		_, _ = fmt.Fprintf(out, "\n%s: %d pass, %d fail, %d unknown, %d error, %d cancelled (of %d)\n", o.target, count[assert.VerdictPass],
			count[assert.VerdictFail], count[assert.VerdictUnknown], count[assert.VerdictError], count[assert.VerdictCancelled], len(plans))
	}
	if cmd == "replay" && from.OutcomeDigest != "" && from.TargetHash == runs[0].Target.Hash {
		same := "the same logical outcome as"
		if from.OutcomeDigest != runs[0].OutcomeDigest {
			same = "a DIFFERENT logical outcome from"
		}
		_, _ = fmt.Fprintf(out, "\nreplay produced %s %s\n", same, from.RunID)
	}
	if err := export(o, cmd, runs); err != nil {
		return exitUnjudged, err
	}
	return exitCode(runs), nil
}

func exitCode(runs []*engine.Run) int {
	code := exitPass
	for _, r := range runs {
		switch r.Verdict {
		case assert.VerdictPass:
		case assert.VerdictFail:
			if code != exitCancelled {
				code = exitFail
			}
		case assert.VerdictCancelled:
			code = exitCancelled
		default:
			if code == exitPass {
				code = exitUnjudged
			}
		}
	}
	return code
}

func write(path string, f func(io.Writer) error) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	w, err := os.Create(path) //nolint:gosec // operator-supplied path
	if err != nil {
		return err
	}
	return errors.Join(f(w), w.Close())
}

func export(o options, cmd string, runs []*engine.Run) error {
	return errors.Join(
		write(o.junit, func(w io.Writer) error { return report.JUnit(w, runs...) }),
		write(o.json, func(w io.Writer) error {
			if cmd == "suite" {
				return report.JSON(w, runs)
			}
			return report.JSON(w, runs[0])
		}),
		write(o.bundleOut, func(w io.Writer) error { return report.JSON(w, report.NewBundle(runs[0], false)) }),
	)
}

func show(out io.Writer, r *engine.Run) {
	p := func(format string, a ...any) { _, _ = fmt.Fprintf(out, format+"\n", a...) }
	p("%s  %s @ %s  seed %d", strings.ToUpper(string(r.Verdict)), r.Plan.Name, r.Target.Name, r.Plan.Seed)
	p("%s", r.Message)
	p("run %s  plan %s  %d ms\n", r.ID, r.PlanHash[:12], r.DurationMS)
	for _, a := range r.Trace.Attempts {
		answer := a.Outcome
		if a.Status != 0 {
			answer = fmt.Sprint(a.Status)
		}
		note := ""
		if a.Concurrent {
			note += " concurrent"
		}
		if a.Fault != "" {
			note += " fault:" + string(a.Fault)
		}
		p("  %7.1f ms  %-22s %-18s #%d %-16s%s", float64(a.StartedUS)/1000, a.EventType, a.EventID, a.Number, answer, note)
	}
	p("")
	for _, a := range r.Assertions {
		name := string(a.Invariant)
		if a.PaymentID != "" {
			name += " " + a.PaymentID
		}
		p("  %-7s %-34s expected %v, got %v (%s)", a.Status, name, a.Expected, a.Actual, a.Detail)
	}
	for _, d := range r.DeliveryErrors {
		p("  delivery: %s", d)
	}
	if m := r.Minimized; m != nil {
		p("\nsmallest failing sequence: %d of %d deliveries (%d reruns)", m.Deliveries, m.OriginalDeliveries, m.Runs)
		for _, d := range m.Plan.Deliveries() {
			p("  %s %s", d.Event.Type, d.Event.ID)
		}
	}
}
