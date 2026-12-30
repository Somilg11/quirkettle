// Package api serves the local JSON API used by the dashboard.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"quirkettle/internal/ai"
	"quirkettle/internal/app"
	"quirkettle/internal/catalog"
	"quirkettle/internal/engine"
	"quirkettle/internal/report"
	"quirkettle/internal/scenario"
	"quirkettle/internal/store"
	"quirkettle/internal/target"
	"quirkettle/scenarios"
)

const (
	maxBody   = 128 << 10
	queueSize = 16
	workers   = 2
	listLimit = 100
)

type job struct {
	ctx      context.Context
	run      *engine.Run
	target   *target.Target
	minimize bool
}

type curated struct {
	Name string         `json:"name"`
	YAML string         `json:"yaml"`
	Plan *scenario.Plan `json:"plan"`
}

// Server is the API. Create it with New and stop it with Close.
type Server struct {
	app     *app.App
	author  *ai.Author
	log     *slog.Logger
	hosts   []string
	curated []curated

	ctx     context.Context
	stop    context.CancelFunc
	queue   chan job
	wg      sync.WaitGroup
	suggest chan struct{}
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

// New builds the server and starts its workers. Extra hosts are allowed Host
// header names besides loopback.
func New(a *app.App, author *ai.Author, log *slog.Logger, hosts []string) (*Server, error) {
	s := &Server{app: a, author: author, log: log, hosts: hosts, queue: make(chan job, queueSize),
		suggest: make(chan struct{}, 2), cancels: map[string]context.CancelFunc{}}
	files, err := fs.Glob(scenarios.Files, "*.yaml")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		src, err := fs.ReadFile(scenarios.Files, f)
		if err != nil {
			return nil, err
		}
		sc, err := scenario.Parse(src)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		p, err := sc.Compile()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		s.curated = append(s.curated, curated{p.Name, string(src), p})
	}
	if err := a.Store.RecoverInterrupted(5 * time.Minute); err != nil {
		return nil, err
	}
	s.ctx, s.stop = context.WithCancel(context.Background())
	for range workers {
		s.wg.Add(1)
		go s.work()
	}
	return s, nil
}

// Close cancels active runs and waits for them to be recorded.
func (s *Server) Close() {
	s.stop()
	s.wg.Wait()
}

func (s *Server) work() {
	defer s.wg.Done()
	for {
		select {
		case <-s.ctx.Done():
			for { // record queued runs as cancelled instead of losing them
				select {
				case j := <-s.queue:
					s.execute(j)
				default:
					return
				}
			}
		case j := <-s.queue:
			s.execute(j)
		}
	}
}

func (s *Server) execute(j job) {
	if err := s.app.Engine.Execute(j.ctx, j.run, j.target, j.minimize); err != nil {
		s.log.Error("run not persisted", "run", j.run.ID, "err", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel := s.cancels[j.run.ID]; cancel != nil {
		cancel()
		delete(s.cancels, j.run.ID)
	}
}

type apiError struct {
	Code     string   `json:"code"`
	Message  string   `json:"message"`
	Problems []string `json:"problems,omitempty"`
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code, msg string, problems ...string) {
	send(w, status, map[string]apiError{"error": {code, msg, problems}})
}

// Handler returns the routes behind the local-access guard.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { send(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /api/catalog", s.getCatalog)
	mux.HandleFunc("GET /api/scenarios", func(w http.ResponseWriter, _ *http.Request) { send(w, 200, s.curated) })
	mux.HandleFunc("POST /api/scenarios/validate", s.validate)
	mux.HandleFunc("POST /api/scenarios/suggest", s.postSuggest)
	mux.HandleFunc("GET /api/runs", s.listRuns)
	mux.HandleFunc("POST /api/runs", s.postRun)
	mux.HandleFunc("GET /api/runs/{id}", s.withRun(func(w http.ResponseWriter, _ *http.Request, r *engine.Run) { send(w, 200, r) }))
	mux.HandleFunc("GET /api/runs/{id}/events", s.withRun(s.getEvents))
	mux.HandleFunc("POST /api/runs/{id}/replay", s.withRun(s.postReplay))
	mux.HandleFunc("POST /api/runs/{id}/cancel", s.withRun(s.postCancel))
	mux.HandleFunc("POST /api/runs/{id}/explain", s.withRun(s.postExplain))
	mux.HandleFunc("GET /api/runs/{id}/report", s.withRun(s.getReport))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { fail(w, 404, "not_found", "no such endpoint") })
	return s.guard(mux)
}

