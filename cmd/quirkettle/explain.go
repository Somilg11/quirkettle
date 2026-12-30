package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"quirkettle/internal/ai"
	"quirkettle/internal/app"
	"quirkettle/internal/store"
)

func explain(ctx context.Context, a *app.App, id string, useAI bool, out io.Writer) (int, error) {
	r, err := a.Store.Get(id)
	if errors.Is(err, store.ErrNotFound) {
		return exitUsage, err
	}
	if err != nil {
		return exitUnjudged, err
	}
	if r.State != "finished" {
		return exitUsage, errors.New("the run has not finished")
	}
	x := ai.Explain(r)
	p := func(format string, v ...any) { _, _ = fmt.Fprintf(out, format+"\n", v...) }
	p("%s", x.Summary)
	for _, f := range x.Findings {
		p("\n%s\n  observed: %s\n  likely cause: %s\n  trace steps: %v", f.Invariant, f.Observed, f.LikelyCause, f.Evidence)
	}
	for i, l := range x.Regression {
		if i == 0 {
			p("\nregression test:")
		}
		p("  %s", l)
	}
	if useAI {
		provider, err := ai.FromEnv()
		if err != nil {
			return exitUsage, err
		}
		c, err := (&ai.Author{Provider: provider}).Comment(ctx, r)
		if err != nil {
			p("\nAI commentary is unavailable: %v", err)
			return exitPass, nil
		}
		p("\nAI commentary (%s %s, not a verdict; cites steps %v):\n%s", c.Provider, c.Model, c.Evidence, c.Text)
	}
	return exitPass, nil
}
