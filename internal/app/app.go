// Package app wires the pieces shared by the CLI and the API server.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"quirkettle/demo/merchant"
	"quirkettle/internal/engine"
	"quirkettle/internal/scenario"
	"quirkettle/internal/store"
	"quirkettle/internal/target"
)

// Config selects where state lives and which extra targets exist.
type Config struct {
	DataDir     string
	TargetsFile string
	Log         *slog.Logger
}

// App is a running instance with the bundled merchant listening on loopback.
type App struct {
	Store   *store.Store
	Engine  *engine.Engine
	Targets *target.Registry

	merchant *merchant.Merchant
	server   *http.Server
}

// Open starts everything. Call Close when done.
func Open(cfg Config) (a *App, err error) {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	a = &App{}
	defer func() {
		if err != nil {
			_ = a.Close()
		}
	}()
	secret := []byte("quirkettle-demo-secret-not-a-credential")
	if a.merchant, err = merchant.Open(filepath.Join(cfg.DataDir, "merchant.db"), secret, cfg.Log); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	a.server = &http.Server{Handler: a.merchant.Handler(), ReadHeaderTimeout: 5 * time.Second, ErrorLog: slog.NewLogLogger(cfg.Log.Handler(), slog.LevelWarn)}
	go func() {
		if err := a.server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			cfg.Log.Error("demo merchant stopped", "err", err)
		}
	}()
	targets := target.Demo("http://"+ln.Addr().String(), secret)
	if cfg.TargetsFile != "" {
		extra, err := target.LoadFile(cfg.TargetsFile)
		if err != nil {
			return nil, err
		}
		targets = append(targets, extra...)
	}
	if a.Targets, err = target.NewRegistry(os.Getenv("QUIRKETTLE_ALLOW_REMOTE") == "1", targets...); err != nil {
		return nil, err
	}
	if a.Store, err = store.Open(filepath.Join(cfg.DataDir, "quirkettle.db")); err != nil {
		return nil, err
	}
	a.Engine = &engine.Engine{Store: a.Store}
	return a, nil
}

// Close stops the merchant and closes both databases.
func (a *App) Close() error {
	var errs []error
	if a.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := a.server.Shutdown(ctx); err != nil {
			errs = append(errs, a.server.Close())
		}
		cancel()
	}
	if a.merchant != nil {
		errs = append(errs, a.merchant.Close())
	}
	if a.Store != nil {
		errs = append(errs, a.Store.Close())
	}
	return errors.Join(errs...)
}

// LoadScenario reads and compiles one scenario file, optionally reseeded.
func LoadScenario(path string, seed *int64) (*scenario.Plan, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > scenario.MaxSourceBytes {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, scenario.MaxSourceBytes)
	}
	src, err := os.ReadFile(path) //nolint:gosec // operator-supplied path
	if err != nil {
		return nil, err
	}
	s, err := scenario.Parse(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if seed != nil {
		s.Seed = *seed
	}
	p, err := s.Compile()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// LoadDir compiles every scenario in a directory, sorted by file name.
func LoadDir(dir string, seed *int64) ([]*scenario.Plan, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no *.yaml scenarios in %s", dir)
	}
	sort.Strings(files)
	var out []*scenario.Plan
	for _, f := range files {
		p, err := LoadScenario(f, seed)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