// guard protects the unauthenticated local API from other web pages: the Host
// check defeats DNS rebinding, and the Origin and content type checks defeat
// cross-site requests.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if !s.hostAllowed(r.Host) {
			fail(w, 403, "forbidden_host", "this API only answers local requests")
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			if u, err := url.Parse(o); err != nil || !s.hostAllowed(u.Host) {
				fail(w, 403, "forbidden_origin", "cross-site requests are refused")
				return
			}
		}
		if r.Method == http.MethodPost {
			if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
				fail(w, 415, "unsupported_media_type", "send application/json")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) hostAllowed(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "[::1]" || slices.Contains(s.hosts, host)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	var big *http.MaxBytesError
	switch {
	case errors.As(err, &big):
		fail(w, 413, "too_large", "request body is too large")
	case err != nil:
		fail(w, 400, "bad_request", "request body is not valid: "+err.Error())
	default:
		return true
	}
	return false
}

func (s *Server) getCatalog(w http.ResponseWriter, _ *http.Request) {
	info := map[string]string{"provider": "offline", "model": ""}
	if p := s.author.Provider; p != nil {
		info["provider"], info["model"] = p.Name(), p.Model()
	}
	send(w, 200, map[string]any{"version": catalog.Version, "events": catalog.All(), "invariants": scenario.Invariants(),
		"faults": scenario.Faults(), "targets": s.app.Targets.List(), "ai": info})
}

func (s *Server) compile(w http.ResponseWriter, source string, seed *int64) *scenario.Plan {
	sc, err := scenario.Parse([]byte(source))
	var p *scenario.Plan
	if err == nil {
		if seed != nil {
			sc.Seed = *seed
		}
		p, err = sc.Compile()
	}
	if err != nil {
		var bad *scenario.Error
		if errors.As(err, &bad) {
			fail(w, 422, "invalid_scenario", bad.Error(), bad.Problems...)
		} else {
			fail(w, 422, "invalid_scenario", err.Error())
		}
		return nil
	}
	if p.Source == scenario.SourceCurated && !s.isCurated(p) {
		p.Source = scenario.SourceUser // edited, so no longer the curated case
	}
	return p
}

func (s *Server) isCurated(p *scenario.Plan) bool {
	for _, c := range s.curated {
		if c.Name != p.Name {
			continue
		}
		sc, err := scenario.Parse([]byte(c.YAML))
		if err != nil {
			return false
		}
		sc.Seed = p.Seed // another seed is still the same scenario
		q, err := sc.Compile()
		return err == nil && q.Hash() == p.Hash()
	}
	return false
}

func (s *Server) validate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Source string `json:"source"`
	}
	if !decode(w, r, &in) {
		return
	}
	if p := s.compile(w, in.Source, nil); p != nil {
		send(w, 200, map[string]any{"plan": p, "plan_hash": p.Hash()})
	}
}

func (s *Server) postSuggest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Hypothesis string `json:"hypothesis"`
	}
	if !decode(w, r, &in) {
		return
	}
	select {
	case s.suggest <- struct{}{}:
		defer func() { <-s.suggest }()
	default:
		fail(w, 429, "busy", "another suggestion is in progress")
		return
	}
	out, err := s.author.Suggest(r.Context(), in.Hypothesis)
	switch {
	case errors.Is(err, ai.ErrHypothesis):
		fail(w, 422, "invalid_hypothesis", err.Error())
	case err != nil:
		s.log.Error("suggest failed", "err", err)
		fail(w, 500, "suggest_failed", "no valid scenario could be produced")
	default:
		send(w, 200, out)
	}
}

func (s *Server) submit(w http.ResponseWriter, p *scenario.Plan, targetName, parent string, minimize bool) {
	tgt, err := s.app.Targets.Get(targetName)
	if err != nil {
		fail(w, 422, "unknown_target", err.Error())
		return
	}
	run := engine.New(p, tgt, parent)
	if err := s.app.Store.Save(run); err != nil {
		s.log.Error("save failed", "err", err)
		fail(w, 500, "storage_error", "the run could not be recorded")
		return
	}
	// The worker owns run from here on, so read what the response needs first.
	id := run.ID
	ctx, cancel := context.WithCancel(s.ctx)
	s.mu.Lock()
	s.cancels[id] = cancel
	s.mu.Unlock()
	select {
	case s.queue <- job{ctx, run, tgt, minimize}:
		send(w, 202, map[string]string{"id": id})
	default:
		cancel()
		s.mu.Lock()
		delete(s.cancels, id)
		s.mu.Unlock()
		if err := s.app.Store.Delete(id); err != nil {
			s.log.Error("delete failed", "err", err)
		}
		fail(w, 429, "queue_full", fmt.Sprintf("%d runs are already waiting", queueSize))
	}
}

