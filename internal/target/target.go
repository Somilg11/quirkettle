// Package target holds the registry of systems Quirkettle may contact and the
// network policy applied to them.
package target

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

const nsToken = "{namespace}"

// Target is a registered system under test. Secret never leaves the process.
type Target struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	SetupURL    string `json:"setup_url"`
	WebhookURL  string `json:"webhook_url"`
	StateURL    string `json:"state_url"`
	SecretEnv   string `json:"secret_env"`
	FaultHooks  bool   `json:"fault_hooks"`
	AllowRemote bool   `json:"allow_remote"`

	Bundled bool   `json:"-"`
	Secret  []byte `json:"-"`
}

// Info is the public description of a target.
type Info struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	FaultHooks  bool   `json:"fault_hooks"`
	Bundled     bool   `json:"bundled"`
	Hash        string `json:"config_hash"`
}

// Info returns the public description, without URLs or secrets.
func (t *Target) Info() Info {
	return Info{t.Name, t.Description, t.FaultHooks, t.Bundled, t.Hash()}
}

// Hash identifies the target configuration. The ephemeral port of a bundled
// target is left out because it carries no meaning.
func (t *Target) Hash() string {
	c := *t
	if c.Bundled {
		for _, p := range []*string{&c.SetupURL, &c.WebhookURL, &c.StateURL} {
			if u, err := url.Parse(*p); err == nil {
				*p = u.Path
			}
		}
	}
	b, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// Expand fills the run namespace into a URL template.
func Expand(tmpl, namespace string) string {
	return strings.ReplaceAll(tmpl, nsToken, namespace)
}

// Registry is a fixed set of targets. Nothing at runtime can add to it.
type Registry struct{ byName map[string]*Target }

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// NewRegistry validates and indexes targets.
func NewRegistry(remoteOptIn bool, ts ...*Target) (*Registry, error) {
	r := &Registry{byName: map[string]*Target{}}
	for _, t := range ts {
		if err := t.validate(remoteOptIn); err != nil {
			return nil, fmt.Errorf("target %q: %w", t.Name, err)
		}
		if r.byName[t.Name] != nil {
			return nil, fmt.Errorf("target %q is registered twice", t.Name)
		}
		r.byName[t.Name] = t
	}
	return r, nil
}

// Get returns a registered target.
func (r *Registry) Get(name string) (*Target, error) {
	if t := r.byName[name]; t != nil {
		return t, nil
	}
	return nil, fmt.Errorf("target %q is not registered", name)
}

// List returns public descriptions sorted by name.
func (r *Registry) List() []Info {
	out := make([]Info, 0, len(r.byName))
	for _, t := range r.byName {
		out = append(out, t.Info())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (t *Target) validate(remoteOptIn bool) error {
	if !nameRE.MatchString(t.Name) {
		return errors.New("name must be lowercase letters, digits and dashes")
	}
	if len(t.Secret) == 0 {
		return errors.New("signing secret is empty")
	}
	if strings.HasPrefix(string(t.Secret), "rzp_live") {
		return errors.New("secret looks like a live credential")
	}
	origin := ""
	for field, raw := range map[string]string{"setup_url": t.SetupURL, "webhook_url": t.WebhookURL, "state_url": t.StateURL} {
		if !strings.Contains(raw, nsToken) {
			return fmt.Errorf("%s must contain %s so runs stay isolated", field, nsToken)
		}
		u, err := url.Parse(Expand(raw, "ns"))
		if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
			return fmt.Errorf("%s is not a valid URL", field)
		}
		if strings.Contains(raw[:strings.Index(raw, u.Host)+len(u.Host)], nsToken) {
			return fmt.Errorf("%s: the namespace cannot be part of the host", field)
		}
		host := strings.ToLower(u.Hostname())
		if host == "razorpay.com" || strings.HasSuffix(host, ".razorpay.com") {
			return errors.New("payment gateway hosts are never valid targets")
		}
		if origin != "" && origin != u.Scheme+"://"+u.Host {
			return errors.New("all URLs must share one origin")
		}
		origin = u.Scheme + "://" + u.Host
		switch {
		case isLoopbackHost(host):
			if t.AllowRemote {
				return errors.New("allow_remote is set on a loopback target")
			}
			if u.Scheme != "http" && u.Scheme != "https" {
				return fmt.Errorf("%s: unsupported scheme", field)
			}
		case !t.AllowRemote || !remoteOptIn:
			return fmt.Errorf("%s is not loopback; set allow_remote and QUIRKETTLE_ALLOW_REMOTE=1 for an authorized staging system", field)
		case u.Scheme != "https":
			return fmt.Errorf("%s: remote targets must use https", field)
		}
	}
	return nil
}

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(h)
	return err == nil && ip.Unmap().IsLoopback()
}

var errAddress = errors.New("address is not allowed for this target")

var carrierNAT = netip.MustParsePrefix("100.64.0.0/10")

func addressAllowed(ip netip.Addr, remote bool) bool {
	ip = ip.Unmap()
	if !remote {
		return ip.IsLoopback()
	}
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !carrierNAT.Contains(ip)
}

// Client returns an HTTP client restricted to this target. The address check
// runs on the address actually dialled, after DNS, which defeats rebinding.
// Redirects, proxies and cookies are off.
func (t *Target) Client() *http.Client {
	remote := t.AllowRemote
	d := &net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !addressAllowed(ap.Addr(), remote) {
				return errAddress
			}
			return nil
		},
	}
	return &http.Client{
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return d.DialContext(ctx, network, addr)
			},
			MaxConnsPerHost: 16, MaxIdleConnsPerHost: 8, IdleConnTimeout: 10 * time.Second,
			MaxResponseHeaderBytes: 32 << 10, TLSHandshakeTimeout: 5 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// LoadFile reads developer-owned targets from a strict JSON file.
func LoadFile(path string) ([]*Target, error) {
	src, err := os.ReadFile(path) //nolint:gosec // operator-supplied path
	if err != nil {
		return nil, err
	}
	var f struct {
		Targets []*Target `json:"targets"`
	}
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, t := range f.Targets {
		if t == nil || t.SecretEnv == "" {
			return nil, fmt.Errorf("%s: every target needs secret_env, the name of an environment variable", path)
		}
		t.Secret = []byte(os.Getenv(t.SecretEnv))
	}
	return f.Targets, nil
}

// Demo returns the bundled merchant targets served at base.
func Demo(base string, secret []byte) []*Target {
	mk := func(mode, desc string) *Target {
		p := base + "/" + mode + "/ns/" + nsToken
		return &Target{Name: "demo-" + mode, Description: desc, SetupURL: p + "/setup",
			WebhookURL: p + "/webhooks/razorpay", StateURL: p + "/state",
			FaultHooks: true, Bundled: true, Secret: secret}
	}
	return []*Target{
		mk("fixed", "Corrected merchant: verified signatures, one transaction, unique effects"),
		mk("buggy", "Deliberately broken merchant with the defects listed in docs/architecture.md"),
		mk("racy", "Handles sequential duplicates correctly but checks before it acts, so it loses races"),
	}
}
