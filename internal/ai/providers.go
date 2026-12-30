package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"
)

// Default models are low-cost models whose docs list structured output support.
const (
	defaultGemini = "gemini-3.5-flash-lite"
	defaultGroq   = "openai/gpt-oss-20b"
	maxAnswer     = 1 << 20
)

// errUnavailable marks failures of the service rather than of its answer.
var errUnavailable = errors.New("provider is unavailable")

// errRefused marks a 400. Groq answers this way when the model's own output
// breaks the schema, so it counts as an invalid draft and may be tried again.
var errRefused = errors.New("provider refused the request or its own output (400)")

// Transient answers are tried again a little later, within the caller's deadline.
const (
	maxTries      = 3
	firstBackoff  = time.Second
	maxRetryAfter = 15 * time.Second
)

type httpProvider struct {
	name, model, key, base string
	client                 *http.Client
	backoff                time.Duration
}

var modelRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/-]{0,79}$`)

// FromEnv selects a provider. With no key it returns nil: offline mode.
func FromEnv() (Provider, error) {
	name, model := os.Getenv("QUIRKETTLE_AI_PROVIDER"), os.Getenv("QUIRKETTLE_AI_MODEL")
	gemini, groq := os.Getenv("GEMINI_API_KEY"), os.Getenv("GROQ_API_KEY")
	if name == "" {
		switch {
		case gemini != "":
			name = "gemini"
		case groq != "":
			name = "groq"
		default:
			name = "offline"
		}
	}
	if model != "" && !modelRE.MatchString(model) {
		return nil, errors.New("QUIRKETTLE_AI_MODEL is not a valid model name")
	}
	switch name {
	case "offline":
		return nil, nil
	case "gemini":
		if gemini == "" {
			return nil, errors.New("QUIRKETTLE_AI_PROVIDER is gemini but GEMINI_API_KEY is empty")
		}
		return newGemini(gemini, model, "https://generativelanguage.googleapis.com"), nil
	case "groq":
		if groq == "" {
			return nil, errors.New("QUIRKETTLE_AI_PROVIDER is groq but GROQ_API_KEY is empty")
		}
		return newGroq(groq, model, "https://api.groq.com"), nil
	}
	return nil, fmt.Errorf("QUIRKETTLE_AI_PROVIDER must be gemini, groq or offline, not %q", name)
}

func client() *http.Client {
	return &http.Client{Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (p *httpProvider) Name() string  { return p.name }
func (p *httpProvider) Model() string { return p.model }

// post sends JSON and decodes a bounded answer. Errors never include the key or
// the provider's body.
func (p *httpProvider) post(ctx context.Context, path string, header http.Header, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	wait := p.backoff
	for try := 1; ; try++ {
		after, err := p.once(ctx, path, header, body, out)
		if after < 0 || try == maxTries {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(max(wait, after)):
		}
		wait *= 3
	}
}

// once makes a single request. A negative duration means trying again is
// pointless; otherwise it is the shortest wait the provider asked for.
func (p *httpProvider) once(ctx context.Context, path string, header http.Header, body []byte, out any) (time.Duration, error) {
	const final = -1
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+path, bytes.NewReader(body))
	if err != nil {
		return final, errors.New("could not build the provider request")
	}
	req.Header = header.Clone()
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return final, fmt.Errorf("%w: timed out", errUnavailable)
		}
		return 0, fmt.Errorf("%w: unreachable", errUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusBadRequest {
			return final, errRefused
		}
		err := fmt.Errorf("%w: answered %d", errUnavailable, resp.StatusCode)
		if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
			return final, err
		}
		secs, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		after := time.Duration(secs) * time.Second
		if after < 0 || after > maxRetryAfter {
			return final, err
		}
		return after, err
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(out); err != nil {
		return final, errors.New("provider answer is not JSON")
	}
	return final, nil
}

type gemini struct{ httpProvider }

func newGemini(key, model, base string) *gemini {
	if model == "" {
		model = defaultGemini
	}
	return &gemini{httpProvider{"gemini", model, key, base, client(), firstBackoff}}
}

// Generate calls generateContent with a JSON schema.
func (g *gemini) Generate(ctx context.Context, system, user string, schema map[string]any) ([]byte, error) {
	type part struct {
		Text string `json:"text"`
	}
	type content struct {
		Parts []part `json:"parts"`
	}
	in := map[string]any{
		"systemInstruction": content{[]part{{system}}},
		"contents":          []content{{[]part{{user}}}},
		"generationConfig": map[string]any{
			"responseFormat": map[string]any{"text": map[string]any{"mimeType": "APPLICATION_JSON", "schema": schema}},
		},
	}
	var out struct {
		Candidates []struct {
			Content content `json:"content"`
		} `json:"candidates"`
	}
	path := "/v1beta/models/" + url.PathEscape(g.model) + ":generateContent"
	if err := g.post(ctx, path, http.Header{"X-Goog-Api-Key": {g.key}}, in, &out); err != nil {
		return nil, err
	}
	if len(out.Candidates) == 0 || len(out.Candidates[0].Content.Parts) == 0 {
		return nil, errors.New("provider returned no content")
	}
	return []byte(out.Candidates[0].Content.Parts[0].Text), nil
}

type groq struct{ httpProvider }

func newGroq(key, model, base string) *groq {
	if model == "" {
		model = defaultGroq
	}
	return &groq{httpProvider{"groq", model, key, base, client(), firstBackoff}}
}

// Generate calls chat completions with a strict JSON schema.
func (g *groq) Generate(ctx context.Context, system, user string, schema map[string]any) ([]byte, error) {
	in := map[string]any{
		"model":    g.model,
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}},
		"response_format": map[string]any{"type": "json_schema",
			"json_schema": map[string]any{"name": "answer", "strict": true, "schema": schema}},
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := g.post(ctx, "/openai/v1/chat/completions", http.Header{"Authorization": {"Bearer " + g.key}}, in, &out); err != nil {
		return nil, err
	}
	if len(out.Choices) == 0 {
		return nil, errors.New("provider returned no content")
	}
	return []byte(out.Choices[0].Message.Content), nil
}