func (s *Server) postRun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Source   string `json:"source"`
		Target   string `json:"target"`
		Seed     *int64 `json:"seed"`
		Minimize *bool  `json:"minimize"`
	}
	if !decode(w, r, &in) {
		return
	}
	if p := s.compile(w, in.Source, in.Seed); p != nil {
		s.submit(w, p, in.Target, "", in.Minimize == nil || *in.Minimize)
	}
}

func (s *Server) listRuns(w http.ResponseWriter, _ *http.Request) {
	list, err := s.app.Store.List(listLimit)
	if err != nil {
		s.log.Error("list failed", "err", err)
		fail(w, 500, "storage_error", "runs could not be read")
		return
	}
	send(w, 200, list)
}

var runID = regexp.MustCompile(`^run_[a-f0-9]{32}$`)

func (s *Server) withRun(h func(http.ResponseWriter, *http.Request, *engine.Run)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !runID.MatchString(id) {
			fail(w, 404, "run_not_found", "run not found")
			return
		}
		run, err := s.app.Store.Get(id)
		switch {
		case errors.Is(err, store.ErrNotFound):
			fail(w, 404, "run_not_found", "run not found")
		case err != nil:
			s.log.Error("read failed", "err", err)
			fail(w, 500, "storage_error", "the run could not be read")
		default:
			h(w, r, run)
		}
	}
}

func finished(w http.ResponseWriter, run *engine.Run) bool {
	if run.State != "finished" {
		fail(w, 409, "run_not_finished", "the run has not finished")
		return false
	}
	return true
}

func (s *Server) getEvents(w http.ResponseWriter, r *http.Request, run *engine.Run) {
	after := 0
	if v := r.URL.Query().Get("after"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			fail(w, 400, "bad_request", "after must be a non-negative integer")
			return
		}
		after = n
	}
	evs, err := s.app.Store.Events(run.ID, after)
	if err != nil {
		s.log.Error("events failed", "err", err)
		fail(w, 500, "storage_error", "events could not be read")
		return
	}
	send(w, 200, map[string]any{"state": run.State, "events": evs})
}

func (s *Server) postReplay(w http.ResponseWriter, r *http.Request, run *engine.Run) {
	var in struct {
		Target    string `json:"target"`
		Minimized bool   `json:"minimized"`
	}
	if !decode(w, r, &in) || !finished(w, run) {
		return
	}
	if in.Minimized && run.Minimized == nil {
		fail(w, 409, "not_minimized", "this run has no minimised sequence")
		return
	}
	if in.Target == "" {
		in.Target = run.Target.Name
	}
	// Go through the bundle, exactly as the CLI does.
	b, err := json.Marshal(report.NewBundle(run, in.Minimized))
	if err != nil {
		fail(w, 500, "bundle_failed", "the replay bundle could not be built")
		return
	}
	_, p, err := report.Load(b)
	if err != nil {
		fail(w, 409, "not_replayable", err.Error())
		return
	}
	s.submit(w, p, in.Target, run.ID, true)
}

func (s *Server) postCancel(w http.ResponseWriter, _ *http.Request, run *engine.Run) {
	s.mu.Lock()
	cancel := s.cancels[run.ID]
	s.mu.Unlock()
	if cancel == nil {
		fail(w, 409, "not_active", "the run is not active in this server")
		return
	}
	cancel()
	send(w, 202, map[string]string{"id": run.ID})
}

func (s *Server) postExplain(w http.ResponseWriter, r *http.Request, run *engine.Run) {
	var in struct {
		AI bool `json:"ai"`
	}
	if !decode(w, r, &in) || !finished(w, run) {
		return
	}
	x := ai.Explain(run)
	if in.AI {
		c, err := s.author.Comment(r.Context(), run)
		if err != nil {
			x.Note = "AI commentary is unavailable: " + err.Error()
		}
		x.Commentary = c
	}
	send(w, 200, x)
}

func (s *Server) getReport(w http.ResponseWriter, r *http.Request, run *engine.Run) {
	if !finished(w, run) {
		return
	}
	attach := func(ctype, suffix string) {
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.%s"`, run.Plan.Name, run.Target.Name, suffix))
	}
	var err error
	switch r.URL.Query().Get("format") {
	case "", "json":
		attach("application/json", "run.json")
		err = report.JSON(w, run)
	case "junit":
		attach("application/xml", "junit.xml")
		err = report.JUnit(w, run)
	case "bundle":
		attach("application/json", "bundle.json")
		err = report.JSON(w, report.NewBundle(run, false))
	case "minimized":
		if run.Minimized == nil {
			fail(w, 409, "not_minimized", "this run has no minimised sequence")
			return
		}
		attach("application/json", "minimized.bundle.json")
		err = report.JSON(w, report.NewBundle(run, true))
	default:
		fail(w, 400, "bad_request", "format must be json, junit, bundle or minimized")
	}
	if err != nil {
		s.log.Error("report failed", "err", err)
	}
}
