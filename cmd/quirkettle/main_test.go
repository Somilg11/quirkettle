package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestExitCodes(t *testing.T) {
	dir := t.TempDir()
	cli := func(ctx context.Context, args ...string) (int, string) {
		var out, errw bytes.Buffer
		if len(args) > 1 {
			args = append(args, "--data", filepath.Join(dir, "data"))
		}
		return run(ctx, args, &out, &errw), out.String() + errw.String()
	}
	bg := t.Context()
	dup := "../../scenarios/duplicate-capture.yaml"
	bundle, junit := filepath.Join(dir, "b.json"), filepath.Join(dir, "out", "r.xml")
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("version: 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stopped, cancel := context.WithCancel(bg)
	cancel()
	steps := []struct {
		ctx  context.Context
		args []string
		code int
		want string
	}{
		{bg, nil, exitUsage, "quirkettle"},
		{bg, []string{"launch"}, exitUsage, "unknown command"},
		{bg, []string{"run"}, exitUsage, "--scenario is required"},
		{bg, []string{"run", "--scenario", bad}, exitUsage, "version: must be 1"},
		{bg, []string{"run", "--scenario", dup, "--target", "nope"}, exitUsage, "not registered"},
		{bg, []string{"validate", "--scenario", dup}, exitPass, "valid"},
		{bg, []string{"run", "--scenario", dup, "--target", "demo-fixed", "--seed", "42"}, exitPass, "PASS"},
		{bg, []string{"run", "--scenario", dup, "--target", "demo-buggy", "--bundle", bundle, "--junit", junit}, exitFail, "expected 1, got 2"},
		{bg, []string{"replay", "--bundle", bundle, "--target", "demo-buggy"}, exitFail, "the same logical outcome"},
		{bg, []string{"replay", "--bundle", bundle, "--target", "demo-fixed"}, exitPass, "PASS"},
		{bg, []string{"suite", "--dir", "../../scenarios", "--target", "demo-fixed"}, exitPass, "12 pass, 0 fail"},
		{stopped, []string{"run", "--scenario", dup, "--target", "demo-fixed"}, exitCancelled, "CANCELLED"},
	}
	last := ""
	for _, s := range steps {
		code, out := cli(s.ctx, s.args...)
		if code != s.code || !strings.Contains(out, s.want) {
			t.Errorf("%v: exit %d\n%s", s.args, code, out)
		}
		if strings.Contains(out, "FAIL ") {
			last = regexp.MustCompile(`run_[a-f0-9]{32}`).FindString(out)
		}
	}
	if x, err := os.ReadFile(junit); err != nil || !strings.Contains(string(x), "<failure") {
		t.Errorf("junit: %v", err)
	}
	if code, out := cli(bg, "explain", "--run", last); code != exitPass || !strings.Contains(out, "likely cause") {
		t.Errorf("explain: %d\n%s", code, out)
	}
	if code, _ := cli(bg, "explain", "--run", "run_missing"); code != exitUsage {
		t.Errorf("explain of a missing run: %d", code)
	}
}
