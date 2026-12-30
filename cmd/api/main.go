// Command api serves the local dashboard API and the bundled demo merchant.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"quirkettle/internal/ai"
	"quirkettle/internal/api"
	"quirkettle/internal/app"
)

func main() {
	if err := serve(); err != nil {
		slog.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

func serve() error {
	listen := flag.String("listen", "127.0.0.1:8787", "address to listen on")
	data := flag.String("data", ".quirkettle", "data directory")
	targets := flag.String("targets-file", os.Getenv("QUIRKETTLE_TARGETS"), "JSON file with authorized test targets")
	exposed := flag.Bool("allow-nonloopback", false, "listen beyond loopback; only bundled demo targets are then available")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	host, _, err := net.SplitHostPort(*listen)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		if !*exposed {
			return fmt.Errorf("refusing to listen on %s: the API has no authentication (see --allow-nonloopback)", *listen)
		}
		if *targets != "" {
			return errors.New("registered targets are not available when listening beyond loopback")
		}
	}
	provider, err := ai.FromEnv()
	if err != nil {
		return err
	}
	a, err := app.Open(app.Config{DataDir: *data, TargetsFile: *targets, Log: log})
	if err != nil {
		return err
	}
	defer func() { _ = a.Close() }()
	var hosts []string
	if v := os.Getenv("QUIRKETTLE_ALLOWED_HOSTS"); v != "" {
		hosts = strings.Split(v, ",")
	}
	s, err := api.New(a, &ai.Author{Provider: provider}, log, hosts)
	if err != nil {
		return err
	}
	defer s.Close()

	srv := &http.Server{Addr: *listen, Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	name := "offline composer"
	if provider != nil {
		name = provider.Name() + " " + provider.Model()
	}
	log.Info("api ready", "url", "http://"+*listen, "scenario_author", name)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(sctx)
}
