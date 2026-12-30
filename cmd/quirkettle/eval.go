package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"quirkettle/internal/ai"
	"quirkettle/internal/app"
	"quirkettle/internal/report"
)

func evaluate(ctx context.Context, a *app.App, o options, out io.Writer) (int, error) {
	src, err := os.ReadFile(o.hypotheses)
	if err != nil {
		return exitUsage, err
	}
	var in struct {
		Hypotheses []ai.Hypothesis `json:"hypotheses"`
	}
	if err := json.Unmarshal(src, &in); err != nil {
		return exitUsage, err
	}
	provider, err := ai.FromEnv()
	if err != nil {
		return exitUsage, err
	}
	buggy, err := a.Targets.Get("demo-buggy")
	if err != nil {
		return exitUnjudged, err
	}
	fixed, err := a.Targets.Get("demo-fixed")
	if err != nil {
		return exitUnjudged, err
	}
	rep, err := ai.Evaluate(ctx, &ai.Author{Provider: provider}, in.Hypotheses, buggy, fixed, o.pause)
	if err != nil {
		return exitUnjudged, err
	}
	for _, c := range rep.Cases {
		_, _ = fmt.Fprintf(out, "buggy:%-5s fixed:%-5s missing:%v  %s\n", c.Buggy, c.Fixed, c.Missing, c.Hypothesis)
	}
	_, _ = fmt.Fprintf(out, `
author %s %s
valid %d/%d (first try %d, provider unavailable %d), faithful %d/%d, unique %d, drafts missing core checks %d
fails on demo-buggy %d, non-pass on demo-fixed %d, reproduced %d/%d
`, rep.Author, rep.Model, rep.Valid, rep.Total, rep.FirstTry, rep.Unavailable, rep.Faithful, rep.Total, rep.Unique, rep.Incomplete,
		rep.BuggyFailures, rep.FalsePositives, rep.Reproduced, rep.Valid)
	return exitPass, write(o.json, func(w io.Writer) error { return report.JSON(w, rep) })
}
